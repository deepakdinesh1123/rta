# Metrics Parquet Schema & DuckDB Verification Specification

## Schema Specification (Version 1)

Output metric Parquet files are stored under `/output/metrics/*.parquet` and conform strictly to the Parquet Format 2.0+ specification.

### Column Definitions

| Column Name | Arrow Type | Parquet Physical | Parquet Logical | Repetition | Encoding |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `schema_version` | `int32` | `INT32` | None | `REQUIRED` | Plain / RLE |
| `metric_name` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Dictionary |
| `metric_description`| `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Plain |
| `metric_unit` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Dictionary |
| `metric_type` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Dictionary |
| `time_unix_nano` | `int64` | `INT64` | `TIMESTAMP(NANOS, UTC)`| `REQUIRED` | Plain / Delta |
| `start_time_unix_nano`| `int64`| `INT64` | `TIMESTAMP(NANOS, UTC)`| `OPTIONAL` | Plain / Delta |
| `value_double` | `float64` | `DOUBLE` | None | `OPTIONAL` | Plain |
| `value_int` | `int64` | `INT64` | None | `OPTIONAL` | Plain |
| `service_name` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `REQUIRED` | Dictionary |
| `resource_attributes_json` | `utf8` | `BYTE_ARRAY` | `JSON` | `REQUIRED` | Plain |
| `metric_attributes_json` | `utf8` | `BYTE_ARRAY` | `JSON` | `REQUIRED` | Plain |
| `is_monotonic` | `boolean` | `BOOLEAN` | None | `OPTIONAL` | RLE |
| `aggregation_temporality` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Dictionary |
| `histogram_count` | `uint64`| `INT64` | None | `OPTIONAL` | Plain |
| `histogram_sum` | `float64` | `DOUBLE` | None | `OPTIONAL` | Plain |
| `histogram_min` | `float64` | `DOUBLE` | None | `OPTIONAL` | Plain |
| `histogram_max` | `float64` | `DOUBLE` | None | `OPTIONAL` | Plain |
| `histogram_bucket_counts_json` | `utf8` | `BYTE_ARRAY` | `JSON` | `OPTIONAL` | Plain |
| `histogram_explicit_bounds_json`| `utf8` | `BYTE_ARRAY` | `JSON` | `OPTIONAL` | Plain |
| `scope_name` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Dictionary |
| `scope_version` | `utf8` | `BYTE_ARRAY` | `STRING (UTF8)` | `OPTIONAL` | Dictionary |

---

## File-Level Parquet Metadata

The writer injects custom key-value pairs into each metrics Parquet file footer:

| Key | Description | Example |
| :--- | :--- | :--- |
| `rta.schema_version` | Schema version identifier | `"1"` |
| `rta.signal_type` | Telemetry signal | `"metrics"` |
| `rta.segment_id` | Unique ID of source spool segment | `"spool-metrics-20261020-001"` |
| `rta.row_count` | Number of metric data points in file | `"25000"` |
| `rta.min_time_unix_nano` | Minimum timestamp in file | `"1792500000000000000"` |
| `rta.max_time_unix_nano` | Maximum timestamp in file | `"1792500060000000000"` |
| `rta.created_at_utc` | RFC3339 timestamp of generation | `"2026-10-20T14:32:00Z"` |

---

## DuckDB Verification Queries for Metrics

### 1. Schema Inspection
```sql
DESCRIBE SELECT * FROM read_parquet('output/metrics/*.parquet');
```

### 2. Verify Total Metric Count by Type & Service
```sql
SELECT 
    service_name,
    metric_name,
    metric_type,
    count(*) AS total_points,
    min(to_timestamp(time_unix_nano / 1e9)) AS earliest_point,
    max(to_timestamp(time_unix_nano / 1e9)) AS latest_point
FROM read_parquet('output/metrics/*.parquet')
GROUP BY service_name, metric_name, metric_type
ORDER BY service_name, metric_name;
```

### 3. Verify Non-Null Constraints
```sql
SELECT count(*) AS invalid_records 
FROM read_parquet('output/metrics/*.parquet')
WHERE metric_name IS NULL 
   OR metric_type IS NULL 
   OR service_name IS NULL 
   OR time_unix_nano IS NULL;
```
Expected output: `invalid_records = 0`.

