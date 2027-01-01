# RTA (Real-Time Analytics)

High-performance, self-hostable observability data pipeline built as a unified **Go Backend Service for OpenTelemetry traces, metrics, and logs**.

RTA ingests streaming OpenTelemetry telemetry via standard OTLP HTTP endpoints (`/v1/traces`, `/v1/metrics`, `/v1/logs`), converts batches into versioned, immutable Apache Parquet files using Apache Arrow Go v18, commits them to a DuckLake lakehouse catalog backed by private S3-compatible object storage (SeaweedFS, MinIO, AWS S3), and executes **all analytical queries on the server** using a bounded native DuckDB executor. The web dashboard is a thin client that renders Apache Arrow IPC results with Observable Plot.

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
  - DuckLake Lakehouse Catalog & S3 Uploader
  - Pre-Baked Signal Query Endpoints (/api/v1/traces, /api/v1/metrics, /api/v1/logs)
  - Custom SQL Query Service (POST /api/v1/query): bounded native DuckDB executor, result cache, admission control
  - Query Planning Endpoint (POST /api/v1/query/plan - planned)
          |
          +-----------------------+
          |                       |
          v                       v
Local Persistent Spool     S3-Compatible Object Storage
(/spool/*.spool, Phase 7)  (Local SeaweedFS / AWS S3, strictly private)
                                  ^
                                  | Internal reads (native DuckDB + DuckLake)
                                  |
                      Server Query Service
                                  |
                                  | Arrow IPC result tables (JSON fallback)
                                  v
                      Web Dashboard (thin client, Observable Plot)
```

---

## Features

- **Direct In-Process Ingestion**: High-throughput OTLP HTTP receiver (`/v1/traces`, `/v1/metrics`, `/v1/logs`) supporting compressed Protobuf and JSON without requiring an external OpenTelemetry Collector.
- **Columnar Arrow Schemas**: 18-column trace schema, 22-column unified metric schema (Gauge, Sum, Histogram, ExpHistogram, Summary), and 17-column log schema (with `body_tokens`) matching OpenTelemetry specifications.
- **Explicit Durability & Scan Optimization**: Atomic staging writes, Snappy/ZSTD compression, dictionary encoding, `trace_id` Parquet bloom filters, and `fsync` (`file.Sync()`) before publishing.
- **DuckLake Catalog & Private S3 Storage**: In-process DuckLake lakehouse engine (`go-duckdb/v2`) with SQLite/PostgreSQL metadata catalogs, Hive-partitioned S3 storage (`service_name=*`), and strictly private S3 buckets (no public CORS, no pre-signed URLs).
- **Server-Side Query Engine**:
  - **Standard Signal APIs**: Dedicated `/api/v1/traces`, `/api/v1/metrics`, and `/api/v1/logs` endpoints.
  - **Custom SQL API**: `POST /api/v1/query` with DuckDB JSON AST validation (`json_serialize_sql`), catalog-based scan admission control, bounded worker pool, LRU result cache, and Arrow IPC streaming (with JSON fallback).
  - **Isolated Execution**: Read-only DuckDB query executor isolated from ingestion, with `disabled_filesystems = 'LocalFileSystem'` and memory/thread sandboxing.
- **Thin Web Dashboard**: React + Observable Plot UI consuming Apache Arrow IPC tables directly from the backend — zero browser-side DuckDB-Wasm or client-side Parquet access.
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

Verify output Parquet files in S3 using DuckDB (with server-side credentials):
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
| **3** | **Web Dashboard**: Dashboard UI, traces waterfall, and metric time-series visualizations (migrated to thin client in Phase 6). | **COMPLETED** |
| **4** | **Logs Signal & Storage**: OpenTelemetry logs signal (`plog.Logs`) Arrow normalization, logs Parquet table, S3 streaming, and DuckDB validation. | **COMPLETED** |
| **5** | **Go Backend & OTLP Service**: Unified Go Chi service (`go-chi/chi/v5`), OpenAPI 3.1 contract (`api/openapi.yaml`), direct OTLP HTTP ingestion (`/v1/traces`, `/v1/metrics`, `/v1/logs`). Merged parquet exporter engine into backend and eliminated custom collector. | **COMPLETED** |
| **6** | **Server Query Service**: Server-only query execution (`/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`, `POST /api/v1/query`), Arrow IPC with JSON fallback, bounded native DuckDB executor isolated from ingest, result cache, admission control, and thin-client dashboard. Removed DuckDB-Wasm and the storage proxy. | **COMPLETED** |
| **7** | **Durable Spool & WAL Protocol**: Append-only WAL, fsync boundary, rotation worker, startup crash recovery, and decoupled batched DuckLake commits. | Pending |
| **8** | **End-to-End Benchmarks & Compaction**: Real-world benchmark harness across traces, metrics, logs, and small-file compactor. | Pending |
| **9** | **DuckLake Catalog & Partition Pruning**: In-process DuckLake lakehouse engine (`go-duckdb/v2`), relational metadata catalog (SQLite/PostgreSQL), ACID commits, partition pruning, and Hive-partitioned S3 storage (`service_name=*`). | **COMPLETED** |
| **10** | **Enterprise Auth & Agent Federation**: Enterprise SSO / OAuth2 (OIDC) federation, tenant isolation, and autonomous AI Agent API key access control. | Future |
| **11** | **Session Replay & Frontend Observability**: `rrweb` DOM mutation recording, client PII masking, columnar Parquet session storage, bi-directional trace correlation, and integrated multi-track player dashboard. | Future |

---

## Documentation

Comprehensive design documents and technical specifications are available in [`docs/`](docs/):
- [Architecture Overview](docs/design/01-architecture-overview.md)
- [OTLP Ingestion & Storage Engine](docs/design/02-otlp-ingestion-and-storage-engine.md)
- [Durability & WAL Protocol](docs/design/03-durability-and-wal-protocol.md)
- [Trace Parquet Schema](docs/tech/parquet-schema-spec.md)
- [Metrics Parquet Schema](docs/tech/metrics-parquet-schema-spec.md)
- [Logs Parquet Schema](docs/tech/logs-parquet-schema-spec.md)
- [Backend Service & Query API](docs/design/10-backend-service-and-storage-proxy.md)
- [Server Query Service](docs/design/11-server-query-service.md)
- [Future Phases & DuckLake Architecture](docs/design/06-future-phases.md)

Run documentation server locally:
```bash
devenv tasks run docs:serve
```

---

## License

Apache-2.0
