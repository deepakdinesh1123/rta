# Configuration Specification

## Exporter Configuration (`config.go`)

The configuration struct for `parquetexporter` is declared using standard Collector `mapstructure` tags and implements `component.ConfigValidator`.

```go
package parquetexporter

import (
    "errors"
    "time"
    "go.opentelemetry.io/collector/component"
    "go.opentelemetry.io/collector/exporter/exporterhelper"
)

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
    QueueSettings exporterhelper.QueueConfig `mapstructure:"sending_queue"`

    // RetrySettings defines retry backoff timing.
    RetrySettings exporterhelper.RetryConfig `mapstructure:"retry_on_failure"`

    // TimeoutSettings defines request timeout.
    TimeoutSettings exporterhelper.TimeoutConfig `mapstructure:"timeout"`
}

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
    return nil
}
```

---

## Collector Pipeline Configuration (`collector/config.yaml`)

```yaml
receivers:
  otlp:
    protocols:
      grpc:
        endpoint: 0.0.0.0:4317
      http:
        endpoint: 0.0.0.0:4318

processors:
  batch:
    send_batch_size: 8192
    timeout: 1s
    send_batch_max_size: 16384

exporters:
  parquet:
    spool_directory: /var/data/rta/spool
    output_directory: /var/data/rta/output
    max_segment_size_bytes: 33554432 # 32 MiB
    max_segment_duration: 15s
    max_segment_spans: 50000
    compression: snappy
    storage:
      enabled: true
      endpoint: http://127.0.0.1:8333 # Local SeaweedFS S3
      bucket: rta-telemetry
      region: us-east-1
      force_path_style: true
      prefix: ""
    sending_queue:
      enabled: true
      num_consumers: 4
      queue_size: 1000
    retry_on_failure:
      enabled: true
      initial_interval: 1s
      max_interval: 30s
      max_elapsed_time: 5m

service:
  pipelines:
    traces:
      receivers: [otlp]
      processors: [batch]
      exporters: [parquet]
    metrics:
      receivers: [otlp]
      processors: [batch]
      exporters: [parquet]
  telemetry:
    logs:
      level: info
```

---

## Collector Builder Manifest (`collector/builder-config.yaml`)

Used by the OpenTelemetry Collector Builder (`ocb`) to assemble the custom distribution:

```yaml
dist:
  name: rta-collector
  description: OpenTelemetry Collector with Parquet Exporter
  output_path: ./dist
  otelcol_version: 0.119.0

receivers:
  - gomod: go.opentelemetry.io/collector/receiver/otlpreceiver v0.119.0

processors:
  - gomod: go.opentelemetry.io/collector/processor/batchprocessor v0.119.0

exporters:
  - gomod: github.com/deepakdinesh1123/rta/parquetexporter v0.1.0
    path: ../exporter/parquetexporter
```

