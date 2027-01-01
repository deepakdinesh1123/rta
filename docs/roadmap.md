# Roadmap

Sutra is currently in **Early Alpha (`v0.0.1`)**. This page tracks what is implemented today versus what is designed and scheduled for upcoming phases.

---

## Implemented in `v0.0.1` Alpha

- **Direct OTLP/HTTP Ingestion**: `/v1/traces`, `/v1/metrics`, and `/v1/logs` accepting Protobuf and JSON with gzip decompression, payload size caps, and bounded concurrency backpressure (`429` / `503`).
- **Parquet & DuckLake Lakehouse**: Atomic local Parquet staging (`.tmp.parquet` → `fsync` → rename) committed synchronously to DuckLake over private S3-compatible object storage (SeaweedFS, MinIO, AWS S3) with SQLite or PostgreSQL metadata catalogs and `service_name` partitioning.
- **Server-Side Query Engine**: Pre-baked signal endpoints (`/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`) and sandboxed custom SQL (`POST /api/v1/query`) running on an isolated read-only DuckDB pool with AST validation, mandatory time-range scoping, scan admission control, LRU result caching, and Apache Arrow IPC streaming (with JSON fallback).
- **Two-Stage Metric Rollups**: Time → Space aggregation with reset-aware cumulative counters and server-driven unit scaling (`GET /api/v1/config`).
- **Web Dashboard**: Thin React + Observable Plot UI for Services, Traces & Waterfalls, Metrics, Logs, SQL Studio, and Chart Builder.
- **Hardened Containers**: Non-root backend with build-time pre-installed DuckDB extensions, unprivileged Nginx dashboard, and idempotent SeaweedFS bucket initialization.

---

## Planned / Upcoming

### Phase 7 — Durable Spool & WAL Protocol
*Status: Planned* · [Design Spec](design/03-durability-and-wal-protocol.md) · [Rotation & Memory Design](design/05-rotation-and-memory-management.md) · [WAL Binary Spec](tech/spool-wal-format-spec.md)

- Append-only local `.spool` write-ahead log (`fsync` before HTTP `200 OK` ack) to decouple OTLP ingestion latency from S3/DuckLake commits.
- Size/time/count segment rotation worker and startup crash recovery with CRC32 tail-corruption repair.
- Batched, idempotent DuckLake file registration and reconciliation.

*(Note: `SPOOL_DIRECTORY` is currently provisioned and checked by `/api/v1/ready`, while ingestion commits synchronously to DuckLake/S3 until Phase 7 lands.)*

### Phase 8 — Small-File Compaction & Benchmarks
*Status: Planned* · [Future Phases Design](design/06-future-phases.md)

- Restart-safe background Parquet compactor to merge small per-batch files into query-optimal ~64–128 MB files across traces, metrics, and logs.
- End-to-end throughput, latency, and crash-recovery benchmark harness.

### Query Plan API (`POST /api/v1/query/plan`)
*Status: Planned* · [Server Query Service Design](design/11-server-query-service.md)

- Dry-run endpoint returning the validated SQL plan and estimated scan bytes without executing the query.

### Phase 10 — Enterprise Auth & Agent Federation
*Status: Future* · [Future Phases Design](design/06-future-phases.md)

- OIDC / SSO authentication, multi-tenant isolation, and scoped API keys for CI/CD and AI agents.

### Phase 11 — Session Replay & Frontend Observability
*Status: Future* · [Future Phases Design](design/06-future-phases.md)

- `rrweb` DOM mutation recording with client-side PII masking, columnar Parquet storage, and bi-directional trace-to-replay correlation.
