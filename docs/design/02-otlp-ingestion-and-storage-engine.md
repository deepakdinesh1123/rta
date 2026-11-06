# OTLP Ingestion & Storage Engine Design

## Overview

In Phase 5, RTA consolidated its telemetry ingestion and Parquet conversion architecture into a unified, high-performance Go Backend service (`backend/`). Rather than requiring an external OpenTelemetry Collector binary and custom exporter plugin, the backend directly exposes standard OTLP HTTP ingestion endpoints:

- `POST /v1/traces` — OpenTelemetry traces (`ptrace.Traces`) via Protobuf or JSON.
- `POST /v1/metrics` — OpenTelemetry metrics (`pmetric.Metrics`) via Protobuf or JSON.
- `POST /v1/logs` — OpenTelemetry logs (`plog.Logs`) via Protobuf or JSON.

This eliminates Collector deployment complexity, reduces process hops, and unifies the ingestion pipeline, durable spooling, columnar Arrow conversion, S3 uploading, and authenticated storage proxying in a single Go process.

---

## Ingestion Architecture

```mermaid
sequenceDiagram
    participant Client as Application / telemetrygen
    participant Chi as Go Chi Mux & Middlewares
    participant Ingest as OTLP Ingestion Handlers
    participant Normalizer as Arrow Columnar Normalizers
    participant Writer as Atomic Parquet Writer
    participant S3 as S3 Streaming Uploader

    Client->>Chi: POST /v1/traces (application/x-protobuf or application/json)
    Chi->>Ingest: IngestTracesHandler
    Ingest->>Ingest: Unmarshal Protobuf/JSON via ptraceotlp.NewExportRequestFromProto()
    Ingest->>Normalizer: TracesToRecordBatch(traces)
    Normalizer->>Writer: WriteTable(recordBatch)
    Writer->>Writer: Write /output/.staging/*.tmp.parquet + file.Sync()
    Writer->>Writer: os.Rename() -> /output/traces/year=.../*.parquet
    Writer->>S3: UploadFile(ctx, parquetPath, s3Key)
    Writer-->>Ingest: Commit Success
    Ingest-->>Client: 200 OK (ExportResponse)
```

---

## Direct OTLP Ingestion Handlers

The ingestion handlers reside in `backend/internal/service/ingest.go` and `backend/internal/handler/server.go`.

### Protobuf & JSON Unmarshaling

Incoming requests are parsed using the official OpenTelemetry `pdata` packages without depending on the heavy Collector runtime:

```go
func (s *IngestService) IngestTraces(ctx context.Context, body []byte, contentType string) (int, error) {
    req := ptraceotlp.NewExportRequest()
    var err error
    if strings.Contains(contentType, "application/json") {
        err = req.UnmarshalJSON(body)
    } else {
        err = req.UnmarshalProto(body)
    }
    if err != nil {
        return 0, fmt.Errorf("failed to unmarshal traces OTLP payload: %w", err)
    }

    traces := req.Traces()
    spanCount := traces.SpanCount()
    if spanCount == 0 {
        return 0, nil
    }

    // Convert to Arrow Record Batch and write Parquet
    batch, err := parquet.TracesToRecordBatch(traces)
    if err != nil {
        return 0, fmt.Errorf("failed to convert traces to arrow batch: %w", err)
    }
    defer batch.Release()

    if err := s.writer.WriteBatch("traces", batch); err != nil {
        return 0, fmt.Errorf("failed to write traces parquet: %w", err)
    }

    return spanCount, nil
}
```

### Supported Media Types
- `application/x-protobuf`: Standard binary Protobuf wire format (highest throughput, default for OTel SDKs).
- `application/json`: Standard JSON OTLP format for debugging and browser clients.
- `Content-Encoding: gzip` / `zstd`: Automatically handled via decompression middleware.

---

## Concurrency and Thread Safety

1. **Multi-threaded Ingestion**: Chi routes incoming requests to concurrent goroutines.
2. **Batching & Buffering**: Arrow normalizers build thread-isolated record batches using pooled memory buffers.
3. **Mutex Isolation**: The Parquet atomic writer serializes writes per signal (`traces`, `metrics`, `logs`) to avoid file contention.
4. **Streaming S3 Upload**: Completed Parquet files are uploaded asynchronously or synchronously depending on durability requirements, ensuring local files are committed and synced before S3 push.
