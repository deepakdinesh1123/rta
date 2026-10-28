# RTA (Real-Time Analytics)

High-performance, self-hostable observability data pipeline built as a custom **Go OpenTelemetry Collector exporter for traces and metrics**.

RTA directly translates streaming OpenTelemetry telemetry (`ptrace.Traces` and `pmetric.Metrics`) into versioned, immutable Apache Parquet files using Apache Arrow Go v18, streams them to S3-compatible object storage (SeaweedFS, MinIO, AWS S3), and enables instant zero-copy analytical queries using DuckDB (CLI, server, and in-browser DuckDB-Wasm).

---

## Architecture Overview

```text
Application / telemetrygen (Traces & Metrics)
          |
          | OTLP/gRPC or OTLP/HTTP (:4317 / :4318)
          v
OpenTelemetry Collector (rta-collector)
  - standard OTLP receiver
  - standard batch processors (traces & metrics)
  - custom parquet exporter (parquetexporter)
          |
          v
Temporary Parquet files (/output/.staging/*.tmp.parquet)
          |
          | close + flush + fsync (file.Sync)
          v
Atomically published immutable Parquet files (/output/traces/*.parquet & /output/metrics/*.parquet)
          |
          v (immediate streaming uploader)
S3-Compatible Object Storage (Local SeaweedFS / AWS S3)
          |
          v
DuckDB (CLI & DuckDB-Wasm) S3 Querying via httpfs
```

---

## Features

- **Columnar Arrow Schemas**: 18-column trace schema and 22-column unified metric schema (Gauge, Sum, Histogram, ExpHistogram, Summary) matching OpenTelemetry specifications.
- **Explicit Durability**: Atomic staging writes, Snappy/ZSTD compression, dictionary encoding, and `fsync` (`file.Sync()`) before publishing.
- **S3 Object Storage Streaming**: Immediate streaming upload to SeaweedFS, MinIO, or AWS S3 with path-style URL support and automatic bucket provisioning.
- **DuckDB Analytical Verification**: Zero-copy projection and filter pushdowns over local or S3 Parquet files via DuckDB HTTP range requests.
- **Hermetic Toolchain**: Powered by [devenv](https://devenv.sh) (Nix) with pinned Go 1.26, OpenTelemetry Collector Builder (`ocb`), DuckDB, SeaweedFS, and MkDocs.

---

## Quick Start

### 1. Prerequisites
Install [Nix](https://nixos.org/download/) and [devenv](https://devenv.sh/getting-started/):
```bash
# Enter hermetic dev shell
devenv shell
```

### 2. Available Tasks
```bash
# List all workflow tasks
devenv tasks list

# Run unit tests with race detection and linter
devenv tasks run check:all

# Build custom collector distribution
devenv tasks run collector:build
```

### 3. Run Pipeline via Docker Compose

Start the full stack (SeaweedFS, Collector, and Dashboard):
```bash
docker compose up -d
```
Access the dashboard at `http://localhost:3000`.

To generate synthetic telemetry on demand:
```bash
docker compose --profile telemetry up telemetrygen
# or run as a one-shot container:
docker compose run --rm telemetrygen
```

Verify output Parquet files in S3 using DuckDB:
```bash
devenv tasks run verify:s3:traces
devenv tasks run verify:s3:metrics
```

---

## Project Roadmap

| Phase | Description | Status |
| :---: | :--- | :---: |
| **0** | **Environment & Docs**: Hermetic Nix toolchain, specifications, MkDocs. | **COMPLETED** |
| **1** | **Minimal Exporter Skeleton**: Collector component lifecycle, factory, and OCB distribution. | **COMPLETED** |
| **2** | **Parquet Engine, Schemas & S3 Storage**: Arrow Go v18 schemas, atomic writer, S3 streaming, DuckDB S3 validation. | **COMPLETED** |
| **3** | **Web Dashboard**: DuckDB-Wasm in-browser query execution, S3 telemetry querying UI, trace waterfall and metric charts. | **COMPLETED** |
| **4** | **Logs Signal & Storage**: OpenTelemetry logs signal (`plog.Logs`) Arrow normalization, logs Parquet table, S3 streaming, and DuckDB validation. | **COMPLETED** |
| **5** | **Minimal Go Backend & Storage Proxy**: Minimal Go Chi service (`go-chi/chi/v5`), OpenAPI 3.1 contract (`api/openapi.yaml`), authenticated streaming byte-range storage proxy with in-memory footer caching (pre-signed URLs disallowed for security), OpenObserve-style direct OTLP HTTP ingestion (`/v1/traces`, `/v1/metrics`, `/v1/logs`). | **DOCUMENTED** |
| **6** | **Durable Spool & WAL Protocol**: Append-only WAL, fsync boundary, rotation worker, startup crash recovery. | Pending |
| **7** | **End-to-End Benchmarks & Compaction**: Real-world benchmark harness across traces, metrics, logs, and small-file compactor. | Pending |
| **8** | **DuckLake Catalog & Enterprise Auth**: Relational metadata catalog, ACID commits, sub-10ms partition pruning, Enterprise SSO / OAuth2 (OIDC) federation, and autonomous AI Agent API key access control. | Future |
| **9** | **Session Replay & Frontend Observability**: `rrweb` DOM mutation recording, client PII masking, columnar Parquet session storage, bi-directional trace correlation, and integrated multi-track player dashboard. | Future |

---

## Documentation

Comprehensive design documents and technical specifications are available in [`docs/`](docs/):
- [Architecture Overview](docs/design/01-architecture-overview.md)
- [Collector Exporter Component Design](docs/design/02-collector-exporter-component.md)
- [Trace Parquet Schema](docs/tech/parquet-schema-spec.md)
- [Metrics Parquet Schema](docs/tech/metrics-parquet-schema-spec.md)
- [Future Phases & DuckLake Architecture](docs/design/06-future-phases.md)

Run documentation server locally:
```bash
devenv tasks run docs:serve
```

---

## License

Apache-2.0

