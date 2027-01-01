---
hide:
  - navigation
  - toc
---

<div class="rta-hero" markdown>
<span class="rta-hero-badge">v0.0.1 Alpha · Self-Hosted OpenTelemetry</span>

# Observability without the cluster tax.

**Sutra** is a lightweight, self-hosted observability platform for OpenTelemetry **traces, metrics, and logs** — powered by Apache Parquet, DuckLake, and server-side DuckDB.

<div class="rta-hero-actions" markdown>
[Get Started in 60 Seconds](getting-started/quickstart.md){ .md-button .md-button--primary }
[Send Telemetry](getting-started/sending-telemetry.md){ .md-button }
[Explore SQL Studio](guides/sql-studio.md){ .md-button }
</div>
</div>

![Sutra Traces Explorer and Distributed Waterfall](assets/screenshots/traces.png){ .rta-screenshot }

---

## Everything you need in one stack

<div class="grid cards" markdown>

-   :material-lightning-bolt:{ .lg .middle } **Direct OTLP/HTTP Ingestion**

    ---

    Point any OpenTelemetry SDK or collector straight at `:8080/v1/{traces,metrics,logs}` using standard Protobuf or JSON — no intermediary collector required.

    [:octicons-arrow-right-24: Send Telemetry](getting-started/sending-telemetry.md)

-   :material-database-outline:{ .lg .middle } **Parquet & DuckLake on Private S3**

    ---

    Telemetry lands as immutable Apache Parquet files in your own S3-compatible bucket (SeaweedFS, MinIO, or AWS S3) with ACID DuckLake catalog commits and partition pruning.

    [:octicons-arrow-right-24: Self-Hosting & Deployment](guides/deployment.md)

-   :material-chart-timeline-variant:{ .lg .middle } **Traces, Metrics & Logs**

    ---

    Inspect distributed trace waterfalls, latency histograms, two-stage metric rollups with reset-aware counters, and trace-correlated logs from a single fast UI.

    [:octicons-arrow-right-24: Traces](guides/traces.md) · [:octicons-arrow-right-24: Metrics](guides/metrics.md) · [:octicons-arrow-right-24: Logs](guides/logs.md)

-   :material-console:{ .lg .middle } **Sandboxed SQL Studio**

    ---

    Run analytical DuckDB SQL directly against `rta_lake.traces`, `rta_lake.metrics`, and `rta_lake.logs` with AST validation, scan limits, and Apache Arrow IPC streaming.

    [:octicons-arrow-right-24: SQL Studio Guide](guides/sql-studio.md)

</div>

---

## Up and running in 60 seconds

```bash
git clone https://github.com/deepakdinesh1123/rta.git
cd rta
docker compose up -d
```

Open the dashboard at **`http://localhost:3000`** and send OTLP/HTTP traffic to **`http://localhost:8080`**.

```bash
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:8080
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
```

---

## How it works

```mermaid
flowchart LR
    Apps["Your Services<br/>(OTLP/HTTP)"] -->|"Traces, Metrics, Logs"| Backend["Sutra Backend<br/>(Go · Arrow · DuckDB)"]
    Backend <-->|"Parquet & DuckLake"| S3[("Private S3<br/>(SeaweedFS / AWS S3)")]
    Backend -->|"Arrow IPC"| UI["Web Dashboard<br/>(React · Observable Plot)"]
```

- **S3 stays strictly private**: no pre-signed URLs, no public buckets, no browser-side Parquet reads.
- **Query isolation**: read-only DuckDB query workers are isolated from ingestion writes with bounded memory, admission control, and LRU caching.
- **Open standards**: standard OTLP on the way in, standard Parquet on disk, standard SQL & Arrow IPC on the way out.
