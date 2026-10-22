# Parquet Schema & DuckDB Verification Specification

## Schema Specification (Version 1)

The output Parquet file conforms strictly to the Parquet Format 2.0+ specification.

### Column Definitions

| Column Name | Arrow Type | Parquet Physical | Parquet Logical | Repetition | Encoding |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `schema_version` | `int32` | `INT32` | None | `REQUIRED` | Plain / RLE |
| `trace_id` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Plain / DeltaByteArray |
| `span_id` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Plain |
| `parent_span_id` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Plain |
| `service_name` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Dictionary |
| `span_name` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Dictionary / Plain |
| `start_time_unix_nano`| `int64` | `INT64` | `TIMESTAMP(NANOS, UTC)`| `REQUIRED` | Plain / Delta |
| `end_time_unix_nano` | `int64` | `INT64` | `TIMESTAMP(NANOS, UTC)`| `REQUIRED` | Plain / Delta |
| `duration_nano` | `int64` | `INT64` | None | `REQUIRED` | Plain |
| `span_kind` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Dictionary |
| `status_code` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Dictionary |
| `status_message` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Plain |
| `resource_attributes_json` | `utf8` | `BYTE_ARRAY` | `JSON` | `REQUIRED` | Plain |
| `span_attributes_json` | `utf8` | `BYTE_ARRAY` | `JSON` | `REQUIRED` | Plain |
| `events_json` | `utf8` | `BYTE_ARRAY` | `JSON` | `OPTIONAL` | Plain |
| `links_json` | `utf8` | `BYTE_ARRAY` | `JSON` | `OPTIONAL` | Plain |
| `scope_name` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Dictionary |
| `scope_version` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Dictionary |

---

## Writer Properties

- **Row Group Size**: Default `50,000` to `100,000` rows per row group.
- **Dictionary Encoding**: Enabled for string columns with low cardinality (`service_name`, `span_kind`, `status_code`, `scope_name`).
- **Compression**: `SNAPPY` (default) or `ZSTD` (level 3).
- **Data Page Size**: `1 MiB` (1,048,576 bytes).

---

## DuckDB CLI Validation Queries

DuckDB CLI is the primary analytical engine used to verify file correctness, performance, and schema adherence.

### 1. Schema Inspection
```sql
DESCRIBE SELECT * FROM read_parquet('output/*.parquet');
```

### 2. Verify Total Row Count & Services
```sql
SELECT 
    service_name,
    count(*) AS total_spans,
    count(DISTINCT trace_id) AS total_traces,
    min(to_timestamp(start_time_unix_nano / 1e9)) AS earliest_span,
    max(to_timestamp(start_time_unix_nano / 1e9)) AS latest_span
FROM read_parquet('output/*.parquet')
GROUP BY service_name;
```

### 3. Latency Distribution (Percentiles in Milliseconds)
```sql
SELECT 
    service_name,
    span_name,
    round(quantile_cont(duration_nano / 1e6, 0.50), 2) AS p50_ms,
    round(quantile_cont(duration_nano / 1e6, 0.90), 2) AS p90_ms,
    round(quantile_cont(duration_nano / 1e6, 0.99), 2) AS p99_ms,
    count(*) AS span_count
FROM read_parquet('output/*.parquet')
GROUP BY service_name, span_name
ORDER BY p99_ms DESC;
```

### 4. Trace Waterfall Assembly
```sql
SELECT 
    span_id,
    parent_span_id,
    service_name,
    span_name,
    (duration_nano / 1e6) AS duration_ms,
    (start_time_unix_nano - min(start_time_unix_nano) OVER (PARTITION BY trace_id)) / 1e6 AS offset_ms,
    span_attributes_json
FROM read_parquet('output/*.parquet')
WHERE trace_id = '4bf92f3577b34da6a3ce929d0e0e4736'
ORDER BY start_time_unix_nano ASC;
```

### 5. Query JSON Attributes Directly
```sql
SELECT 
    span_id,
    service_name,
    span_attributes_json->>'http.method' AS http_method,
    span_attributes_json->>'http.status_code' AS http_status,
    span_attributes_json->>'http.route' AS http_route
FROM read_parquet('output/*.parquet')
WHERE span_attributes_json->>'http.status_code' IS NOT NULL;
```

