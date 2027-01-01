# AGENTS.md — Agent Guidelines & Project Operating Manual

Welcome to **RTA** (Real-Time Analytics) — a high-performance, self-hostable observability data pipeline built as a unified **Go Backend Service for OpenTelemetry traces, metrics, and logs**.

This document serves as the primary operational instruction manual for AI coding agents and human contributors working within this repository.

---

## 1. Mission & Architectural North Star

The project goal is to build an OpenTelemetry traces, metrics, and logs pipeline that:

1. Directly ingests standard OTLP HTTP payloads (`/v1/traces`, `/v1/metrics`, `/v1/logs`) via high-performance Go Chi handlers using `pdata` Protobuf/JSON deserializers.
2. Commits incoming batches to an append-only durable spool (WAL) before acknowledging receipt.
3. Asynchronously transforms durable segments into versioned, immutable Apache Parquet files partitioned into `/output/traces/*.parquet`, `/output/metrics/*.parquet`, and `/output/logs/*.parquet` using Apache Arrow Go v18.
4. Streams immutable Parquet files directly to S3-compatible object storage (SeaweedFS / AWS S3).
5. Executes **all queries on the server** (Phase 6):
   - **Standard & Pre-Baked Signal APIs**: dedicated endpoints for standard UI workflows:
     - `/api/v1/traces`: standard trace search, root spans, and waterfall reconstruction by `trace_id`.
     - `/api/v1/metrics`: standard metric series, rollups, and time-window aggregations.
     - `/api/v1/logs`: standard log search, full-text token matching, and log tailing.
   - **Custom SQL Query API**:
     - `POST /api/v1/query`: runs custom analytical SQL queries (for custom user dashboards, ad-hoc analysis, and alerts) on a bounded native DuckDB executor over DuckLake.
   - **Query Planning API**:
     - `POST /api/v1/query/plan`: planned future endpoint to return the validated/planned SQL execution graph.
   - Returns Apache Arrow results (with JSON fallback via content negotiation). There is no browser-side query execution; S3 and Parquet are never exposed to clients (no pre-signed URLs, no storage proxy).

OpenObserve's ingestion and storage lifecycle serves as our architectural reference (specifically its durable append-only ingestion, direct OTLP HTTP intake, and decoupled analytical Parquet generation).

### Reference Architecture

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
  - Pre-Baked Signal Query Endpoints (/api/v1/traces, /api/v1/metrics, /api/v1/logs)
  - Custom SQL Query Service (POST /api/v1/query): bounded native DuckDB executor, result cache, admission control
  - Query Planning Endpoint (POST /api/v1/query/plan - planned)
          |
          +-----------------------+
          |                       |
          v                       v
Local Persistent Spool     S3-Compatible Object Storage
(/spool/*.spool)           (Local SeaweedFS / AWS S3, strictly private)
                                  ^
                                  | Internal reads (native DuckDB + DuckLake)
                                  |
                      Server Query Service
                                  |
                                  | Arrow IPC result tables
                                  v
                      Web Dashboard (thin client, Observable Plot)
```

---

## 2. Invariants & Rules for Agents

Agents working in this codebase **MUST ALWAYS** uphold the following invariants:

1. **Explicit Durability Boundary**:
   - The backend **MUST NOT** return success (`200 OK`) to `/v1/traces`, `/v1/metrics`, or `/v1/logs` for data that resides only in volatile memory once durable spool is active.
   - Telemetry is considered acknowledged *only* after being written to a durable spool segment and synced via `fsync()` (`file.Sync()`).
2. **Immutable Analytical Output**:
   - Never mutate or append to a completed `.parquet` file.
   - Always write to a temporary path (`.tmp.parquet`), flush, `Sync()`, and atomically rename (`os.Rename()`).
3. **No Phantom Claims**:
   - Do **NOT** claim exactly-once delivery.
   - The pipeline guarantees **at-least-once** delivery with zero loss of acknowledged records across crashes. Deduplication is handled via trace/span IDs, metric series timestamps, or segment IDs.
4. **Mandatory DuckDB Verification**:
   - No phase or PR is complete without reading generated Parquet files using DuckDB CLI and asserting span counts, metric data points, and column attributes.
5. **Memory Bounding & Backpressure**:
   - No unbounded goroutines, channels, or in-memory queues.
   - When spool buffers or queues fill up, surface backpressure by returning HTTP 429 Too Many Requests or 503 Service Unavailable upstream.
6. **Go Idioms & Lakehouse CGO Integration**:
   - Build with `CGO_ENABLED=1` for DuckLake in-process lakehouse engine integration (`go-duckdb`).
   - Run tests with `-race` detection.
   - Handle every error; never silently discard telemetry.
   - Preserve documentation integrity and comments.
7. **Zero Client Access to S3 or Parquet**:
   - S3 storage remains strictly private. No pre-signed URLs, no public CORS, and no client-side Parquet reads.
   - All client data access goes through the server query APIs: standard pre-baked views via `/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`, and custom SQL queries via `POST /api/v1/query`, which return result tables only. There is no browser-side query engine (DuckDB-Wasm).
   - Operators run DuckDB CLI verification with server-side credentials directly against local or S3 Parquet.
   - The legacy storage proxy (`/api/v1/storage/*`) and browser DuckDB-Wasm client have been completely removed in Phase 6.
8. **Testing Strategy (Integration Over Unit Tests)**:
   - **Integration tests are preferred over unit tests.**
   - Write unit tests **only when it is absolutely required** (e.g. complex, isolated algorithmic logic or binary parsing).
   - End-to-end integration workflows (OTLP ingestion -> Spool -> Parquet -> Storage -> DuckDB verification) provide the primary validation of correctness.
9. **Repository Pattern for DB Tables & Canonical OpenAPI DTO Reuse**:
   - Access to database tables (`services` catalog table, `ducklake` lakehouse tables) **MUST** be abstracted behind explicit repository interfaces in `backend/internal/repository/` (`CatalogRepository`, `LakehouseRepository`).
   - Domain services (`CatalogService`, `IngestService`, `QueryService`, `HealthService`) **MUST** depend on repository interfaces, never directly on concrete DB client structs.
   - Do **NOT** invent ad-hoc data structs or DTOs scattered across individual files. Always reuse the canonical data types generated from the OpenAPI contract (`backend/internal/api/`, such as `api.TracesQueryRequest`, `api.ServicesResponse`).

---

## 3. Detailed Documentation Map

Deep design specifications and concrete technical definitions have been separated into modular documentation. **Agents should consult these documents before modifying related subsystems:**

### Design Specifications (`docs/design/`)
- [01. Architecture Overview](file:///Users/deepak/Deepak/github/rta/docs/design/01-architecture-overview.md): High-level system architecture, reference pipelines, and component responsibilities.
- [02. OTLP Ingestion & Storage Engine](file:///Users/deepak/Deepak/github/rta/docs/design/02-otlp-ingestion-and-storage-engine.md): Unified backend ingestion architecture, direct OTLP HTTP handlers, and Arrow/Parquet engine.
- [03. Durability & WAL Protocol Specification](file:///Users/deepak/Deepak/github/rta/docs/design/03-durability-and-wal-protocol.md): Spool framing, fsync boundary, rotation worker, startup crash recovery, and reconciliation algorithm.
- [04. Trace Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/04-trace-schema-and-arrow-mapping.md): Normalization of `ptrace.Traces` to columnar Arrow/Parquet tables and JSON attribute serialization.
- [05. File Rotation & Memory Management Design](file:///Users/deepak/Deepak/github/rta/docs/design/05-rotation-and-memory-management.md): Rotation triggers (size, time, record count), bounded queues, and graceful shutdown sequence.
- [06. Future Phases Architecture](file:///Users/deepak/Deepak/github/rta/docs/design/06-future-phases.md): DuckLake metadata catalog, file manifest API, server query service, spool/commit pipeline, and compaction.
- [07. Metrics Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/07-metrics-schema-and-arrow-mapping.md): Normalization of `pmetric.Metrics`, unified Arrow columnar table for Gauges, Sums, and Histograms, and time-series DuckDB rollups.
- [08. Web Dashboard Architecture](file:///Users/deepak/Deepak/github/rta/docs/design/08-web-dashboard-architecture.md): Thin-client dashboard that renders Arrow results from the server query API, Observable Plot charting, and interaction/debounce patterns.
- [09. Logs Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/09-logs-schema-and-arrow-mapping.md): Normalization of `plog.Logs` to columnar Arrow/Parquet tables, 16-column schema, JSON polymorphic bodies, and trace-to-log correlation.
- [10. Backend Service & Query API Design](file:///Users/deepak/Deepak/github/rta/docs/design/10-backend-service-and-storage-proxy.md): Private S3 security boundary, Chi router architecture, OpenObserve-style direct OTLP ingestion, and the query API surface (legacy storage proxy documented as superseded).

- [11. Server Query Service Design](file:///Users/deepak/Deepak/github/rta/docs/design/11-server-query-service.md): Server-only query execution, wire format (Arrow IPC), typed query kinds, bounded native executor, result cache, admission control, and calibration (Phase 6).

### Technical Specifications (`docs/tech/`)
- [Tech Stack & Compatibility Matrix](file:///Users/deepak/Deepak/github/rta/docs/tech/tech-stack-and-compatibility.md): Pinned versions (Arrow Go v18, Go 1.26+, devenv, SeaweedFS, DuckDB).
- [Spool / WAL Binary Format Specification](file:///Users/deepak/Deepak/github/rta/docs/tech/spool-wal-format-spec.md): Binary header, record framing (`0x01` Traces, `0x02` Metrics, `0x03` Logs), length-prefixing, CRC32, and tail corruption repair.
- [Trace Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/parquet-schema-spec.md): Parquet schema for traces, Arrow datatypes, dictionary encodings, and DuckDB validation queries.
- [Metrics Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/metrics-parquet-schema-spec.md): Parquet schema for metrics, data points, histograms, and DuckDB time-series rollups.
- [Logs Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/logs-parquet-schema-spec.md): Parquet schema for logs, severity levels, polymorphic JSON bodies, and DuckDB verification.
- [OpenAPI Specification](file:///Users/deepak/Deepak/github/rta/api/openapi.yaml): Canonical OpenAPI 3.1 contract for backend query endpoints, catalog/health endpoints, and direct OTLP ingestion.
- [Configuration Specification](file:///Users/deepak/Deepak/github/rta/docs/tech/configuration-spec.md): Backend configuration options and environment variables.
- [Testing & Benchmarking Guide](file:///Users/deepak/Deepak/github/rta/docs/tech/testing-and-benchmarking-guide.md): Unit/integration/crash recovery tests, `telemetrygen` instructions (traces, metrics, logs), and benchmark metrics.
- [Dashboard Technical Specification & Protocols](file:///Users/deepak/Deepak/github/rta/docs/tech/dashboard-tech-spec.md): Pinned frontend dependencies, the `runQuery` protocol over `POST /api/v1/query` with Arrow IPC results, chart spec schema, and TypeScript interfaces.

---

## 4. Repository Layout

```text
.
├── AGENTS.md                  # This file
├── README.md                  # User-facing README and quickstart
├── devenv.nix                 # Root composed devenv environment (imports service modules)
├── devenv.yaml                # Devenv configuration
├── mkdocs.yml                 # Material for MkDocs documentation config
├── api/
│   ├── openapi.yaml           # Canonical OpenAPI 3.1 contract
│   └── oapi-codegen.yaml      # Code generator config
├── backend/
│   ├── devenv.nix             # Go toolchain, linter, test tasks
│   ├── Dockerfile             # Container definition for rta-backend
│   ├── go.mod                 # Backend Go module
│   ├── cmd/server/            # Thin entry point for rta-backend service (main.go)
│   ├── internal/
│   │   ├── api/               # Generated types and Chi router from openapi.yaml (canonical DTOs)
│   │   ├── app/               # Application lifecycle bootstrap & service wiring
│   │   ├── config/            # Server configuration
│   │   ├── db/                # Concrete storage implementations (sqlite, postgres, ducklake)
│   │   ├── handler/           # API and Ingestion route handlers
│   │   ├── parquet/           # Arrow schemas, atomic writer
│   │   ├── repository/        # Repository interfaces for DB tables (CatalogRepository, LakehouseRepository)
│   │   ├── router/            # Chi mux setup and middleware
│   │   ├── s3/                # AWS SDK v2 client wrapper
│   │   └── service/           # Domain services (CatalogService, IngestService, QueryService, HealthService)
│   └── test/
│       └── integration/       # End-to-end integration tests
├── cmd/
│   └── telemetrygen/          # Workload generator (OTLP HTTP Protobuf)
├── dashboard/                 # Web Dashboard (target: thin client + Observable Plot; Wasm client is legacy until Phase 6)
│   ├── devenv.nix             # Node.js 22, pnpm, dashboard dev & build tasks
│   ├── package.json           # Pinned dependencies (apache-arrow, @observablehq/plot)
│   ├── vite.config.ts         # Vite bundler and dev proxy to the backend
│   ├── tsconfig.json          # TypeScript strict configuration
│   ├── index.html             # SPA entry HTML
│   └── src/
│       ├── main.tsx           # Application bootstrap
│       ├── App.tsx            # Main dashboard shell & navigation
│       ├── config.ts          # Centralized frontend backend/bucket configuration
│       ├── components/        # UI views (traces, metrics, logs, services, sql)
│       ├── db/                # queryClient.ts (runQuery); legacy Wasm client and SQL builders until Phase 6
│       └── types/             # Telemetry & chart specification interfaces
├── docs/                      # Technical and design documentation
│   ├── devenv.nix             # Documentation dependencies (mkdocs-material) & tasks
│   ├── index.md               # Documentation entry point
│   ├── design/                # Architectural & subsystem designs
│   └── tech/                  # Binary formats, schemas, and configurations
```

---

## 5. Development Environment & Quick Commands

The project uses `devenv` (backed by Nix) to provide a completely hermetic toolchain and task runner via **[devenv tasks](https://devenv.sh/tasks/)**.

### 1. View All Available Tasks
```bash
devenv tasks list
```

### 2. Run Tests & Static Analysis
```bash
# Run unit tests with race detection
devenv tasks run test:unit

# Run linter
devenv tasks run code:lint

# Run both linter and tests (composite task)
devenv tasks run check:all
```

### 3. Build & Run Backend Service
```bash
# Compile backend service binary
devenv tasks run backend:build

# Run backend service binary
devenv tasks run backend:run
```

### 4. Generate Test Telemetry
```bash
# Generate traces, metrics, and logs (past 14 days)
devenv tasks run telemetry:generate
```

### 5. Validate Output with DuckDB
```bash
# Validate local traces output
devenv tasks run verify:traces

# Validate local metrics output
devenv tasks run verify:metrics

# Validate local logs output
devenv tasks run verify:logs

# Validate all output Parquet files locally
devenv tasks run verify:all

# Validate S3-stored traces directly in SeaweedFS with DuckDB (server-side credentials)
devenv tasks run verify:s3:traces

# Validate S3-stored metrics directly in SeaweedFS with DuckDB (server-side credentials)
devenv tasks run verify:s3:metrics

# Validate S3-stored logs directly in SeaweedFS with DuckDB (server-side credentials)
devenv tasks run verify:s3:logs
```

### 6. Documentation Server
```bash
# Build documentation in strict mode
devenv tasks run docs:build

# Run documentation server with live reloading
devenv tasks run docs:serve
```

---

## 6. Project Roadmap & Implementation Phases

| Phase | Description | Key Deliverables | Status |
| :---: | :--- | :--- | :---: |
| **0** | **Environment & Docs** | `devenv.nix`, `docs/design/*`, `docs/tech/*`, revised `AGENTS.md`, MkDocs. | **COMPLETED** |
| **1** | **Initial Pipeline Prototype** | Prototype Arrow conversion and initial Parquet staging pipeline. | **COMPLETED** |
| **2** | **Parquet Engine, Schemas & S3 Storage** | Arrow Go v18 integration for traces & metrics, atomic Parquet writer with fsync, S3 storage uploader (SeaweedFS/AWS S3), DuckDB S3 verification. | **COMPLETED** |
| **3** | **Web Dashboard** | Dashboard UI with DuckDB-Wasm in-browser query execution (superseded by Phase 6), traces waterfall and metric time-series visualizations. | **COMPLETED** |
| **4** | **Logs Signal & Storage** | OpenTelemetry logs signal (`plog.Logs`) Arrow normalization, logs Parquet table, S3 streaming, and DuckDB validation. | **COMPLETED** |
| **5** | **Go Backend & Storage Proxy** | Unified Go Chi service (`go-chi/chi/v5`), OpenAPI 3.1 contract (`api/openapi.yaml`), direct OTLP HTTP ingestion (`/v1/traces`, `/v1/metrics`, `/v1/logs`), authenticated streaming byte-range storage proxy with in-memory footer caching, and manifest API. Merged parquet exporter engine into backend and eliminated custom collector. | **COMPLETED** |
| **6** | **Server Query Service** | Server-only query execution: standard pre-baked signal endpoints (`/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`), custom SQL query endpoint (`POST /api/v1/query`), query plan endpoint (`POST /api/v1/query/plan`), Arrow IPC results with JSON fallback, bounded native DuckDB executor isolated from ingest, result cache, admission control, and thin-client dashboard. Removes DuckDB-Wasm and the storage proxy. See `docs/design/11-server-query-service.md`. | **COMPLETED** |
| **7** | **Durable Spool & WAL Protocol** | Append-only spool, fsync boundary, rotation worker, startup crash recovery and tail repair, plus decoupled batched DuckLake commits (register files, group commit per signal, idempotent registration, reconciliation, backpressure). | Pending |
| **8** | **End-to-End Benchmarks & Compaction** | Real-world benchmark harness (OTLP -> WAL -> Parquet -> S3 -> DuckDB), small-file compactor across traces, metrics, and logs. | Pending |
| **9** | **DuckLake Catalog & Partition Pruning** | In-process DuckLake lakehouse engine (`go-duckdb/v2`), metadata catalog (DuckDB/SQLite/PostgreSQL), ACID commit transactions, sub-10ms partition pruning, and Hive-partitioned S3 storage (`service_name=*`). | **COMPLETED** |
| **10** | **Enterprise Auth & Agent Federation** | Enterprise SSO / OAuth2 (OIDC) federation, and autonomous AI Agent API key access control. | Future |
| **11** | **Session Replay & Frontend Observability** | `rrweb` DOM mutation recording protocol, client PII masking, columnar Parquet session storage, bi-directional trace-to-replay correlation, and integrated multi-track player dashboard. | Future |

---

## 7. Reporting Requirements for Agents

After implementing changes for any phase or task, agents must report:

1. **Files Created or Modified**: Basenames with clickable links.
2. **Commands Executed**: Exact shell commands and exit codes.
3. **Automated Test Results**: Unit test status, race detector output, and crash recovery test passes.
4. **DuckDB Verification**: Direct SQL query results against generated Parquet files (when applicable).
5. **Identified Risks or Open Questions**: Any trade-offs or decisions requiring user input.
