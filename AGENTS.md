# AGENTS.md — Agent Guidelines & Project Operating Manual

Welcome to **RTA** (Real-Time Analytics) — a high-performance, self-hostable observability data pipeline built as a custom **Go OpenTelemetry Collector exporter for traces and metrics**.

This document serves as the primary operational instruction manual for AI coding agents and human contributors working within this repository.

---

## 1. Mission & Architectural North Star

The project goal is to build an OpenTelemetry traces and metrics pipeline that:

1. Ingests standard OTLP traces (`ptrace.Traces`) and metrics (`pmetric.Metrics`) via the OpenTelemetry Collector. Logs are explicitly deferred to a future milestone.
2. Commits incoming batches to an exporter-owned append-only durable spool (WAL) before acknowledging receipt.
3. Asynchronously transforms durable segments into versioned, immutable Apache Parquet files partitioned into `/output/traces/*.parquet` and `/output/metrics/*.parquet`.
4. Allows immediate validation and analytical queries via DuckDB CLI (and downstream DuckDB-Wasm / S3).

OpenObserve's ingestion and storage lifecycle serves as our architectural reference (specifically its durable append-only ingestion and decoupled analytical Parquet generation).

### Reference Architecture

```text
Application / telemetrygen (Traces & Metrics)
          |
          | OTLP/gRPC or OTLP/HTTP (:4317 / :4318)
          v
OpenTelemetry Collector
  - standard OTLP receiver
  - standard batch processors (traces & metrics)
  - custom parquet exporter (parquetexporter)
          |
          v
Exporter-owned durable spool/WAL (/spool/*.spool.tmp -> fsync -> .spool)
          |
          v (asynchronous background rotation worker)
Temporary Parquet files (/output/.staging/*.tmp.parquet)
          |
          | close + flush + fsync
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

## 2. Invariants & Rules for Agents

Agents working in this codebase **MUST ALWAYS** uphold the following invariants:

1. **Explicit Durability Boundary**:
   - The exporter **MUST NOT** return success (`nil`) to `ConsumeTraces` or `ConsumeMetrics` for data that resides only in volatile memory.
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
   - When spool buffers or queues fill up, surface backpressure to the Collector so it returns retryable errors (429 / Unavailable) upstream.
6. **Go Idioms & Static Binaries**:
   - Build with `CGO_ENABLED=0`.
   - Run tests with `-race` detection.
   - Handle every error; never silently discard telemetry.
   - Preserve documentation integrity and comments.

---

## 3. Detailed Documentation Map

Deep design specifications and concrete technical definitions have been separated into modular documentation. **Agents should consult these documents before modifying related subsystems:**

### Design Specifications (`docs/design/`)
- [01. Architecture Overview](file:///Users/deepak/Deepak/github/rta/docs/design/01-architecture-overview.md): High-level system architecture, reference pipelines, and component responsibilities.
- [02. Collector Exporter Component Design](file:///Users/deepak/Deepak/github/rta/docs/design/02-collector-exporter-component.md): OpenTelemetry Collector factory, lifecycle (`Start`, `Shutdown`), and `exporterhelper` integration for traces and metrics.
- [03. Durability & WAL Protocol Specification](file:///Users/deepak/Deepak/github/rta/docs/design/03-durability-and-wal-protocol.md): Spool framing, fsync boundary, rotation worker, startup crash recovery, and reconciliation algorithm.
- [04. Trace Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/04-trace-schema-and-arrow-mapping.md): Normalization of `ptrace.Traces` to columnar Arrow/Parquet tables and JSON attribute serialization.
- [05. File Rotation & Memory Management Design](file:///Users/deepak/Deepak/github/rta/docs/design/05-rotation-and-memory-management.md): Rotation triggers (size, time, record count), bounded queues, and graceful shutdown sequence.
- [06. Future Phases Architecture](file:///Users/deepak/Deepak/github/rta/docs/design/06-future-phases.md): S3-compatible object storage adapter (SeaweedFS/RustFS/AWS S3), file manifest API, DuckDB-Wasm queries, and compaction.
- [07. Metrics Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/07-metrics-schema-and-arrow-mapping.md): Normalization of `pmetric.Metrics`, unified Arrow columnar table for Gauges, Sums, and Histograms, and time-series DuckDB rollups.
- [08. Web Dashboard Architecture](file:///Users/deepak/Deepak/github/rta/docs/design/08-web-dashboard-architecture.md): DuckDB-Wasm in-browser query engine, dual-charting strategy (uPlot + Apache ECharts), HTTP Range requests over S3, and interactive trace waterfall visualization.
- [09. Logs Schema & Arrow Mapping Design](file:///Users/deepak/Deepak/github/rta/docs/design/09-logs-schema-and-arrow-mapping.md): Normalization of `plog.Logs` to columnar Arrow/Parquet tables, 16-column schema, JSON polymorphic bodies, and trace-to-log correlation.
- [10. Backend Service & Authenticated Storage Proxy Design](file:///Users/deepak/Deepak/github/rta/docs/design/10-backend-service-and-storage-proxy.md): Private S3 security boundary, Chi router architecture, streaming byte-range storage proxy with in-memory footer caching, and OpenObserve-style direct OTLP ingestion.

### Technical Specifications (`docs/tech/`)
- [Tech Stack & Compatibility Matrix](file:///Users/deepak/Deepak/github/rta/docs/tech/tech-stack-and-compatibility.md): Pinned versions (Collector v0.119+, Arrow Go v18, Go 1.23+, devenv, SeaweedFS).
- [Spool / WAL Binary Format Specification](file:///Users/deepak/Deepak/github/rta/docs/tech/spool-wal-format-spec.md): Binary header, record framing (`0x01` Traces, `0x02` Metrics), length-prefixing, CRC32, and tail corruption repair.
- [Trace Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/parquet-schema-spec.md): Parquet schema for traces, Arrow datatypes, dictionary encodings, and DuckDB validation queries.
- [Metrics Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/metrics-parquet-schema-spec.md): Parquet schema for metrics, data points, histograms, and DuckDB time-series rollups.
- [Logs Parquet Schema & DuckDB Verification](file:///Users/deepak/Deepak/github/rta/docs/tech/logs-parquet-schema-spec.md): Parquet schema for logs, severity levels, polymorphic JSON bodies, and DuckDB verification.
- [OpenAPI Specification](file:///Users/deepak/Deepak/github/rta/api/openapi.yaml): Canonical OpenAPI 3.1 contract for backend manifest API, authenticated storage proxy endpoints, and OTLP ingestion proxy.
- [Configuration Specification](file:///Users/deepak/Deepak/github/rta/docs/tech/configuration-spec.md): Exporter `Config` struct, Collector `config.yaml`, and builder manifest (`builder-config.yaml`).
- [Testing & Benchmarking Guide](file:///Users/deepak/Deepak/github/rta/docs/tech/testing-and-benchmarking-guide.md): Unit/integration/crash recovery tests, `telemetrygen` instructions (traces, metrics, logs), and benchmark metrics.
- [Dashboard Technical Specification & Protocols](file:///Users/deepak/Deepak/github/rta/docs/tech/dashboard-tech-spec.md): Pinned frontend dependencies, Web Worker query protocols for DuckDB-Wasm, S3 HTTP Range headers, and TypeScript interfaces.

---

## 4. Repository Layout

```text
.
├── AGENTS.md                  # This file
├── README.md                  # User-facing README and quickstart
├── devenv.nix                 # Root composed devenv environment (imports service modules)
├── devenv.yaml                # Devenv configuration
├── mkdocs.yml                 # Material for MkDocs documentation config
├── docs/                      # Technical and design documentation
│   ├── devenv.nix             # Documentation dependencies (mkdocs-material) & tasks
│   ├── index.md               # Documentation entry point
│   ├── design/                # Architectural & subsystem designs
│   └── tech/                  # Binary formats, schemas, and configurations
├── go.mod                     # Root Go module
├── exporter/
│   ├── devenv.nix             # Go toolchain, linter, test tasks
│   └── parquetexporter/       # Custom OpenTelemetry traces & metrics exporter
│       ├── config.go          # Configuration struct & validation
│       ├── factory.go         # Collector component factory (Traces + Metrics)
│       ├── exporter.go        # Exporter lifecycle, ConsumeTraces & ConsumeMetrics
│       ├── traces.go          # OTel ptrace to Arrow record batch conversion
│       ├── traces_schema.go   # Arrow schema definition for traces
│       ├── metrics.go         # OTel pmetric to Arrow record batch conversion
│       ├── metrics_schema.go  # Arrow schema definition for metrics
│       ├── spool.go           # Append-only WAL writer & reader
│       ├── rotation.go        # File rotation policy & trigger logic
│       ├── parquet_writer.go  # Arrow to Parquet file writer
│       ├── recovery.go        # Startup reconciliation & tail repair
│       └── *_test.go          # Unit and crash recovery test suites
├── collector/
│   ├── devenv.nix             # Collector builder, SeaweedFS, DuckDB verification tasks
│   ├── builder-config.yaml    # OpenTelemetry Collector Builder (OCB) manifest
│   └── config.yaml            # Runnable Collector pipeline configuration (traces + metrics)
├── dashboard/                 # Web Dashboard (DuckDB-Wasm + Mosaic + Observable Plot)
│   ├── devenv.nix             # Node.js 22, pnpm, dashboard dev & build tasks
│   ├── package.json           # Pinned dependencies (@uwdata/vgplot, @duckdb/duckdb-wasm, etc.)
│   ├── vite.config.ts         # Vite bundler, worker format, cross-origin isolation
│   ├── tsconfig.json          # TypeScript strict configuration
│   ├── index.html             # SPA entry HTML
│   └── src/
│       ├── main.tsx           # Application bootstrap
│       ├── App.tsx            # Main dashboard shell & navigation
│       ├── components/        # UI views (traces, metrics, custom builder, sql)
│       ├── db/                # Mosaic Coordinator & DuckDB-Wasm Web Worker
│       └── types/             # Telemetry & chart specification interfaces
├── integration/               # End-to-end integration tests
└── scripts/                   # Development, benchmark, and validation scripts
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

### 3. Build & Run Custom Collector
```bash
# Compile custom distribution using OCB
devenv tasks run collector:build

# Run collector binary
./dist/rta-collector --config collector/config.yaml
```

### 4. Generate Test Telemetry
```bash
# Generate traces (10,000 spans)
devenv tasks run telemetry:traces

# Generate metrics (5,000 points)
devenv tasks run telemetry:metrics

# Generate both signals sequentially
devenv tasks run telemetry:all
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
# Or start in background via devenv processes:
devenv up
```

---

## 6. Project Roadmap & Implementation Phases

| Phase | Description | Key Deliverables | Status |
| :---: | :--- | :--- | :---: |
| **0** | **Environment & Docs** | `devenv.nix`, `docs/design/*`, `docs/tech/*`, revised `AGENTS.md`, MkDocs. | **COMPLETED** |
| **1** | **Minimal Exporter Skeleton** | Custom exporter skeleton for traces & metrics, Collector builder manifest, test sink. | **COMPLETED** |
| **2** | **Parquet Engine, Schemas & S3 Storage** | Arrow Go v18 integration for traces & metrics, atomic Parquet writer with fsync, S3 storage uploader (SeaweedFS/AWS S3), DuckDB S3 verification. | **COMPLETED** |
| **3** | **Web Dashboard** | DuckDB-Wasm in-browser query execution, S3 telemetry querying UI, traces waterfall and metric time-series visualizations. | **COMPLETED** |
| **4** | **Logs Signal & Storage** | OpenTelemetry logs signal (`plog.Logs`) Arrow normalization, logs Parquet table, S3 streaming, and DuckDB validation. | **COMPLETED** |
| **5** | **Minimal Go Backend & Storage Proxy** | Go Chi service (`go-chi/chi/v5`), OpenAPI 3.1 spec-first API (`api/openapi.yaml`), authenticated streaming byte-range storage proxy with in-memory footer caching (pre-signed URLs disallowed for security), OpenObserve-style direct OTLP HTTP ingestion (`/v1/traces`, `/v1/metrics`, `/v1/logs`). | **DOCUMENTED** |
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
