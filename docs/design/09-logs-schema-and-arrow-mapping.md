# 09. Logs Schema & Arrow Mapping Design

## Overview

Following the successful implementation of traces and metrics, **Phase 4** extends the RTA pipeline to ingest, normalize, and store OpenTelemetry log telemetry (`plog.Logs`).

Logs represent high-volume, semi-structured event streams emitted by distributed applications, sidecars, and infrastructure. In the RTA pipeline, incoming OTLP logs are mapped into a versioned, immutable 16-column Apache Arrow columnar schema, atomically written to `/output/logs/*.parquet`, and streamed to S3-compatible storage (`s3://<bucket>/logs/...`).

---

## Architecture & Signal Lifecycle

```mermaid
flowchart LR
    OTLPLogs["OTLP Logs\n(POST :8080/v1/logs)"] --> IngestHandler["Backend Ingest Handler\n(IngestLogs)"]
    IngestHandler --> ArrowConv["LogsToRecordBatch\n(16-column Arrow Table)"]
    ArrowConv --> ParquetAtomic["Atomic Parquet Writer\n(/output/logs/*.tmp.parquet -> rename)"]
    ParquetAtomic --> S3Upload["S3 Streaming Uploader\n(s3://rta-telemetry/logs/...)"]
    S3Upload --> ServerQuery["Native DuckDB Executor & Server Query\n(Vectorized Scan & Trace Joins)"]
```

---

## 16-Column Normalized Arrow Schema

The logs table employs a typed, columnar layout that minimizes storage footprint while preserving JSON attribute flexibility:

| Column | Arrow Type | Nullable | Description |
| :--- | :--- | :---: | :--- |
| `schema_version` | `Int32` | No | Schema version constant (currently `2`). |
| `timestamp_unix_nano` | `Int64` | No | Log event generation timestamp in nanoseconds since Unix epoch. Falls back to observed timestamp if unset. |
| `observed_timestamp_unix_nano` | `Int64` | No | Nanoseconds when the log was captured/observed by the ingestion service. |
| `severity_number` | `Int32` | No | Numerical OpenTelemetry severity (1-24), allowing range filters (`>= 17` for Errors). |
| `severity_text` | `String` | No | Canonical severity text (`TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`, `FATAL`). |
| `body_string` | `String` | No | Text representation of the log body, optimized for full-text search. |
| `body_json` | `String` | Yes | Canonical JSON serialization if the body is a structured map or slice; `NULL` for simple strings. |
| `service_name` | `String` | No | Extracted from `resource.attributes["service.name"]` (defaults to `unknown_service`). |
| `trace_id` | `String` | Yes | Hexadecimal 16-byte trace ID for correlation; `NULL` if omitted or empty. |
| `span_id` | `String` | Yes | Hexadecimal 8-byte span ID for correlation; `NULL` if omitted or empty. |
| `trace_flags` | `Uint32` | No | 32-bit W3C trace flags (e.g., sampled). |
| `resource_attributes_json` | `String` | No | Canonical JSON representation of all resource attributes. |
| `log_attributes_json` | `String` | No | Canonical JSON representation of all log-scoped attributes. |
| `scope_name` | `String` | Yes | OpenTelemetry instrumentation scope / logger name. |
| `scope_version` | `String` | Yes | Version of the instrumentation scope. |
| `scope_attributes_json` | `String` | Yes | Canonical JSON representation of scope attributes. |
| `body_tokens` | `List<String>` | Yes | Distinct lowercase alphanumeric tokens of `body_string` (length 2-64, max 128 per record). Term search: `list_contains(body_tokens, lower('timeout'))`. Whole-token match only, not substring; use `body_string ILIKE` for substring. Files written with schema version 1 lack this column. |

---

## Body Polymorphism & Extraction

OpenTelemetry log bodies can take any arbitrary format: primitive strings, integers, floating-point numbers, or complex nested key-value maps. RTA handles this seamlessly via dual-column projection:

1. **`body_string`**:
   - For string bodies: stores the raw string directly without quotes.
   - For structured maps or slices: stores the formatted string output.
   - Enables fast `ILIKE '%term%'` substring searches in DuckDB.
2. **`body_json`**:
   - Populated *only* when `body.Type()` is `pcommon.ValueTypeMap` or `pcommon.ValueTypeSlice`.
   - Serialized to canonical JSON.
   - Enables instant JSON path extraction in DuckDB via `body_json->>'error_code'`.

---

## Trace-to-Log Correlation

Log records that carry `trace_id` and `span_id` enable zero-copy correlation joins directly inside DuckDB:

```sql
SELECT 
    t.trace_id,
    t.service_name,
    t.duration_nano / 1e6 AS duration_ms,
    l.severity_text,
    l.body_string
FROM read_parquet('s3://rta-telemetry/traces/**/*.parquet') t
JOIN read_parquet('s3://rta-telemetry/logs/**/*.parquet') l
  ON t.trace_id = l.trace_id AND t.span_id = l.span_id
WHERE t.status_code = 'ERROR';
```

In the RTA Web Dashboard, clicking `Trace` on any log entry immediately jumps to that trace's waterfall, and opening a span's inspector drawer provides a `View Correlated Logs` shortcut back to the log stream.


---

## Scan Reduction: Bloom Filters & Token Column

- **`trace_id` bloom filter**: Parquet writers enable a split-block bloom filter (FPP 0.01) on `trace_id` for traces and logs. Random trace IDs yield useless min/max statistics, so DuckDB uses the bloom filter to skip row groups on `trace_id = '...'` lookups.
- **`body_tokens`**: A term search can read this small dictionary-encoded column instead of `body_string`. No bloom filter is written on it, because DuckDB does not push bloom filters down into list elements.
- Compaction sorted by `service_name`, then time, is deferred to a future phase.
