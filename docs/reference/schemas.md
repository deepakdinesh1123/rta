# Table Schemas

All telemetry is stored in DuckLake under the `rta_lake` catalog and partitioned by `service_name`. Use these table and column names in **SQL Studio** (`POST /api/v1/query`).

---

## `rta_lake.traces`

| Column | Type | Description |
| :--- | :--- | :--- |
| `schema_version` | `INT32` | Schema version (`1`). |
| `trace_id` | `VARCHAR` | 32-char hex OpenTelemetry trace ID. |
| `span_id` | `VARCHAR` | 16-char hex span ID. |
| `parent_span_id` | `VARCHAR` | Parent span ID (`NULL` for root spans). |
| `service_name` | `VARCHAR` | Resource `service.name` (partition key). |
| `span_name` | `VARCHAR` | Operation / span name. |
| `start_time_unix_nano` | `BIGINT` | Span start timestamp in nanoseconds. |
| `end_time_unix_nano` | `BIGINT` | Span end timestamp in nanoseconds. |
| `duration_nano` | `BIGINT` | Span duration in nanoseconds (clamped `>= 0`). |
| `span_kind` | `VARCHAR` | `SERVER`, `CLIENT`, `INTERNAL`, `PRODUCER`, `CONSUMER`, `UNSPECIFIED`. |
| `status_code` | `VARCHAR` | `OK`, `ERROR`, `UNSET`. |
| `status_message` | `VARCHAR` | Optional error/status message. |
| `resource_attributes_json` | `VARCHAR` | JSON-encoded resource attributes. |
| `span_attributes_json` | `VARCHAR` | JSON-encoded span attributes. |
| `events_json` | `VARCHAR` | JSON array of span events (`NULL` if none). |
| `links_json` | `VARCHAR` | JSON array of span links (`NULL` if none). |
| `scope_name` / `scope_version` | `VARCHAR` | Instrumentation scope metadata. |

---

## `rta_lake.metrics`

| Column | Type | Description |
| :--- | :--- | :--- |
| `schema_version` | `INT32` | Schema version (`1`). |
| `metric_name` | `VARCHAR` | OpenTelemetry metric name (e.g. `process.memory.usage`). |
| `metric_description` | `VARCHAR` | Human-readable metric description. |
| `metric_unit` | `VARCHAR` | UCUM unit string (e.g. `By`, `ns`, `ms`, `s`, `1`). |
| `metric_type` | `VARCHAR` | `GAUGE`, `SUM`, `HISTOGRAM`, `EXPONENTIAL_HISTOGRAM`, `SUMMARY`. |
| `time_unix_nano` | `BIGINT` | Observation timestamp in nanoseconds. |
| `start_time_unix_nano` | `BIGINT` | Start timestamp for cumulative/delta windows. |
| `value_double` / `value_int` | `DOUBLE` / `BIGINT` | Point value for gauges and sums. |
| `service_name` | `VARCHAR` | Resource `service.name` (partition key). |
| `resource_attributes_json` | `VARCHAR` | JSON-encoded resource attributes. |
| `metric_attributes_json` | `VARCHAR` | JSON-encoded data point attributes. |
| `is_monotonic` | `BOOLEAN` | Whether a `SUM` metric is monotonically increasing. |
| `aggregation_temporality` | `VARCHAR` | `Cumulative` or `Delta`. |
| `histogram_count` / `histogram_sum` / `histogram_min` / `histogram_max` | Numeric | Summary stats for histogram data points. |
| `histogram_bucket_counts_json` / `histogram_explicit_bounds_json` | `VARCHAR` | JSON arrays of histogram bucket counts and bounds. |
| `scope_name` / `scope_version` | `VARCHAR` | Instrumentation scope metadata. |

---

## `rta_lake.logs`

| Column | Type | Description |
| :--- | :--- | :--- |
| `schema_version` | `INT32` | Schema version (`1`). |
| `timestamp_unix_nano` | `BIGINT` | Log timestamp in nanoseconds (falls back to `observed_timestamp_unix_nano`). |
| `observed_timestamp_unix_nano` | `BIGINT` | Collector/SDK observed timestamp in nanoseconds. |
| `severity_number` | `INT32` | OTLP numeric severity (`1–24`). |
| `severity_text` | `VARCHAR` | `TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`, `FATAL`. |
| `body_string` | `VARCHAR` | String representation of the log body. |
| `body_json` | `VARCHAR` | Structured JSON body when log body is a map or slice. |
| `body_tokens` | `VARCHAR[]` | Tokenized log terms for fast search. |
| `service_name` | `VARCHAR` | Resource `service.name` (partition key). |
| `trace_id` / `span_id` | `VARCHAR` | Correlated distributed trace & span IDs. |
| `trace_flags` | `UINTEGER` | W3C trace flags. |
| `resource_attributes_json` / `log_attributes_json` / `scope_attributes_json` | `VARCHAR` | JSON-encoded attributes. |
| `scope_name` / `scope_version` | `VARCHAR` | Instrumentation scope metadata. |
