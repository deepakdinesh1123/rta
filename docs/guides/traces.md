# Traces

Sutra gives you end-to-end visibility into distributed requests — from high-level latency distributions down to individual span attributes, events, links, and correlated logs.

![Sutra Traces Explorer with Latency Histogram and Trace Waterfall](../assets/screenshots/traces.png){ .rta-screenshot }

## What You Can Do

- **Trace Search & Filtering**: Filter by service, status (`OK`, `ERROR`), min/max duration, or free-text search across `span_name`, `trace_id`, and `service_name`.
- **Latency Histogram**: Visualize span latency across 12 logarithmic buckets (`< 5ms` to `> 10s`), split by status code.
- **Distributed Waterfall**: Click any trace to reconstruct the full parent-child span hierarchy ordered by start timestamp.
- **Span Inspector**: View full resource attributes, span attributes, events, links, and jump directly to correlated logs for that `trace_id`.

## Querying Traces Programmatically

Use `POST /api/v1/traces` for pre-baked trace search, waterfall retrieval, or aggregations (`summary`, `services`, `latency`, `throughput`, `operations`).

=== "Trace Search (JSON)"

    ```bash
    NOW_NS=$(date +%s)000000000
    START_NS=$(( $(date +%s) - 3600 ))000000000

    curl -X POST http://localhost:8080/api/v1/traces \
      -H "Content-Type: application/json" \
      -H "Accept: application/json" \
      -d "{
        \"time_range\": {
          \"start_time_unix_nano\": $START_NS,
          \"end_time_unix_nano\": $NOW_NS
        },
        \"status_code\": \"ERROR\",
        \"limit\": 20
      }"
    ```

=== "Waterfall by Trace ID"

    ```bash
    curl -X POST http://localhost:8080/api/v1/traces \
      -H "Content-Type: application/json" \
      -H "Accept: application/json" \
      -d "{
        \"time_range\": {
          \"start_time_unix_nano\": $START_NS,
          \"end_time_unix_nano\": $NOW_NS
        },
        \"trace_id\": \"YOUR_TRACE_ID\"
      }"
    ```

=== "RED Metrics by Service"

    ```bash
    curl -X POST http://localhost:8080/api/v1/traces \
      -H "Content-Type: application/json" \
      -H "Accept: application/json" \
      -d "{
        \"time_range\": {
          \"start_time_unix_nano\": $START_NS,
          \"end_time_unix_nano\": $NOW_NS
        },
        \"aggregate_by\": \"services\"
      }"
    ```

!!! tip "Apache Arrow IPC by default"
    Omit `Accept: application/json` (or send `Accept: application/vnd.apache.arrow.stream`) to receive compact binary Apache Arrow IPC streams directly.
