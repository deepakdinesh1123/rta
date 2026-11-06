# RTA (Real-Time Analytics)

High-performance, self-hostable observability data pipeline built as a unified **Go Backend Service for OpenTelemetry traces, metrics, and logs**.

RTA ingests streaming OpenTelemetry telemetry via standard OTLP HTTP endpoints (`/v1/traces`, `/v1/metrics`, `/v1/logs`), translates them directly into versioned, immutable Apache Parquet files using Apache Arrow Go v18, streams them to S3-compatible object storage (SeaweedFS, MinIO, AWS S3), and serves an authenticated streaming byte-range storage proxy with in-memory Parquet footer caching for instant zero-copy analytical queries using DuckDB (CLI, server, and in-browser DuckDB-Wasm).

---

## Architecture Overview

```text
Application / telemetrygen (Traces, Metrics, Logs)
          |
          | OTLP/HTTP Protobuf or JSON (:8080/v1/traces, :8080/v1/metrics, :8080/v1/logs)
          v
RTA Go Backend Service (rta-backend)
  - Direct OTLP HTTP Ingestion Handlers
  - Apache Arrow Go v18 Columnar Normalizers
  - Atomic Parquet Writer (staging -> sync -> rename)
  - S3 Streaming Uploader
  - In-Memory Parquet Footer LRU Cache
  - Streaming Byte-Range Storage Proxy (/api/v1/storage/*)
  - Partition-Pruning Query Manifest Provider (/api/v1/query/manifest)
          |
          +-----------------------+
          |                       |
          v                       v
Local Persistent Spool     S3-Compatible Object Storage
(/spool/*.spool)           (Local SeaweedFS / AWS S3)
                                  ^
                                  | Range GET
                                  v
                      Backend Storage Proxy
                                  ^
                                  | Range GET (cached footers)
                                  v
                      DuckDB (CLI & DuckDB-Wasm in Web Dashboard)
```

---

## Features

- **Direct In-Process Ingestion**: High-throughput OTLP HTTP receiver (`/v1/traces`, `/v1/metrics`, `/v1/logs`) supporting compressed Protobuf and JSON without requiring an external OpenTelemetry Collector.
- **Columnar Arrow Schemas**: 18-column trace schema, 22-column unified metric schema (Gauge, Sum, Histogram, ExpHistogram, Summary), and 16-column log schema matching OpenTelemetry specifications.
- **Explicit Durability**: Atomic staging writes, Snappy/ZSTD compression, dictionary encoding, and `fsync` (`file.Sync()`) before publishing.
- **Private S3 Object Storage**: Immediate streaming upload to SeaweedFS, MinIO, or AWS S3 with path-style URL support and automatic bucket provisioning.
- **Authenticated Storage Proxy & Footer Cache**: Streaming HTTP byte-range proxy (`/api/v1/storage/*`) with LRU caching of Parquet footers in RAM, eliminating pre-signed URLs and accelerating DuckDB queries.
- **DuckDB Analytical Verification**: Zero-copy projection and filter pushdowns over local or S3 Parquet files via DuckDB HTTP range requests.
- **Hermetic Toolchain**: Powered by [devenv](https://devenv.sh) (Nix) with pinned Go 1.26, `oapi-codegen`, DuckDB, SeaweedFS, and MkDocs.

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

# Build backend service binary
devenv tasks run backend:build
```

### 3. Run Pipeline via Docker Compose

Start the full stack (SeaweedFS, Backend Service, and Dashboard):
```bash
docker compose up -d
```
Access the dashboard at `http://localhost:3000`.

To generate synthetic telemetry on demand:
```bash
docker compose --profile telemetry up telemetrygen
# or run via devenv task:
devenv tasks run telemetry:generate
```

Verify output Parquet files in S3 using DuckDB:
```bash
devenv tasks run verify:s3:traces
devenv tasks run verify:s3:metrics
devenv tasks run verify:s3:logs
```

---

## Project Roadmap

| Phase | Description | Status |
| :---: | :--- | :---: |
| **0** | **Environment & Docs**: Hermetic Nix toolchain, specifications, MkDocs. | **COMPLETED** |
| **1** | **Initial Pipeline Prototype**: Prototype Arrow conversion and initial Parquet staging pipeline. | **COMPLETED** |
| **2** | **Parquet Engine, Schemas & S3 Storage**: Arrow Go v18 schemas, atomic writer, S3 streaming, DuckDB S3 validation. | **COMPLETED** |
| **3** | **Web Dashboard**: DuckDB-Wasm in-browser query execution, S3 telemetry querying UI, trace waterfall and metric charts. | **COMPLETED** |
| **4** | **Logs Signal & Storage**: OpenTelemetry logs signal (`plog.Logs`) Arrow normalization, logs Parquet table, S3 streaming, and DuckDB validation. | **COMPLETED** |
| **5** | **Go Backend & Storage Proxy**: Unified Go Chi service (`go-chi/chi/v5`), OpenAPI 3.1 contract (`api/openapi.yaml`), direct OTLP HTTP ingestion (`/v1/traces`, `/v1/metrics`, `/v1/logs`), authenticated streaming byte-range storage proxy with in-memory footer caching, and manifest API. Merged parquet exporter engine into backend and eliminated custom collector. | **COMPLETED** |
| **6** | **Durable Spool & WAL Protocol**: Append-only WAL, fsync boundary, rotation worker, startup crash recovery. | Pending |
| **7** | **End-to-End Benchmarks & Compaction**: Real-world benchmark harness across traces, metrics, logs, and small-file compactor. | Pending |
| **8** | **DuckLake Catalog & Enterprise Auth**: Relational metadata catalog, ACID commits, sub-10ms partition pruning, Enterprise SSO / OAuth2 (OIDC) federation, and autonomous AI Agent API key access control. | Future |
| **9** | **Session Replay & Frontend Observability**: `rrweb` DOM mutation recording, client PII masking, columnar Parquet session storage, bi-directional trace correlation, and integrated multi-track player dashboard. | Future |

---

## Documentation

Comprehensive design documents and technical specifications are available in [`docs/`](docs/):
- [Architecture Overview](docs/design/01-architecture-overview.md)
- [OTLP Ingestion & Storage Engine](docs/design/02-otlp-ingestion-and-storage-engine.md)
- [Trace Parquet Schema](docs/tech/parquet-schema-spec.md)
- [Metrics Parquet Schema](docs/tech/metrics-parquet-schema-spec.md)
- [Logs Parquet Schema](docs/tech/logs-parquet-schema-spec.md)
- [Backend Service & Storage Proxy](docs/design/10-backend-service-and-storage-proxy.md)
- [Future Phases & DuckLake Architecture](docs/design/06-future-phases.md)

Run documentation server locally:
```bash
devenv tasks run docs:serve
```

---

## License

Apache-2.0
