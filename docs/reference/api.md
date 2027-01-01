# API Reference

Sutra's canonical contract is defined in [`api/openapi.yaml`](https://github.com/deepakdinesh1123/rta/blob/main/api/openapi.yaml).

## OTLP Ingestion Endpoints

| Method | Path | Content Types | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/v1/traces` | `application/x-protobuf`, `application/json` | Standard OTLP/HTTP trace ingestion (gzip supported). |
| `POST` | `/v1/metrics` | `application/x-protobuf`, `application/json` | Standard OTLP/HTTP metric ingestion (gzip supported). |
| `POST` | `/v1/logs` | `application/x-protobuf`, `application/json` | Standard OTLP/HTTP log ingestion (gzip supported). |

---

## Server Query Endpoints

All query endpoints require a `time_range` object (`start_time_unix_nano` and `end_time_unix_nano`) and return **Apache Arrow IPC** (`application/vnd.apache.arrow.stream`) by default, or **JSON** when `Accept: application/json` is sent.

| Method | Path | Description |
| :--- | :--- | :--- |
| `POST` | `/api/v1/traces` | Trace search, waterfall by `trace_id`, or aggregations (`latency`, `summary`, `services`, `throughput`, `operations`). |
| `POST` | `/api/v1/metrics` | Metric catalog discovery (omit `metric_name`) or two-stage time-series rollups (`avg`, `sum`, `min`, `max`, `count`). |
| `POST` | `/api/v1/logs` | Log search, severity filtering, trace correlation, or severity distribution (`aggregate_by: "severity"`). |
| `POST` | `/api/v1/query` | Execute a sandboxed, read-only custom DuckDB SQL `SELECT` query against `rta_lake.{traces,metrics,logs}`. |

### Response Headers

| Header | Example | Description |
| :--- | :--- | :--- |
| `Content-Type` | `application/vnd.apache.arrow.stream` | Arrow IPC stream (default) or `application/json`. |
| `X-RTA-Row-Count` | `42` | Number of rows returned. |
| `X-RTA-Cache` | `hit` / `miss` | Whether the result was served from the server LRU cache. |
| `Retry-After` | `5` | Returned on `429` / `503` backpressure responses. |

---

## System & Metadata Endpoints

| Method | Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/services` | List all discovered service names across traces, metrics, and logs. |
| `GET` | `/api/v1/config` | Server-driven frontend bootstrap config (environment, version, time presets, metric color palette, unit scaling rules). |
| `GET` | `/api/v1/health` | Liveness probe (status, version, uptime, goroutines, heap allocation). |
| `GET` | `/api/v1/ready` | Readiness probe checking `database`, `s3_storage`, `spool_disk`, and `output_disk`. |
