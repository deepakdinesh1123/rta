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
5. Serves an authenticated, streaming byte-range storage proxy (`/api/v1/storage/*`) with an in-memory Parquet footer LRU cache for high-efficiency DuckDB-Wasm and DuckDB CLI queries without exposing S3 or issuing pre-signed URLs.
6. Provides a partition-pruning query manifest API (`POST /api/v1/query/manifest`) for targeted file retrieval based on time ranges and service filters.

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
6. **Go Idioms & Static Binaries**:
   - Build with `CGO_ENABLED=0`.
   - Run tests with `-race` detection.
   - Handle every error; never silently discard telemetry.
   - Preserve documentation integrity and comments.
7. **Zero Pre-Signed Direct S3 URLs**:
   - S3 storage remains strictly private. All client queries (DuckDB-Wasm, DuckDB CLI) must route through the streaming byte-range storage proxy with in-memory footer caching.
8. **Testing Strategy (Integration Over Unit Tests)**:
   - **Integration tests are preferred over unit tests.**
   - Write unit tests **only when it is absolutely required** (e.g. complex, isolated algorithmic logic or binary parsing).
   - End-to-end integration workflows (OTLP ingestion -> Spool -> Parquet -> Storage -> DuckDB verification) provide the primary validation of correctness.

---

## 3. Detailed Documentation Map

Deep design specifications and concrete technical definitions have been separated into modular documentation. **Agents should consult these documents before modifying related subsystems:**

### Design Specifications (`docs/design/`)
- [01. Architecture Overview](file:///Users/deepak/Deepak/github/rta/docs/design/01-architecture-overview.md): High-level system architecture, reference pipelines, and component responsibilities.
- [02. OTLP Ingestion & Storage Engine](file:///Users/deepak/Deepak/github/rta/docs/design/02-otlp-ingestion-and-storage-engine.md): Unified backend ingestion architecture, direct OTLP HTTP handlers, and Arrow/Parquet engine.
- [03. Durability & WAL Protocol Specification](file:///Users/deepak/Deepak/github/rta/docs/design/03-durability-and-wal-protocol.md): Spool framing, fsync boundary, rotation worker, startup crash recovery, and reconciliation algorithm.
- [04. Trace Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/04-trace-schema-and-arrow-mapping.md): Normalization of `ptrace.Traces` to columnar Arrow/Parquet tables and JSON attribute serialization.
- [05. File Rotation & Memory Management Design](file:///Users/deepak/Deepak/github/rta/docs/design/05-rotation-and-memory-management.md): Rotation triggers (size, time, record count), bounded queues, and graceful shutdown sequence.
- [06. Future Phases Architecture](file:///Users/deepak/Deepak/github/rta/docs/design/06-future-phases.md): DuckLake metadata catalog, file manifest API, DuckDB-Wasm queries, and compaction.
- [07. Metrics Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/07-metrics-schema-and-arrow-mapping.md): Normalization of `pmetric.Metrics`, unified Arrow columnar table for Gauges, Sums, and Histograms, and time-series DuckDB rollups.
- [08. Web Dashboard Architecture](file:///Users/deepak/Deepak/github/rta/docs/design/08-web-dashboard-architecture.md): DuckDB-Wasm in-browser query engine, dual-charting strategy (uPlot + Apache ECharts), HTTP Range requests over storage proxy, and interactive trace waterfall visualization.
- [09. Logs Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/09-logs-schema-and-arrow-mapping.md): Normalization of `plog.Logs` to columnar Arrow/Parquet tables, 16-column schema, JSON polymorphic bodies, and trace-to-log correlation.
- [10. Backend Service & Authenticated Storage Proxy Design](file:///Users/deepak/Deepak/github/rta/docs/design/10-backend-service-and-storage-proxy.md): Private S3 security boundary, Chi router architecture, streaming byte-range storage proxy with in-memory footer caching, and OpenObserve-style direct OTLP ingestion.

### Technical Specifications (`docs/tech/`)
- [Tech Stack & Compatibility Matrix](file:///Users/deepak/Deepak/github/rta/docs/tech/tech-stack-and-compatibility.md): Pinned versions (Arrow Go v18, Go 1.26+, devenv, SeaweedFS, DuckDB).
- [Spool / WAL Binary Format Specification](file:///Users/deepak/Deepak/github/rta/docs/tech/spool-wal-format-spec.md): Binary header, record framing (`0x01` Traces, `0x02` Metrics, `0x03` Logs), length-prefixing, CRC32, and tail corruption repair.
- [Trace Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/parquet-schema-spec.md): Parquet schema for traces, Arrow datatypes, dictionary encodings, and DuckDB validation queries.
- [Metrics Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/metrics-parquet-schema-spec.md): Parquet schema for metrics, data points, histograms, and DuckDB time-series rollups.
- [Logs Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/logs-parquet-schema-spec.md): Parquet schema for logs, severity levels, polymorphic JSON bodies, and DuckDB verification.
- [OpenAPI Specification](file:///Users/deepak/Deepak/github/rta/api/openapi.yaml): Canonical OpenAPI 3.1 contract for backend manifest API, authenticated storage proxy endpoints, and OTLP ingestion proxy.
- [Configuration Specification](file:///Users/deepak/Deepak/github/rta/docs/tech/configuration-spec.md): Backend configuration options and environment variables.
- [Testing & Benchmarking Guide](file:///Users/deepak/Deepak/github/rta/docs/tech/testing-and-benchmarking-guide.md): Unit/integration/crash recovery tests, `telemetrygen` instructions (traces, metrics, logs), and benchmark metrics.
- [Dashboard Technical Specification & Protocols](file:///Users/deepak/Deepak/github/rta/docs/tech/dashboard-tech-spec.md): Pinned frontend dependencies, Web Worker query protocols for DuckDB-Wasm, S3/Proxy HTTP Range headers, and TypeScript interfaces.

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
│   ├── cmd/server/            # Entry point for rta-backend service
│   ├── internal/
│   │   ├── api/               # Generated types and Chi router from openapi.yaml
│   │   ├── config/            # Server configuration
│   │   ├── db/                # Raw SQL SQLite/PostgreSQL storage & migrations
│   │   ├── handler/           # API and Ingestion route handlers
│   │   ├── parquet/           # Arrow schemas, atomic writer, S3 uploader
│   │   ├── router/            # Chi mux setup and middleware
│   │   ├── s3/                # AWS SDK v2 client wrapper
│   │   └── service/           # Footer LRU cache, storage proxy, manifest provider
│   └── test/
│       └── integration/       # End-to-end integration tests
├── cmd/
│   └── telemetrygen/          # Workload generator (OTLP HTTP Protobuf)
├── dashboard/                 # Web Dashboard (DuckDB-Wasm + Mosaic + Observable Plot)
│   ├── devenv.nix             # Node.js 22, pnpm, dashboard dev & build tasks
│   ├── package.json           # Pinned dependencies (@duckdb/duckdb-wasm, uplot, echarts)
│   ├── vite.config.ts         # Vite bundler, worker format, cross-origin isolation
│   ├── tsconfig.json          # TypeScript strict configuration
│   ├── index.html             # SPA entry HTML
│   └── src/
│       ├── main.tsx           # Application bootstrap
│       ├── App.tsx            # Main dashboard shell & navigation
│       ├── config.ts          # Centralized frontend backend/bucket configuration
│       ├── components/        # UI views (traces, metrics, logs, services, sql)
│       ├── db/                # DuckDB-Wasm client, proxy sources, queries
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

# Validate S3-stored traces via SeaweedFS over HTTP Range Requests
devenv tasks run verify:s3:traces

# Validate S3-stored metrics via SeaweedFS over HTTP Range Requests
devenv tasks run verify:s3:metrics

# Validate S3-stored logs via SeaweedFS over HTTP Range Requests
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
| **3** | **Web Dashboard** | DuckDB-Wasm in-browser query execution, S3 telemetry querying UI, traces waterfall and metric time-series visualizations. | **COMPLETED** |
| **4** | **Logs Signal & Storage** | OpenTelemetry logs signal (`plog.Logs`) Arrow normalization, logs Parquet table, S3 streaming, and DuckDB validation. | **COMPLETED** |
| **5** | **Go Backend & Storage Proxy** | Unified Go Chi service (`go-chi/chi/v5`), OpenAPI 3.1 contract (`api/openapi.yaml`), direct OTLP HTTP ingestion (`/v1/traces`, `/v1/metrics`, `/v1/logs`), authenticated streaming byte-range storage proxy with in-memory footer caching, and manifest API. Merged parquet exporter engine into backend and eliminated custom collector. | **COMPLETED** |
| **6** | **Durable Spool & WAL Protocol** | Append-only spool, fsync boundary, rotation worker, startup crash recovery and tail repair. | Pending |
| **7** | **End-to-End Benchmarks & Compaction** | Real-world benchmark harness (OTLP -> WAL -> Parquet -> S3 -> DuckDB), small-file compactor across traces, metrics, and logs. | Pending |
| **8** | **DuckLake Catalog & Enterprise Auth** | DuckLake metadata catalog (DuckDB/PostgreSQL), ACID commit transactions, sub-10ms partition pruning, Enterprise SSO / OAuth2 (OIDC) federation, and autonomous AI Agent API key access control. | Future |
| **9** | **Session Replay & Frontend Observability** | `rrweb` DOM mutation recording protocol, client PII masking, columnar Parquet session storage, bi-directional trace-to-replay correlation, and integrated multi-track player dashboard. | Future |

---

## 7. Reporting Requirements for Agents

After implementing changes for any phase or task, agents must report:

1. **Files Created or Modified**: Basenames with clickable links.
2. **Commands Executed**: Exact shell commands and exit codes.
3. **Automated Test Results**: Unit test status, race detector output, and crash recovery test passes.
4. **DuckDB Verification**: Direct SQL query results against generated Parquet files (when applicable).
5. **Identified Risks or Open Questions**: Any trade-offs or decisions requiring user input.
