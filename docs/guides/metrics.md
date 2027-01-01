# Metrics

Sutra ingests OpenTelemetry **Gauges, Sums (Counters & UpDownCounters), Histograms, Exponential Histograms, and Summaries** into a unified DuckLake table and rolls them up using **two-stage (Time → Space) aggregation**.

![Sutra Metrics Explorer with Two-Stage Rollups and Server-Driven Unit Scaling](../assets/screenshots/metrics.png){ .rta-screenshot }

## Accurate Two-Stage Rollups

Naive `SUM()` queries over cumulative OpenTelemetry counters multiply values by scrape frequency (e.g., 6 scrapes per minute = 6× inflation). Sutra avoids this by separating time and space aggregation automatically:

1. **Stage 1 — Time Aggregation (per unique series & bucket)**:
   - **Monotonic Cumulative Counters** (e.g., `container.cpu.usage.total`, `http.server.requests`): computes reset-aware `LAG()` deltas summed per bucket — true per-bucket increase even across container restarts.
   - **Delta Counters**: sums deltas within each bucket.
   - **Gauges & Non-Monotonic UpDownCounters** (e.g., `process.memory.usage`): collapses scrapes per series using `avg`, `min`, or `max` so scrape frequency never inflates totals.
2. **Stage 2 — Space Aggregation (across containers / hosts / services)**:
   - Combines per-series bucket values using your chosen aggregation (`avg`, `sum`, `min`, `max`, or `count`).

## Server-Driven Unit Scaling

Y-axis labels, tooltips, and summary cards automatically format raw units based on server configuration returned by `GET /api/v1/config`:

- **Bytes (`By`, `B`, `bytes`)** → `B`, `KB`, `MB`, `GB`, `TB`
- **Durations (`ns`, `us`, `ms`, `s`)** → `ns`, `µs`, `ms`, `s`, `m`, `h`
- **Currency (`USD`, `$`)** → `$1,234.56`
- **General numbers** → compact `K`, `M`, `G`, `T` suffixes

## Querying Metrics Programmatically

=== "Discover Available Metrics"

    Omit `metric_name` to list all deduplicated metrics active in the time window:

    ```bash
    NOW_NS=$(date +%s)000000000
    START_NS=$(( $(date +%s) - 3600 ))000000000

    curl -X POST http://localhost:8080/api/v1/metrics \
      -H "Content-Type: application/json" \
      -H "Accept: application/json" \
      -d "{
        \"time_range\": {
          \"start_time_unix_nano\": $START_NS,
          \"end_time_unix_nano\": $NOW_NS
        }
      }"
    ```

=== "Time-Series Rollup"

    ```bash
    curl -X POST http://localhost:8080/api/v1/metrics \
      -H "Content-Type: application/json" \
      -H "Accept: application/json" \
      -d "{
        \"time_range\": {
          \"start_time_unix_nano\": $START_NS,
          \"end_time_unix_nano\": $NOW_NS
        },
        \"metric_name\": \"process.memory.usage\",
        \"aggregation\": \"avg\",
        \"step_seconds\": 60
      }"
    ```
