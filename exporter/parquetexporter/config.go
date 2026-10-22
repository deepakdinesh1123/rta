package parquetexporter

import (
	"errors"
	"time"

	"go.opentelemetry.io/collector/confmap"
	"go.opentelemetry.io/collector/config/configoptional"
	"go.opentelemetry.io/collector/config/configretry"
	"go.opentelemetry.io/collector/exporter/exporterhelper"
)

// Config defines configuration for the parquet exporter.
type Config struct {
	// SpoolDirectory is the local path where in-flight and durable WAL segments are written.
	SpoolDirectory string `mapstructure:"spool_directory"`

	// OutputDirectory is the destination path for finalized Parquet files.
	OutputDirectory string `mapstructure:"output_directory"`

	// MaxSegmentSizeBytes is the threshold size in bytes before rotating a spool segment.
	MaxSegmentSizeBytes int64 `mapstructure:"max_segment_size_bytes"`

	// MaxSegmentDuration is the maximum duration a segment remains open before rotation.
	MaxSegmentDuration time.Duration `mapstructure:"max_segment_duration"`

	// MaxSegmentSpans is the maximum number of spans before rotating a spool segment.
	MaxSegmentSpans int `mapstructure:"max_segment_spans"`

	// Compression defines the Parquet compression codec: "snappy", "zstd", or "none".
	Compression string `mapstructure:"compression"`

	// Storage configures S3-compatible object storage uploading (SeaweedFS / AWS S3).
	Storage StorageConfig `mapstructure:"storage"`

	// QueueSettings defines Collector in-memory retry queue.
	QueueSettings configoptional.Optional[exporterhelper.QueueBatchConfig] `mapstructure:"sending_queue"`

	// RetrySettings defines retry backoff timing.
	RetrySettings configretry.BackOffConfig `mapstructure:"retry_on_failure"`

	// TimeoutSettings defines request timeout.
	TimeoutSettings exporterhelper.TimeoutConfig `mapstructure:"timeout"`
}

// StorageConfig defines object storage configuration (SeaweedFS / AWS S3).
type StorageConfig struct {
	// Enabled specifies whether to upload completed Parquet files to S3.
	Enabled bool `mapstructure:"enabled"`

	// Endpoint is the S3 API endpoint URL (e.g. http://127.0.0.1:8333 for SeaweedFS).
	Endpoint string `mapstructure:"endpoint"`

	// Bucket is the destination S3 bucket name.
	Bucket string `mapstructure:"bucket"`

	// Region is the S3 bucket region (default "us-east-1").
	Region string `mapstructure:"region"`

	// ForcePathStyle forces path-style S3 URLs (required for SeaweedFS and MinIO).
	ForcePathStyle bool `mapstructure:"force_path_style"`

	// Prefix is the key prefix for uploaded files (e.g. "traces/").
	Prefix string `mapstructure:"prefix"`
}

var _ confmap.Validator = (*Config)(nil)

// Validate checks if the exporter configuration is valid.
func (c *Config) Validate() error {
	if c.SpoolDirectory == "" {
		return errors.New("spool_directory cannot be empty")
	}
	if c.OutputDirectory == "" {
		return errors.New("output_directory cannot be empty")
	}
	if c.MaxSegmentSizeBytes <= 0 {
		return errors.New("max_segment_size_bytes must be > 0")
	}
	if c.MaxSegmentDuration < 1*time.Second {
		return errors.New("max_segment_duration must be at least 1s")
	}
	if c.Compression != "snappy" && c.Compression != "zstd" && c.Compression != "none" {
		return errors.New("compression must be 'snappy', 'zstd', or 'none'")
	}
	if c.Storage.Enabled {
		if c.Storage.Endpoint == "" {
			return errors.New("storage.endpoint cannot be empty when storage is enabled")
		}
		if c.Storage.Bucket == "" {
			return errors.New("storage.bucket cannot be empty when storage is enabled")
		}
	}
	return nil
}
