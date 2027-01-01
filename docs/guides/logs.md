# Logs

Sutra ingests OpenTelemetry structured logs (`POST /v1/logs`), indexes polymorphic bodies and tokens into Parquet, and correlates every log record with its distributed `trace_id` and `span_id`.

![Sutra Logs Explorer with Severity Distribution and Trace Correlation](../assets/screenshots/logs.png){ .rta-screenshot }

## What You Can Do

- **Severity Filtering**: Filter by `TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`, or `FATAL` and view severity distributions across your selected window.
- **Substring & Attribute Search**: Search across both `body_string` and `log_attributes_json` with safe wildcard escaping.
- **Trace Correlation**: Jump directly from any log entry to the corresponding distributed trace waterfall — or from a span drawer straight to its logs.

## Querying Logs Programmatically

=== "Search Error Logs"

    ```bash
    NOW_NS=$(date +%s)000000000
    START_NS=$(( $(date +%s) - 3600 ))000000000

    curl -X POST http://localhost:8080/api/v1/logs \
      -H "Content-Type: application/json" \
      -H "Accept: application/json" \
      -d "{
        \"time_range\": {
          \"start_time_unix_nano\": $START_NS,
          \"end_time_unix_nano\": $NOW_NS
        },
        \"severity\": [\"ERROR\", \"FATAL\"],
        \"search_query\": \"timeout\",
        \"limit\": 100
      }"
    ```

=== "Severity Distribution"

    ```bash
    curl -X POST http://localhost:8080/api/v1/logs \
      -H "Content-Type: application/json" \
      -H "Accept: application/json" \
      -d "{
        \"time_range\": {
          \"start_time_unix_nano\": $START_NS,
          \"end_time_unix_nano\": $NOW_NS
        },
        \"aggregate_by\": \"severity\"
      }"
    ```
