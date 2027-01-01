package parquet

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/parquet"
	"github.com/apache/arrow-go/v18/parquet/compress"
	"github.com/apache/arrow-go/v18/parquet/pqarrow"
)

// TraceIDColumn is the column name that receives a Parquet bloom filter.
const TraceIDColumn = "trace_id"

// ParquetWriter handles atomic Parquet file generation for Arrow record batches.
type ParquetWriter struct {
	outputDir   string
	compression string
}

type syncFileWriter struct {
	file *os.File
}

func (w *syncFileWriter) Write(p []byte) (int, error) {
	return w.file.Write(p)
}

func (w *syncFileWriter) Close() error {
	// Guarantee durability via fsync right before closing file
	if err := w.file.Sync(); err != nil {
		_ = w.file.Close()
		return err
	}
	return w.file.Close()
}

// NewParquetWriter creates a new ParquetWriter.
func NewParquetWriter(outputDir string, compression string) *ParquetWriter {
	return &ParquetWriter{
		outputDir:   outputDir,
		compression: compression,
	}
}

// WriteAtomic writes an Arrow RecordBatch to an immutable Parquet file atomically.
// It writes to a temporary staging path, flushes, fsyncs, and renames to the final path.
func (pw *ParquetWriter) WriteAtomic(signal string, filename string, batch arrow.RecordBatch) (string, error) {
	if batch.NumRows() == 0 {
		return "", nil
	}

	targetDir := filepath.Join(pw.outputDir, signal)
	stagingDir := filepath.Join(targetDir, ".staging")
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create staging directory %s: %w", stagingDir, err)
	}

	finalPath := filepath.Join(targetDir, filename)
	tmpPath := filepath.Join(stagingDir, filename+".tmp.parquet")

	tmpFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", fmt.Errorf("failed to create temporary parquet file %s: %w", tmpPath, err)
	}

	// Ensure cleanup on error
	success := false
	defer func() {
		if !success {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	codec := parseCompression(pw.compression)
	propOpts := []parquet.WriterProperty{
		parquet.WithCompression(codec),
		parquet.WithDictionaryDefault(true),
		parquet.WithDataPageSize(1024 * 1024),
	}
	// Bloom filter on trace_id lets DuckDB skip row groups on equality lookups, since
	// random trace IDs give useless min/max statistics.
	if fields := batch.Schema().FieldIndices(TraceIDColumn); len(fields) > 0 {
		ndv := max(batch.NumRows(), 1)
		propOpts = append(propOpts,
			parquet.WithBloomFilterEnabledFor(TraceIDColumn, true),
			parquet.WithBloomFilterFPPFor(TraceIDColumn, 0.01),
			parquet.WithBloomFilterNDVFor(TraceIDColumn, ndv),
		)
	}
	writerProps := parquet.NewWriterProperties(propOpts...)
	arrowWriterProps := pqarrow.DefaultWriterProps()

	syncWriter := &syncFileWriter{file: tmpFile}
	writer, err := pqarrow.NewFileWriter(batch.Schema(), syncWriter, writerProps, arrowWriterProps)
	if err != nil {
		return "", fmt.Errorf("failed to create parquet file writer: %w", err)
	}

	// Append custom RTA file metadata to Parquet footer
	_ = writer.AppendKeyValueMetadata("rta.schema_version", "1")
	_ = writer.AppendKeyValueMetadata("rta.signal_type", signal)
	_ = writer.AppendKeyValueMetadata("rta.row_count", strconv.FormatInt(batch.NumRows(), 10))
	_ = writer.AppendKeyValueMetadata("rta.created_at_utc", time.Now().UTC().Format(time.RFC3339))

	if err := writer.Write(batch); err != nil {
		return "", fmt.Errorf("failed to write record batch to parquet: %w", err)
	}

	// writer.Close() flushes footer data, calls syncWriter.Close() (which fsyncs tmpFile and closes it)
	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("failed to close parquet writer: %w", err)
	}

	// Atomic publish
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", fmt.Errorf("failed to atomically rename %s to %s: %w", tmpPath, finalPath, err)
	}

	success = true
	return finalPath, nil
}

func parseCompression(comp string) compress.Compression {
	switch strings.ToLower(comp) {
	case "zstd":
		return compress.Codecs.Zstd
	case "none", "uncompressed":
		return compress.Codecs.Uncompressed
	case "snappy":
		fallthrough
	default:
		return compress.Codecs.Snappy
	}
}
