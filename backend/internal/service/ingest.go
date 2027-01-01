package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/parquet"
	"github.com/deepakdinesh1123/rta/backend/internal/repository"
	"github.com/google/uuid"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"
	"go.uber.org/zap"
)

const (
	defaultMaxOTLPBodyBytes         int64 = 32 << 20 // 32 MiB
	defaultMaxOTLPDecompressedBytes int64 = 64 << 20 // 64 MiB
	defaultIngestMaxConcurrent      int   = 16
)

var (
	// ErrInvalidPayload indicates a malformed OTLP payload (non-retryable 400 Bad Request).
	ErrInvalidPayload = errors.New("invalid OTLP payload")
	// ErrPayloadTooLarge indicates an OTLP payload or decompressed gzip body exceeds configured limits (413).
	ErrPayloadTooLarge = errors.New("OTLP payload exceeds maximum allowed size")
	// ErrTooManyIngestRequests indicates ingestion concurrency limit is saturated (retryable 429).
	ErrTooManyIngestRequests = errors.New("ingestion concurrency limit exceeded")
	// ErrStorageUnavailable indicates a transient local disk or DuckLake/S3 commit failure (retryable 503).
	ErrStorageUnavailable = errors.New("telemetry storage unavailable")
)

// IngestService handles direct in-process OTLP HTTP ingestion for traces, metrics, and logs.
type IngestService struct {
	writer               *parquet.ParquetWriter
	lakehouse            repository.LakehouseRepository
	catalogService       *CatalogService
	logger               *zap.Logger
	alloc                memory.Allocator
	maxBodyBytes         int64
	maxDecompressedBytes int64
	sem                  chan struct{}
}

// NewIngestService initializes a new IngestService.
func NewIngestService(cfg *config.Config, catalogService *CatalogService, lakehouse repository.LakehouseRepository, logger *zap.Logger) (*IngestService, error) {
	writer := parquet.NewParquetWriter(cfg.OutputDir, cfg.Compression)

	maxBody := cfg.OTLPMaxBodyBytes
	if maxBody <= 0 {
		maxBody = defaultMaxOTLPBodyBytes
	}
	maxDecompressed := cfg.OTLPMaxDecompressedBytes
	if maxDecompressed <= 0 {
		maxDecompressed = defaultMaxOTLPDecompressedBytes
	}
	maxConcurrent := cfg.IngestMaxConcurrent
	if maxConcurrent <= 0 {
		maxConcurrent = defaultIngestMaxConcurrent
	}

	return &IngestService{
		writer:               writer,
		lakehouse:            lakehouse,
		catalogService:       catalogService,
		logger:               logger,
		alloc:                memory.NewGoAllocator(),
		maxBodyBytes:         maxBody,
		maxDecompressedBytes: maxDecompressed,
		sem:                  make(chan struct{}, maxConcurrent),
	}, nil
}

func (s *IngestService) acquireIngestSlot() (func(), error) {
	if s.sem == nil {
		return func() {}, nil
	}
	select {
	case s.sem <- struct{}{}:
		return func() { <-s.sem }, nil
	default:
		return nil, ErrTooManyIngestRequests
	}
}

// MaxBodyBytes returns the maximum allowed raw HTTP request body size for OTLP ingestion.
func (s *IngestService) MaxBodyBytes() int64 {
	if s == nil || s.maxBodyBytes <= 0 {
		return defaultMaxOTLPBodyBytes
	}
	return s.maxBodyBytes
}

// IngestTraces processes incoming OTLP/HTTP traces payload.
func (s *IngestService) IngestTraces(ctx context.Context, contentType, contentEncoding string, rawData []byte) ([]byte, error) {
	release, err := s.acquireIngestSlot()
	if err != nil {
		return nil, err
	}
	defer release()

	data, err := decompressIfNeeded(contentEncoding, rawData, s.maxDecompressedBytes)
	if err != nil {
		return nil, err
	}

	req := ptraceotlp.NewExportRequest()
	if isProtobuf(contentType) {
		if err := req.UnmarshalProto(data); err != nil {
			return nil, fmt.Errorf("%w: failed to unmarshal protobuf traces: %v", ErrInvalidPayload, err)
		}
	} else {
		if err := req.UnmarshalJSON(data); err != nil {
			return nil, fmt.Errorf("%w: failed to unmarshal json traces: %v", ErrInvalidPayload, err)
		}
	}

	td := req.Traces()
	spanCount := td.SpanCount()
	if spanCount > 0 {
		// Discover services
		for i := 0; i < td.ResourceSpans().Len(); i++ {
			rs := td.ResourceSpans().At(i)
			if sn, ok := rs.Resource().Attributes().Get("service.name"); ok && sn.Str() != "" {
				s.catalogService.RecordService(ctx, sn.Str(), "traces")
			}
		}

		batch, err := parquet.TracesToRecordBatch(s.alloc, td)
		if err != nil {
			return nil, fmt.Errorf("%w: failed to convert traces to arrow batch: %v", ErrStorageUnavailable, err)
		}
		defer batch.Release()

		filename := invertedTimestampFilename("traces", time.Now())
		localPath, err := s.writer.WriteAtomic("traces", filename, batch)
		if err != nil {
			return nil, fmt.Errorf("%w: failed to write traces parquet: %v", ErrStorageUnavailable, err)
		}

		if err := s.commitAndCleanup(ctx, "traces", localPath); err != nil {
			return nil, err
		}
		s.logger.Info("Ingested traces batch", zap.Int("spans", spanCount), zap.String("filename", filename))
	}

	if isProtobuf(contentType) {
		resp := ptraceotlp.NewExportResponse()
		return resp.MarshalProto()
	}
	return []byte("{}"), nil
}

// IngestMetrics processes incoming OTLP/HTTP metrics payload.
func (s *IngestService) IngestMetrics(ctx context.Context, contentType, contentEncoding string, rawData []byte) ([]byte, error) {
	release, err := s.acquireIngestSlot()
	if err != nil {
		return nil, err
	}
	defer release()

	data, err := decompressIfNeeded(contentEncoding, rawData, s.maxDecompressedBytes)
	if err != nil {
		return nil, err
	}

	req := pmetricotlp.NewExportRequest()
	if isProtobuf(contentType) {
		if err := req.UnmarshalProto(data); err != nil {
			return nil, fmt.Errorf("%w: failed to unmarshal protobuf metrics: %v", ErrInvalidPayload, err)
		}
	} else {
		if err := req.UnmarshalJSON(data); err != nil {
			return nil, fmt.Errorf("%w: failed to unmarshal json metrics: %v", ErrInvalidPayload, err)
		}
	}

	md := req.Metrics()
	pointCount := md.DataPointCount()
	if pointCount > 0 {
		for i := 0; i < md.ResourceMetrics().Len(); i++ {
			rm := md.ResourceMetrics().At(i)
			if sn, ok := rm.Resource().Attributes().Get("service.name"); ok && sn.Str() != "" {
				s.catalogService.RecordService(ctx, sn.Str(), "metrics")
			}
		}

		batch, err := parquet.MetricsToRecordBatch(s.alloc, md)
		if err != nil {
			return nil, fmt.Errorf("%w: failed to convert metrics to arrow batch: %v", ErrStorageUnavailable, err)
		}
		defer batch.Release()

		filename := invertedTimestampFilename("metrics", time.Now())
		localPath, err := s.writer.WriteAtomic("metrics", filename, batch)
		if err != nil {
			return nil, fmt.Errorf("%w: failed to write metrics parquet: %v", ErrStorageUnavailable, err)
		}

		if err := s.commitAndCleanup(ctx, "metrics", localPath); err != nil {
			return nil, err
		}
		s.logger.Info("Ingested metrics batch", zap.Int("points", pointCount), zap.String("filename", filename))
	}

	if isProtobuf(contentType) {
		resp := pmetricotlp.NewExportResponse()
		return resp.MarshalProto()
	}
	return []byte("{}"), nil
}

// IngestLogs processes incoming OTLP/HTTP logs payload.
func (s *IngestService) IngestLogs(ctx context.Context, contentType, contentEncoding string, rawData []byte) ([]byte, error) {
	release, err := s.acquireIngestSlot()
	if err != nil {
		return nil, err
	}
	defer release()

	data, err := decompressIfNeeded(contentEncoding, rawData, s.maxDecompressedBytes)
	if err != nil {
		return nil, err
	}

	req := plogotlp.NewExportRequest()
	if isProtobuf(contentType) {
		if err := req.UnmarshalProto(data); err != nil {
			return nil, fmt.Errorf("%w: failed to unmarshal protobuf logs: %v", ErrInvalidPayload, err)
		}
	} else {
		if err := req.UnmarshalJSON(data); err != nil {
			return nil, fmt.Errorf("%w: failed to unmarshal json logs: %v", ErrInvalidPayload, err)
		}
	}

	ld := req.Logs()
	recordCount := ld.LogRecordCount()
	if recordCount > 0 {
		for i := 0; i < ld.ResourceLogs().Len(); i++ {
			rl := ld.ResourceLogs().At(i)
			if sn, ok := rl.Resource().Attributes().Get("service.name"); ok && sn.Str() != "" {
				s.catalogService.RecordService(ctx, sn.Str(), "logs")
			}
		}

		batch, err := parquet.LogsToRecordBatch(s.alloc, ld)
		if err != nil {
			return nil, fmt.Errorf("%w: failed to convert logs to arrow batch: %v", ErrStorageUnavailable, err)
		}
		defer batch.Release()

		filename := invertedTimestampFilename("logs", time.Now())
		localPath, err := s.writer.WriteAtomic("logs", filename, batch)
		if err != nil {
			return nil, fmt.Errorf("%w: failed to write logs parquet: %v", ErrStorageUnavailable, err)
		}

		if err := s.commitAndCleanup(ctx, "logs", localPath); err != nil {
			return nil, err
		}
		s.logger.Info("Ingested logs batch", zap.Int("records", recordCount), zap.String("filename", filename))
	}

	if isProtobuf(contentType) {
		resp := plogotlp.NewExportResponse()
		return resp.MarshalProto()
	}
	return []byte("{}"), nil
}

// commitAndCleanup commits a staged local Parquet file to DuckLake and removes the local
// staging file regardless of outcome (on failure, a retryable 503 is returned to the client).
func (s *IngestService) commitAndCleanup(ctx context.Context, signal, localPath string) error {
	if s.lakehouse == nil || localPath == "" {
		return nil
	}
	defer func() {
		if err := os.Remove(localPath); err != nil && !os.IsNotExist(err) {
			s.logger.Warn("Failed to remove local staged parquet file",
				zap.String("signal", signal),
				zap.String("path", localPath),
				zap.Error(err),
			)
		}
	}()

	if err := s.lakehouse.CommitParquet(ctx, signal, localPath); err != nil {
		s.logger.Error("Failed to commit batch to DuckLake",
			zap.String("signal", signal),
			zap.Error(err),
			zap.String("path", localPath),
		)
		return fmt.Errorf("%w: failed to commit %s batch: %v", ErrStorageUnavailable, signal, err)
	}
	return nil
}

func decompressIfNeeded(encoding string, data []byte, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = defaultMaxOTLPDecompressedBytes
	}
	if !strings.EqualFold(strings.TrimSpace(encoding), "gzip") {
		if int64(len(data)) > maxBytes {
			return nil, fmt.Errorf("%w: payload size %d exceeds limit %d bytes", ErrPayloadTooLarge, len(data), maxBytes)
		}
		return data, nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: gzip decompress error: %v", ErrInvalidPayload, err)
	}
	defer func() { _ = reader.Close() }()

	limited := io.LimitReader(reader, maxBytes+1)
	out, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("%w: gzip read error: %v", ErrInvalidPayload, err)
	}
	if int64(len(out)) > maxBytes {
		return nil, fmt.Errorf("%w: decompressed gzip payload exceeds limit of %d bytes", ErrPayloadTooLarge, maxBytes)
	}
	return out, nil
}

func isProtobuf(contentType string) bool {
	return strings.Contains(contentType, "protobuf") || strings.Contains(contentType, "x-protobuf")
}

// invertedTimestampFilename generates an S3 object filename with an inverted timestamp prefix.
// Since S3 ListObjectsV2 returns keys in lexicographical ascending order,
// (math.MaxInt64 - UnixNano()) ensures newer objects have smaller numeric strings,
// causing S3 to natively return newest objects first without any application-side sorting.
func invertedTimestampFilename(signal string, now time.Time) string {
	invertedTs := math.MaxInt64 - now.UnixNano()
	return fmt.Sprintf("%s-%019d-%s.parquet", signal, invertedTs, uuid.New().String()[:8])
}

