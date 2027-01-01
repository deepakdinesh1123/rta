# RTA (Real-Time Analytics)

A lightweight, self-hosted observability platform for OpenTelemetry **traces, metrics, and logs**.

RTA accepts standard OTLP/HTTP telemetry directly, stores it as Parquet in S3-compatible object storage via DuckLake, and runs all queries server-side with DuckDB. It ships with a fast web dashboard for exploring services, trace waterfalls, metrics, logs, and ad-hoc SQL — without needing a heavy cluster to get started.

**[Read the Documentation →](https://deepakdinesh1123.github.io/rta/)**

> **Status:** Early Alpha (`v0.0.1`). Core ingestion, storage, server-side querying, and the dashboard are working; durable WAL spooling and compaction are next.

---

## Why RTA?

- **One binary, zero collector required** — point any OpenTelemetry SDK or collector straight at `:8080/v1/{traces,metrics,logs}` over OTLP/HTTP (Protobuf or JSON).
- **Open formats on object storage** — telemetry lands as immutable Parquet files in private S3 storage (SeaweedFS, MinIO, or AWS S3) managed by DuckLake.
- **Fast server-side queries** — pre-built views for traces, metrics, and logs plus a sandboxed read-only SQL studio powered by DuckDB. S3 stays private and never touches the browser.
- **Built-in web UI** — inspect services, trace waterfalls, latency distributions, two-stage metric rollups, correlated logs, and custom charts out of the box.

---

## Quick Start

Start the full stack (SeaweedFS, RTA backend, and web dashboard) with Docker Compose:

```bash
docker compose up -d
```

- **Dashboard:** http://localhost:3000
- **OTLP/HTTP Endpoint:** http://localhost:8080 (`/v1/traces`, `/v1/metrics`, `/v1/logs`)

### Send Some Test Telemetry

Run the bundled telemetry generator to populate sample traces, metrics, and logs:

```bash
docker compose --profile telemetry run --rm telemetrygen
```

Or point any OpenTelemetry-instrumented app at RTA:

```bash
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:8080
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
```

---

## Local Development

RTA uses [devenv](https://devenv.sh) (Nix) to keep Go, Node, DuckDB, SeaweedFS, and MkDocs pinned and reproducible.

```bash
devenv shell
devenv tasks list
```

Common tasks:

```bash
devenv tasks run check:all       # lint + unit & integration tests
devenv tasks run backend:build   # build rta-backend binary
devenv tasks run docs:serve      # preview docs locally
```

---

## What's Next

- **Durable Spool & WAL** — crash-safe local write-ahead log and batched DuckLake commits.
- **Compaction & Benchmarks** — small-file compaction across signals and end-to-end throughput benchmarks.
- **Auth & Multi-Tenancy** — SSO/OIDC and scoped API keys.
- **Session Replay** — frontend session recording correlated with backend traces.

---

## Documentation

Architecture notes, storage schemas, API contracts, and configuration references live in the hosted docs:

- **Online:** https://deepakdinesh1123.github.io/rta/
- **Source:** [`docs/`](docs/) (run `devenv tasks run docs:serve` locally)

---

## License

Apache-2.0
