# Quickstart

Get Sutra running locally with Docker Compose in under a minute.

## Prerequisites

- [Docker](https://docs.docker.com/get-docker/) & Docker Compose v2

## 1. Start Sutra

```bash
git clone https://github.com/deepakdinesh1123/rta.git
cd rta
docker compose up -d
```

This starts four services:

| Service | Purpose | URL / Port |
| :--- | :--- | :--- |
| **Dashboard** | Web UI for Services, Traces, Metrics, Logs, and SQL Studio | http://localhost:3000 |
| **Backend** | OTLP/HTTP ingestion + server-side DuckDB query API | http://localhost:8080 |
| **SeaweedFS** | Private S3-compatible object storage (bound to `127.0.0.1`) | `127.0.0.1:8333` |
| **SeaweedFS Init** | One-shot bucket initializer (`rta-telemetry`) | Exits after init |

Verify the backend is healthy and ready:

```bash
curl http://localhost:8080/api/v1/ready
```

```json
{
  "status": "ready",
  "checks": {
    "database": true,
    "output_disk": true,
    "s3_storage": true,
    "spool_disk": true
  }
}
```

## 2. Generate Sample Telemetry

### Option A: Bundled Telemetry Generator (Historical 14-day dataset)

```bash
docker compose --profile telemetry run --rm telemetrygen
```

### Option B: Lightweight Live Microservices Demo (HotROD + OTel Collector)

If you want continuous live traces and host/container metrics without spinning up a heavy cluster:

```bash
cd demo && docker compose up -d
```

Open http://localhost:8088 to trigger on-demand distributed traces across 6 simulated services (`frontend`, `customer`, `driver`, `route`, `redis-manual`, `mysql`).

## 3. Open the Dashboard

Visit **http://localhost:3000**:

![Sutra Services Overview](../assets/screenshots/services.png){ .rta-screenshot }

1. **Services** — see active services, request throughput, error rates, and p95 latency.
2. **Traces** — filter traces, inspect latency histograms, and click any trace to open the full waterfall.
3. **Metrics** — search any metric, switch aggregations (`avg`, `sum`, `min`, `max`, `count`), and view unit-scaled charts.
4. **Logs** — search log messages, filter by severity, and jump directly from a log line to its parent trace.
5. **SQL Studio** — write custom DuckDB SQL against `rta_lake.traces`, `rta_lake.metrics`, and `rta_lake.logs`.

## 4. Stop or Reset

```bash
# Stop containers (preserves persisted data in Docker volumes)
docker compose down

# Stop and wipe all local data for a fresh start
docker compose down -v
```
