package parquetexporter

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/google/uuid"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/exporter"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"
)

type parquetExporter struct {
	cfg      *Config
	logger   *zap.Logger
	writer   *ParquetWriter
	uploader *S3Uploader
	alloc    memory.Allocator

	spanCount   int64
	metricCount int64
	logCount    int64
}

func newParquetExporter(cfg *Config, set exporter.Settings) *parquetExporter {
	uploader, err := NewS3Uploader(cfg.Storage, set.Logger)
	if err != nil {
		set.Logger.Warn("Failed to initialize S3 uploader", zap.Error(err))
	}

	return &parquetExporter{
		cfg:      cfg,
		logger:   set.Logger,
		writer:   NewParquetWriter(cfg.OutputDirectory, cfg.Compression),
		uploader: uploader,
		alloc:    memory.NewGoAllocator(),
	}
}

func (e *parquetExporter) Start(ctx context.Context, host component.Host) error {
	e.logger.Info("Starting parquet exporter",
		zap.String("spool_directory", e.cfg.SpoolDirectory),
		zap.String("output_directory", e.cfg.OutputDirectory),
		zap.String("compression", e.cfg.Compression),
		zap.Bool("storage_enabled", e.cfg.Storage.Enabled),
	)

	if e.uploader != nil {
		if err := e.uploader.EnsureBucket(ctx); err != nil {
			e.logger.Warn("Failed to ensure S3 bucket exists", zap.Error(err))
		}
	}
	return nil
}

func (e *parquetExporter) Shutdown(ctx context.Context) error {
	e.logger.Info("Shutting down parquet exporter",
		zap.Int64("total_spans_received", atomic.LoadInt64(&e.spanCount)),
		zap.Int64("total_metrics_received", atomic.LoadInt64(&e.metricCount)),
		zap.Int64("total_logs_received", atomic.LoadInt64(&e.logCount)),
	)
	return nil
}

func (e *parquetExporter) ConsumeTraces(ctx context.Context, td ptrace.Traces) error {
	spanCount := td.SpanCount()
	if spanCount == 0 {
		return nil
	}

	batch, err := TracesToRecordBatch(e.alloc, td)
	if err != nil {
		return fmt.Errorf("failed to convert traces to arrow batch: %w", err)
	}
	defer batch.Release()

	filename := fmt.Sprintf("traces-%d-%s.parquet", time.Now().UnixNano(), uuid.New().String()[:8])
	path, err := e.writer.WriteAtomic("traces", filename, batch)
	if err != nil {
		return fmt.Errorf("failed to write traces parquet: %w", err)
	}

	if e.uploader != nil {
		if _, err := e.uploader.UploadFile(ctx, path, "traces"); err != nil {
			e.logger.Error("Failed to upload traces to S3", zap.Error(err), zap.String("path", path))
		}
	}

	total := atomic.AddInt64(&e.spanCount, int64(spanCount))
	e.logger.Info("Exported traces batch to parquet",
		zap.Int("spans_in_batch", spanCount),
		zap.Int64("cumulative_spans", total),
		zap.String("path", path),
	)
	return nil
}

func (e *parquetExporter) ConsumeMetrics(ctx context.Context, md pmetric.Metrics) error {
	metricCount := md.DataPointCount()
	if metricCount == 0 {
		return nil
	}

	batch, err := MetricsToRecordBatch(e.alloc, md)
	if err != nil {
		return fmt.Errorf("failed to convert metrics to arrow batch: %w", err)
	}
	defer batch.Release()

	filename := fmt.Sprintf("metrics-%d-%s.parquet", time.Now().UnixNano(), uuid.New().String()[:8])
	path, err := e.writer.WriteAtomic("metrics", filename, batch)
	if err != nil {
		return fmt.Errorf("failed to write metrics parquet: %w", err)
	}

	if e.uploader != nil {
		if _, err := e.uploader.UploadFile(ctx, path, "metrics"); err != nil {
			e.logger.Error("Failed to upload metrics to S3", zap.Error(err), zap.String("path", path))
		}
	}

	total := atomic.AddInt64(&e.metricCount, int64(metricCount))
	e.logger.Info("Exported metrics batch to parquet",
		zap.Int("data_points_in_batch", metricCount),
		zap.Int64("cumulative_data_points", total),
		zap.String("path", path),
	)
	return nil
}

func (e *parquetExporter) ConsumeLogs(ctx context.Context, ld plog.Logs) error {
	logCount := ld.LogRecordCount()
	if logCount == 0 {
		return nil
	}

	batch, err := LogsToRecordBatch(e.alloc, ld)
	if err != nil {
		return fmt.Errorf("failed to convert logs to arrow batch: %w", err)
	}
	defer batch.Release()

	filename := fmt.Sprintf("logs-%d-%s.parquet", time.Now().UnixNano(), uuid.New().String()[:8])
	path, err := e.writer.WriteAtomic("logs", filename, batch)
	if err != nil {
		return fmt.Errorf("failed to write logs parquet: %w", err)
	}

	if e.uploader != nil {
		if _, err := e.uploader.UploadFile(ctx, path, "logs"); err != nil {
			e.logger.Error("Failed to upload logs to S3", zap.Error(err), zap.String("path", path))
		}
	}

	total := atomic.AddInt64(&e.logCount, int64(logCount))
	e.logger.Info("Exported logs batch to parquet",
		zap.Int("logs_in_batch", logCount),
		zap.Int64("cumulative_logs", total),
		zap.String("path", path),
	)
	return nil
}
