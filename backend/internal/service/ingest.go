package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/parquet"
	"github.com/google/uuid"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"
	"go.uber.org/zap"
)

// IngestService handles direct in-process OTLP HTTP ingestion for traces, metrics, and logs.
type IngestService struct {
	writer          *parquet.ParquetWriter
	uploader        *parquet.S3Uploader
	servicesService *ServicesService
	logger          *zap.Logger
	alloc           memory.Allocator
}

// NewIngestService initializes a new IngestService.
func NewIngestService(cfg *config.Config, servicesService *ServicesService, logger *zap.Logger) (*IngestService, error) {
	writer := parquet.NewParquetWriter(cfg.OutputDir, cfg.Compression)

	storageCfg := parquet.StorageConfig{
		Enabled:        true,
		Endpoint:       cfg.S3.Endpoint,
		Bucket:         cfg.S3.Bucket,
		Region:         cfg.S3.Region,
		ForcePathStyle: cfg.S3.ForcePathStyle,
		Prefix:         "",
	}

	uploader, err := parquet.NewS3Uploader(storageCfg, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize s3 uploader: %w", err)
	}

	// Ensure destination bucket exists
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := uploader.EnsureBucket(ctx); err != nil {
		logger.Warn("Failed to ensure S3 bucket exists during ingest startup", zap.Error(err))
	}

	return &IngestService{
		writer:          writer,
		uploader:        uploader,
		servicesService: servicesService,
		logger:          logger,
		alloc:           memory.NewGoAllocator(),
	}, nil
}

// IngestTraces processes incoming OTLP/HTTP traces payload.
func (s *IngestService) IngestTraces(ctx context.Context, contentType, contentEncoding string, rawData []byte) ([]byte, error) {
	data, err := decompressIfNeeded(contentEncoding, rawData)
	if err != nil {
		return nil, err
	}

	req := ptraceotlp.NewExportRequest()
	if isProtobuf(contentType) {
		if err := req.UnmarshalProto(data); err != nil {
			return nil, fmt.Errorf("failed to unmarshal protobuf traces: %w", err)
		}
	} else {
		if err := req.UnmarshalJSON(data); err != nil {
			return nil, fmt.Errorf("failed to unmarshal json traces: %w", err)
		}
	}

	td := req.Traces()
	spanCount := td.SpanCount()
	if spanCount > 0 {
		// Discover services
		for i := 0; i < td.ResourceSpans().Len(); i++ {
			rs := td.ResourceSpans().At(i)
			if sn, ok := rs.Resource().Attributes().Get("service.name"); ok && sn.Str() != "" {
				s.servicesService.RecordService(ctx, sn.Str(), "traces")
			}
		}

		batch, err := parquet.TracesToRecordBatch(s.alloc, td)
		if err != nil {
			return nil, fmt.Errorf("failed to convert traces to arrow batch: %w", err)
		}
		defer batch.Release()

		filename := invertedTimestampFilename("traces", time.Now())
		localPath, err := s.writer.WriteAtomic("traces", filename, batch)
		if err != nil {
			return nil, fmt.Errorf("failed to write traces parquet: %w", err)
		}

		if s.uploader != nil {
			if _, err := s.uploader.UploadFile(ctx, localPath, "traces"); err != nil {
				s.logger.Error("Failed to upload traces to S3", zap.Error(err), zap.String("path", localPath))
			}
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
	data, err := decompressIfNeeded(contentEncoding, rawData)
	if err != nil {
		return nil, err
	}

	req := pmetricotlp.NewExportRequest()
	if isProtobuf(contentType) {
		if err := req.UnmarshalProto(data); err != nil {
			return nil, fmt.Errorf("failed to unmarshal protobuf metrics: %w", err)
		}
	} else {
		if err := req.UnmarshalJSON(data); err != nil {
			return nil, fmt.Errorf("failed to unmarshal json metrics: %w", err)
		}
	}

	md := req.Metrics()
	pointCount := md.DataPointCount()
	if pointCount > 0 {
		for i := 0; i < md.ResourceMetrics().Len(); i++ {
			rm := md.ResourceMetrics().At(i)
			if sn, ok := rm.Resource().Attributes().Get("service.name"); ok && sn.Str() != "" {
				s.servicesService.RecordService(ctx, sn.Str(), "metrics")
			}
		}

		batch, err := parquet.MetricsToRecordBatch(s.alloc, md)
		if err != nil {
			return nil, fmt.Errorf("failed to convert metrics to arrow batch: %w", err)
		}
		defer batch.Release()

		filename := invertedTimestampFilename("metrics", time.Now())
		localPath, err := s.writer.WriteAtomic("metrics", filename, batch)
		if err != nil {
			return nil, fmt.Errorf("failed to write metrics parquet: %w", err)
		}

		if s.uploader != nil {
			if _, err := s.uploader.UploadFile(ctx, localPath, "metrics"); err != nil {
				s.logger.Error("Failed to upload metrics to S3", zap.Error(err), zap.String("path", localPath))
			}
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
	data, err := decompressIfNeeded(contentEncoding, rawData)
	if err != nil {
		return nil, err
	}

	req := plogotlp.NewExportRequest()
	if isProtobuf(contentType) {
		if err := req.UnmarshalProto(data); err != nil {
			return nil, fmt.Errorf("failed to unmarshal protobuf logs: %w", err)
		}
	} else {
		if err := req.UnmarshalJSON(data); err != nil {
			return nil, fmt.Errorf("failed to unmarshal json logs: %w", err)
		}
	}

	ld := req.Logs()
	recordCount := ld.LogRecordCount()
	if recordCount > 0 {
		for i := 0; i < ld.ResourceLogs().Len(); i++ {
			rl := ld.ResourceLogs().At(i)
			if sn, ok := rl.Resource().Attributes().Get("service.name"); ok && sn.Str() != "" {
				s.servicesService.RecordService(ctx, sn.Str(), "logs")
			}
		}

		batch, err := parquet.LogsToRecordBatch(s.alloc, ld)
		if err != nil {
			return nil, fmt.Errorf("failed to convert logs to arrow batch: %w", err)
		}
		defer batch.Release()

		filename := invertedTimestampFilename("logs", time.Now())
		localPath, err := s.writer.WriteAtomic("logs", filename, batch)
		if err != nil {
			return nil, fmt.Errorf("failed to write logs parquet: %w", err)
		}

		if s.uploader != nil {
			if _, err := s.uploader.UploadFile(ctx, localPath, "logs"); err != nil {
				s.logger.Error("Failed to upload logs to S3", zap.Error(err), zap.String("path", localPath))
			}
		}
		s.logger.Info("Ingested logs batch", zap.Int("records", recordCount), zap.String("filename", filename))
	}

	if isProtobuf(contentType) {
		resp := plogotlp.NewExportResponse()
		return resp.MarshalProto()
	}
	return []byte("{}"), nil
}

func decompressIfNeeded(encoding string, data []byte) ([]byte, error) {
	if encoding != "gzip" {
		return data, nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("gzip decompress error: %w", err)
	}
	defer func() { _ = reader.Close() }()
	return io.ReadAll(reader)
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

