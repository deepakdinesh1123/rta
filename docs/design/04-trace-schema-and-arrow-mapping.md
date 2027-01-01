# Trace Schema & Arrow Mapping Design

## Overview

The trace schema defines how OpenTelemetry trace spans represented by `ptrace.Traces` are normalized and mapped to Apache Arrow record batches and immutable Parquet files.

The design objectives are:

1. **Analytical Performance**: Columnar storage optimized for DuckDB scans, filtering by service, trace ID, timestamps, and attributes.
2. **Schema Versioning**: Explicit schema version in data columns and Parquet file metadata to support non-breaking evolution.
3. **Lossless Preservation**: Keep core span identifiers, timestamps, status, and attribute key-values without truncating or silently dropping data.
4. **Native DuckDB & DuckLake Compatibility**: Primitive types and JSON structures that parse efficiently in DuckDB without complex nested extensions.

---

## Schema Definition (Version 1)

| Column Name | Arrow Data Type | Parquet Physical Type | Nullable | Description |
| :--- | :--- | :--- | :---: | :--- |
| `schema_version` | `arrow.PrimitiveTypes.Int32` | `INT32` | No | Constant `1` for v1 schema. |
| `trace_id` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | 32-character lowercase hex string. |
| `span_id` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | 16-character lowercase hex string. |
| `parent_span_id` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | 16-character hex string; empty/null for root spans. |
| `service_name` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | Extracted from `resource.attributes["service.name"]` or `"unknown_service"`. |
| `span_name` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | Span operation name. |
| `start_time_unix_nano` | `arrow.PrimitiveTypes.Int64` | `INT64 (TIMESTAMP_NANOS)` | No | UTC start timestamp in nanoseconds since UNIX epoch. |
| `end_time_unix_nano` | `arrow.PrimitiveTypes.Int64` | `INT64 (TIMESTAMP_NANOS)` | No | UTC end timestamp in nanoseconds since UNIX epoch. |
| `duration_nano` | `arrow.PrimitiveTypes.Int64` | `INT64` | No | Computed duration (`end_time - start_time`). |
| `span_kind` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | String name (`INTERNAL`, `SERVER`, `CLIENT`, `PRODUCER`, `CONSUMER`). |
| `status_code` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | String representation (`UNSET`, `OK`, `ERROR`). |
| `status_message` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | Error or status description string. |
| `resource_attributes_json` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8/JSON)` | No | Canonical JSON serialized map of resource attributes. |
| `span_attributes_json` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8/JSON)` | No | Canonical JSON serialized map of span attributes. |
| `events_json` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8/JSON)` | Yes | Serialized JSON array of span events (timestamp, name, attributes). |
| `links_json` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8/JSON)` | Yes | Serialized JSON array of span links (trace_id, span_id, trace_state, attributes). |
| `scope_name` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | Name of the instrumentation scope / library. |
| `scope_version` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | Version of the instrumentation scope / library. |

---

## Attribute & Complex Structure Representation

### JSON vs. Nested Columnar Types Trade-Off

1. **Nested Structs / Maps**:
   - *Pros*: Columnar projection within attributes.
   - *Cons*: OpenTelemetry attributes are arbitrarily polymorphic (strings, booleans, ints, floats, lists, maps). Dynamic Arrow map schemas require either union types (heavy DuckDB overhead) or complex schemas that break when new attributes appear.
2. **Canonical JSON Serialization (`*_json`)**:
   - *Decision*: Encode arbitrary maps (`resource_attributes_json`, `span_attributes_json`, `events_json`, `links_json`) as canonical, deterministic JSON strings.
   - *DuckDB Synergy*: DuckDB has native high-speed SIMD JSON parsing functions (`span_attributes_json->>'http.status_code'`, `json_extract()`, `json_extract_string()`), allowing zero-loss flexibility with sub-millisecond query performance.

### Example Attribute JSON

```json
{
  "http.method": "GET",
  "http.status_code": 200,
  "http.target": "/api/v1/traces",
  "net.peer.ip": "127.0.0.1",
  "retry_count": 0
}
```

---

## Arrow Schema Construction

In Go using `github.com/apache/arrow-go/v18`:

```go
var TraceSchema = arrow.NewSchema(
    []arrow.Field{
        {Name: "schema_version", Type: arrow.PrimitiveTypes.Int32, Nullable: false},
        {Name: "trace_id", Type: arrow.BinaryTypes.String, Nullable: false},
        {Name: "span_id", Type: arrow.BinaryTypes.String, Nullable: false},
        {Name: "parent_span_id", Type: arrow.BinaryTypes.String, Nullable: true},
        {Name: "service_name", Type: arrow.BinaryTypes.String, Nullable: false},
        {Name: "span_name", Type: arrow.BinaryTypes.String, Nullable: false},
        {Name: "start_time_unix_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
        {Name: "end_time_unix_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
        {Name: "duration_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
        {Name: "span_kind", Type: arrow.BinaryTypes.String, Nullable: false},
        {Name: "status_code", Type: arrow.BinaryTypes.String, Nullable: false},
        {Name: "status_message", Type: arrow.BinaryTypes.String, Nullable: true},
        {Name: "resource_attributes_json", Type: arrow.BinaryTypes.String, Nullable: false},
        {Name: "span_attributes_json", Type: arrow.BinaryTypes.String, Nullable: false},
        {Name: "events_json", Type: arrow.BinaryTypes.String, Nullable: true},
        {Name: "links_json", Type: arrow.BinaryTypes.String, Nullable: true},
        {Name: "scope_name", Type: arrow.BinaryTypes.String, Nullable: true},
        {Name: "scope_version", Type: arrow.BinaryTypes.String, Nullable: true},
    },
    nil,
)
```

---

## File-Level Parquet Metadata

The writer injects custom key-value pairs into the Parquet file footer:

| Key | Description | Example |
| :--- | :--- | :--- |
| `rta.schema_version` | Schema version identifier | `"1"` |
| `rta.signal_type` | Telemetry signal | `"traces"` |
| `rta.segment_id` | Unique ID of source spool segment | `"spool-20261020-001"` |
| `rta.row_count` | Number of spans in the file | `"15000"` |
| `rta.min_start_time_unix_nano` | Minimum span start time | `"1792500000000000000"` |
| `rta.max_end_time_unix_nano` | Maximum span end time | `"1792500012000000000"` |
| `rta.created_at_utc` | RFC3339 timestamp of file generation | `"2026-10-20T14:32:00Z"` |

---

## Compression Codecs

1. **Snappy** (Default):
   - Fast, low CPU overhead, universal support in DuckDB CLI and the native executor.
2. **ZSTD**:
   - Higher compression ratio (~30-40% smaller than Snappy for text/JSON attributes).
   - Supported natively in DuckDB CLI and the native executor.
   - Recommended for high-volume deployments.

