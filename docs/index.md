# RTA Documentation Index

Welcome to the **RTA (Real-Time Analytics)** observability backend technical documentation.

---

## Design Specifications

Detailed architectural concepts, component boundaries, state machines, and lifecycle diagrams:

1. [01. Architecture Overview](design/01-architecture-overview.md)
   - Mission, MVP reference architecture, core components, and non-goals.
2. [02. OTLP Ingestion & Storage Engine Design](design/02-otlp-ingestion-and-storage-engine.md)
   - Direct OTLP HTTP handlers (`/v1/*`), `pdata` Protobuf/JSON deserialization, Arrow/Parquet engine, and S3 uploader.
3. [03. Durability & WAL Protocol Specification](design/03-durability-and-wal-protocol.md)
   - The explicit fsync durability boundary, file lifecycle states, write path, worker conversion path, and startup crash recovery / reconciliation.
4. [04. Trace Schema & Arrow Mapping Design](design/04-trace-schema-and-arrow-mapping.md)
   - Normalization of `ptrace.Traces` to Apache Arrow RecordBatches, versioned schema, and JSON attribute serialization.
5. [05. File Rotation & Memory Management Design](design/05-rotation-and-memory-management.md)
   - Segment rotation triggers (size, time, span count), bounded queues, upstream backpressure cascade, and graceful shutdown.
6. [06. Future Phases Architecture](design/06-future-phases.md)
   - S3-compatible object storage adapter, SeaweedFS evaluation, file manifest API, server query service, restart-safe compaction, DuckLake lakehouse catalog, and session replay frontend observability.
7. [07. Metrics Schema & Arrow Mapping Design](design/07-metrics-schema-and-arrow-mapping.md)
   - Ingestion and normalization of `pmetric.Metrics`, unified Arrow columnar table for Gauges, Sums, and Histograms, and time-series DuckDB rollups.
8. [08. Web Dashboard Architecture](design/08-web-dashboard-architecture.md)
   - Thin-client dashboard rendering Apache Arrow IPC results from the server query API, Observable Plot charting, and interaction patterns.
9. [09. Logs Schema & Arrow Mapping Design](design/09-logs-schema-and-arrow-mapping.md)
   - Ingestion and normalization of `plog.Logs`, 17-column Arrow schema (including `body_tokens`), polymorphic JSON bodies, and trace-to-log correlation.
10. [10. Backend Service & Query API Design](design/10-backend-service-and-storage-proxy.md)
   - Private S3 security model, Chi router architecture, OpenObserve-style direct OTLP ingestion, and query API surface (legacy storage proxy superseded).
11. [11. Server Query Service](design/11-server-query-service.md)
   - Server-only query execution over `POST /api/v1/query` with typed query kinds, bounded native DuckDB executor, Arrow IPC results, admission control, and thin-client dashboard.

---

## Technical Specifications

Concrete engineering parameters, binary protocols, configuration structures, and testing recipes:

1. [Tech Stack & Compatibility Matrix](tech/tech-stack-and-compatibility.md)
   - Pinned dependency versions for Go 1.26+, Apache Arrow Go v18, pdata v1.26, and `devenv`.
2. [Spool / WAL Binary Format Specification](tech/spool-wal-format-spec.md)
   - Binary header structure, record framing (`0x01` Traces, `0x02` Metrics, `0x03` Logs), CRC32 verification, and tail corruption truncation.
3. [Trace Parquet Schema & DuckDB Verification](tech/parquet-schema-spec.md)
   - Column types, nullability, compression codecs (Snappy/ZSTD), and trace validation queries.
4. [Metrics Parquet Schema & DuckDB Verification](tech/metrics-parquet-schema-spec.md)
   - Column types for Gauges, Sums, and Histograms, file metadata, and metrics analytical queries.
5. [Logs Parquet Schema & DuckDB Verification](tech/logs-parquet-schema-spec.md)
   - Column types for structured logs, severity numbers, polymorphic bodies, and DuckDB verification.
6. [Configuration Specification](tech/configuration-spec.md)
   - Backend `Config` struct, environment variables reference, and Docker Compose configuration.
7. [Testing & Benchmarking Guide](tech/testing-and-benchmarking-guide.md)
   - Automated unit, integration, and crash recovery test suites, `telemetrygen` instructions (traces, metrics, logs), and benchmark reporting standards.
8. [Dashboard Technical Specification & Protocols](tech/dashboard-tech-spec.md)
   - Pinned dependencies, the `runQuery` protocol over `POST /api/v1/query` with Arrow IPC results, chart spec schema, and TypeScript interfaces.

