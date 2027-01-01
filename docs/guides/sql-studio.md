# SQL Studio

Sutra lets you run full **DuckDB SQL** directly against your telemetry lakehouse via the web **SQL Studio** or `POST /api/v1/query`.

![Sutra SQL Studio executing DuckDB SQL over DuckLake](../assets/screenshots/sql-studio.png){ .rta-screenshot }

## Available Tables

| Table | Signal | Primary Timestamp Column |
| :--- | :--- | :--- |
| `rta_lake.traces` | Distributed spans | `start_time_unix_nano` |
| `rta_lake.metrics` | Unified metric points | `time_unix_nano` |
| `rta_lake.logs` | Structured log records | `timestamp_unix_nano` |

See the full column list in [Table Schemas](../reference/schemas.md).

---

## Built-In Safety Guardrails

Every custom SQL query passes through multiple server-side protections before touching DuckDB:

1. **Read-Only AST Validation**: Parsed with DuckDB's `json_serialize_sql` — only single `SELECT` statements over `rta_lake.{traces,metrics,logs}` (and query-local CTEs) are permitted. Table functions are allowlisted (`unnest`, `range`, `generate_series`, `repeat`) and introspection/secret functions are blocked.
2. **Mandatory Time-Range Scoping**: All `rta_lake.*` table references are automatically scoped to `time_range` so queries cannot bypass partition pruning or scan limits.
3. **Catalog Scan Limits & Bounded Execution**: DuckLake metadata estimates scan bytes upfront (`QUERY_MAX_SCAN_BYTES`); queries execute on a dedicated read-only DuckDB pool with `disabled_filesystems = 'LocalFileSystem'`, locked configuration, memory/thread caps, and strict timeouts.
4. **Bounded Output & Caching**: Default `LIMIT 1000` (max `10000`), result size caps (`QUERY_MAX_RESULT_BYTES`), and LRU result caching.

---

## Ready-to-Run SQL Recipes

=== "RED Metrics per Service"

    ```sql
    SELECT
      service_name,
      count(*) AS total_spans,
      count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_spans,
      round(count(CASE WHEN status_code = 'ERROR' THEN 1 END) * 100.0 / count(*), 2) AS error_rate_pct,
      round(quantile_cont(duration_nano, 0.95) / 1e6, 2) AS p95_ms,
      round(quantile_cont(duration_nano, 0.99) / 1e6, 2) AS p99_ms
    FROM rta_lake.traces
    GROUP BY service_name
    ORDER BY total_spans DESC;
    ```

=== "Slowest Operations"

    ```sql
    SELECT
      service_name,
      span_name,
      count(*) AS calls,
      round(avg(duration_nano) / 1e6, 2) AS avg_ms,
      round(max(duration_nano) / 1e6, 2) AS max_ms
    FROM rta_lake.traces
    GROUP BY service_name, span_name
    ORDER BY max_ms DESC
    LIMIT 20;
    ```

=== "Correlate Error Logs with Traces"

    ```sql
    SELECT
      l.service_name,
      l.severity_text,
      l.body_string,
      t.span_name,
      round(t.duration_nano / 1e6, 2) AS span_ms,
      l.trace_id
    FROM rta_lake.logs l
    JOIN rta_lake.traces t
      ON l.trace_id = t.trace_id AND l.span_id = t.span_id
    WHERE l.severity_text = 'ERROR'
    ORDER BY l.timestamp_unix_nano DESC
    LIMIT 50;
    ```

=== "Run via API (cURL)"

    ```bash
    NOW_NS=$(date +%s)000000000
    START_NS=$(( $(date +%s) - 3600 ))000000000

    curl -X POST http://localhost:8080/api/v1/query \
      -H "Content-Type: application/json" \
      -H "Accept: application/json" \
      -d "{
        \"sql\": \"SELECT service_name, count(*) AS spans FROM rta_lake.traces GROUP BY service_name ORDER BY spans DESC\",
        \"time_range\": {
          \"start_time_unix_nano\": $START_NS,
          \"end_time_unix_nano\": $NOW_NS
        },
        \"limit\": 50
      }"
    ```
