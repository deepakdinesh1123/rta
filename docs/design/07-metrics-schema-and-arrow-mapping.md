# Metrics Schema & Arrow Mapping Design

## Overview

Alongside traces, **metrics** are a first-class citizen in the RTA pipeline. This specification details how OpenTelemetry metrics represented by `pmetric.Metrics` are ingested, normalized, and mapped to Apache Arrow record batches and immutable Parquet files.

The design principles mirror the traces pipeline:

1. **Single Columnar Table for All Metric Types**: Unifies Gauges, Sums (Counters), and Histograms into a single normalized schema optimized for analytical SQL querying in DuckDB.
2. **Flattened Data Points**: Each metric data point (timestamped sample) becomes a row in Parquet.
3. **Partitioned Storage**: Metrics files are isolated from traces (`/output/metrics/*.parquet`).
4. **Fast Time-Series Scans**: Indexed by `metric_name`, `service_name`, and UTC timestamp nanoseconds.

---

## Supported Metric Data Types

OpenTelemetry defines five metric types:

| OTel Metric Type | Behavior in OTel | Parquet Column Representation |
| :--- | :--- | :--- |
| **Gauge** | Instantaneous scalar value (e.g., CPU %, memory usage) | Populates `value_double` or `value_int`. |
| **Sum** | Cumulative or delta count (e.g., HTTP request counter) | Populates `value_double`/`value_int`, `is_monotonic`, `aggregation_temporality`. |
| **Histogram** | Value distribution with explicit buckets (e.g., request latency) | Populates `histogram_count`, `histogram_sum`, `histogram_min`, `histogram_max`, `histogram_bucket_counts_json`, `histogram_explicit_bounds_json`. |
| **Exponential Histogram** | Dynamic scale buckets | Serialized in `histogram_bucket_counts_json`. |
| **Summary** | Pre-calculated quantiles (legacy) | Quantiles serialized in `summary_quantiles_json`. |

---

## Schema Definition (Version 1)

| Column Name | Arrow Data Type | Parquet Physical Type | Nullable | Description |
| :--- | :--- | :--- | :---: | :--- |
| `schema_version` | `arrow.PrimitiveTypes.Int32` | `INT32` | No | Constant `1` for v1 schema. |
| `metric_name` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | Full metric identifier (e.g., `http.server.request.duration`). |
| `metric_description`| `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | Optional metric description. |
| `metric_unit` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | Unit of measure (e.g., `ms`, `By`, `1`). |
| `metric_type` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | `GAUGE`, `SUM`, `HISTOGRAM`, `EXP_HISTOGRAM`, `SUMMARY`. |
| `time_unix_nano` | `arrow.PrimitiveTypes.Int64` | `INT64 (TIMESTAMP_NANOS)` | No | UTC timestamp of the measurement in nanoseconds. |
| `start_time_unix_nano` | `arrow.PrimitiveTypes.Int64` | `INT64 (TIMESTAMP_NANOS)` | Yes | Start timestamp for cumulative metrics / intervals. |
| `value_double` | `arrow.PrimitiveTypes.Float64` | `DOUBLE` | Yes | Floating-point metric value (for Gauge / Float Sum). |
| `value_int` | `arrow.PrimitiveTypes.Int64` | `INT64` | Yes | Integer metric value (for Int Sum / Int Gauge). |
| `service_name` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | No | Extracted from `resource.attributes["service.name"]`. |
| `resource_attributes_json` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8/JSON)` | No | Canonical JSON map of resource attributes. |
| `metric_attributes_json` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8/JSON)` | No | Canonical JSON map of metric/label attributes. |
| `is_monotonic` | `arrow.FixedWidthTypes.Boolean`| `BOOLEAN` | Yes | `true` if Sum metric strictly increases. |
| `aggregation_temporality` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | `CUMULATIVE` or `DELTA`. |
| `histogram_count` | `arrow.PrimitiveTypes.Uint64` | `INT64` | Yes | Total count of samples in histogram data point. |
| `histogram_sum` | `arrow.PrimitiveTypes.Float64` | `DOUBLE` | Yes | Sum of all sample values in histogram data point. |
| `histogram_min` | `arrow.PrimitiveTypes.Float64` | `DOUBLE` | Yes | Minimum sample value in histogram. |
| `histogram_max` | `arrow.PrimitiveTypes.Float64` | `DOUBLE` | Yes | Maximum sample value in histogram. |
| `histogram_bucket_counts_json` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8/JSON)` | Yes | JSON array of bucket sample counts (`[12, 55, 3]`). |
| `histogram_explicit_bounds_json`| `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8/JSON)` | Yes | JSON array of upper bounds (`[0.05, 0.1, 0.5, 1.0]`). |
| `scope_name` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | Instrumentation scope library name. |
| `scope_version` | `arrow.BinaryTypes.String` | `BYTE_ARRAY (UTF8)` | Yes | Instrumentation scope library version. |

---

## Normalization & Arrow Ingestion

```mermaid
flowchart TD
    OTLP["pmetric.Metrics Batch"] --> Scope["Iterate ResourceMetrics & ScopeMetrics"]
    Scope --> MetricLoop["Iterate Metrics"]
    MetricLoop --> CheckType{"Metric Type?"}
    CheckType -- Gauge --> ExtractGauge["Extract Gauge DataPoints (value_double / int)"]
    CheckType -- Sum --> ExtractSum["Extract Sum DataPoints (monotonicity, temporality)"]
    CheckType -- Histogram --> ExtractHisto["Extract Histogram DataPoints (bounds, counts, min/max)"]
    
    ExtractGauge --> BuildRow["Append Row to Arrow Builders"]
    ExtractSum --> BuildRow
    ExtractHisto --> BuildRow
    
    BuildRow --> RecordBatch["arrow.NewRecordBatch()"]
    RecordBatch --> WriteParquet["Write to /output/metrics/*.parquet"]
```

---

## DuckDB Analytical Queries for Metrics

### 1. Metric Rollup by Time Bucket (e.g. 1-Minute Interval)
```sql
SELECT 
    time_bucket(INTERVAL '1 minute', to_timestamp(time_unix_nano / 1e9)) AS window_start,
    service_name,
    metric_name,
    avg(coalesce(value_double, value_int)) AS avg_value,
    max(coalesce(value_double, value_int)) AS max_value,
    count(*) AS sample_count
FROM read_parquet('output/metrics/*.parquet')
WHERE metric_name = 'process.runtime.go.goroutines'
GROUP BY window_start, service_name, metric_name
ORDER BY window_start DESC;
```

### 2. Request Rate Calculation for Counters (Sum Metrics)
```sql
SELECT 
    time_bucket(INTERVAL '30 seconds', to_timestamp(time_unix_nano / 1e9)) AS window_start,
    metric_attributes_json->>'http.status_code' AS status_code,
    sum(coalesce(value_double, value_int)) AS total_requests
FROM read_parquet('output/metrics/*.parquet')
WHERE metric_name = 'http.server.request.count'
GROUP BY window_start, status_code
ORDER BY window_start ASC;
```

### 3. Histogram P99 Latency Estimation
```sql
SELECT 
    service_name,
    metric_name,
    sum(histogram_sum) / sum(histogram_count) AS calculated_mean_duration_ms,
    max(histogram_max) AS max_duration_ms,
    sum(histogram_count) AS total_observations
FROM read_parquet('output/metrics/*.parquet')
WHERE metric_type = 'HISTOGRAM'
GROUP BY service_name, metric_name;
```

