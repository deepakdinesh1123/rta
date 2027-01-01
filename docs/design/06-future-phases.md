# Future Phases Architecture & Roadmap

## Overview

Following the successful implementation of the MVP local pipeline and S3 storage engine, subsequent phases expand the platform towards a bounded server query service (`POST /api/v1/query`), durable WAL spooling, automated background compaction, logs ingestion, and large-scale lakehouse metadata management via DuckLake.

---

## Phase 2: Object Storage Adapter (S3-Compatible) — COMPLETED

The local filesystem storage engine is abstracted behind a clean storage interface to support AWS S3, SeaweedFS, MinIO, Cloudflare R2, and Google Cloud Storage.

```mermaid
flowchart LR
    LocalParquet["Final Local Parquet\n(/output/*.parquet)"] --> Uploader["Background S3 Uploader"]
    Uploader -->|1. PutObject Stream| S3Bucket["S3-Compatible Bucket\n(s3://telemetry/traces/...)"]
    S3Bucket -->|2. Verify ETag / Size| Uploader
    Uploader -->|3. Retain / Archive| LocalParquet
```

### Storage Interface

```go
type ObjectStorage interface {
    Put(ctx context.Context, key string, r io.Reader, size int64, metadata map[string]string) error
    Get(ctx context.Context, key string) (io.ReadCloser, error)
    Head(ctx context.Context, key string) (*ObjectMeta, error)
    Delete(ctx context.Context, key string) error
    List(ctx context.Context, prefix string) ([]*ObjectMeta, error)
}
```

### Local S3 Emulation: SeaweedFS vs. RustFS

For local testing and validation of the S3 adapter before deploying against cloud object stores (AWS S3, Cloudflare R2, GCS), we evaluated local S3-compatible engines. Both **SeaweedFS** and **RustFS** offer Apache-2.0 licensing, avoiding MinIO's copyleft AGPLv3 restrictions.

| Evaluation Dimension | SeaweedFS (Recommended) | RustFS |
| :--- | :--- | :--- |
| **Maturity & Track Record** | **High** (10+ years, 22k+ GitHub stars, widely deployed in production). | **Emerging** (modern Rust implementation, rapidly developing). |
| **Toolchain & Nix Integration** | **Native** in Nixpkgs (`pkgs.seaweedfs`), integrates directly into `devenv.nix`. | **Manual setup**; not in standard Nixpkgs channels. |
| **HTTP Range Requests** | **Rock-solid** support for byte-range queries (`Range: bytes=X-Y`), critical for Parquet footer and column chunk scans by DuckDB and DuckDB-Wasm. | Implements S3 REST API, but edge-case range requests and pre-signed URL behaviors are less tested with DuckDB-Wasm. |
| **Local Zero-Config Run** | Single binary command: `weed server -s3 -dir=/tmp/seaweedfs` spins up master, volume, filer, and S3 API gateway on `:8333`. | Lightweight single binary with low idle memory overhead. |
| **Ecosystem Synergy** | Written in Go, aligning with our Go backend runtime and debugging tools. | Written in Rust; memory-safe with high concurrency. |

#### Architectural Decision:
- **Default Local Engine**: Use **SeaweedFS** for local development, integration tests, and DuckDB-Wasm verification due to its hermetic availability in Nixpkgs, reliable HTTP range handling, and battle-tested CORS header support.
- **Interchangeability**: Because the exporter interacts solely via standard AWS SDK S3 protocols, developers may substitute **RustFS**, MinIO, or cloud S3 simply by configuring endpoint URLs, region, and credentials without code modifications.

### Deterministic Key Structure

Files are partitioned by signal, date, and hour:
```text
s3://<bucket>/traces/year=YYYY/month=MM/day=DD/hour=HH/{file_id}.parquet
s3://<bucket>/metrics/year=YYYY/month=MM/day=DD/hour=HH/{file_id}.parquet
```

---

## Phase 3: Web Dashboard & DuckDB-Wasm Browser Queries — COMPLETED

> [!NOTE]
> **Historical.** Browser-side query execution (DuckDB-Wasm) is superseded by Phase 6: all queries now run on the server and the dashboard receives Arrow result tables. The description below documents what was built. See [11. Server Query Service](11-server-query-service.md).

DuckDB-Wasm runs directly in the end-user's browser, executing high-speed vector queries against Parquet files hosted on object storage without requiring an intermediate database cluster.

```mermaid
sequenceDiagram
    participant Browser as Browser (DuckDB-Wasm)
    participant API as Manifest / Auth API
    participant S3 as S3 Object Storage

    Browser->>API: GET /api/v1/manifest?from=...&to=...&service=...
    API->>API: Verify User JWT & Tenant Auth
    API->>API: Generate Scoped Pre-Signed GET URLs
    API-->>Browser: Manifest (File URLs, Metadata, Min/Max Time)
    
    loop Dynamic Range Queries
        Browser->>S3: HTTP GET Range: bytes=X-Y (Parquet Footer & Column Chunks)
        S3-->>Browser: Column byte ranges
        Browser->>Browser: DuckDB-Wasm vector execution & aggregation
    end
    Browser->>Browser: Render Trace Waterfall / Metrics Tables
```

### Key Considerations:
1. **Pre-Signed URLs**: DuckDB-Wasm never receives raw AWS credentials. The backend issues time-limited pre-signed URLs.
2. **HTTP Range Reads**: Parquet stores metadata in the file footer. DuckDB-Wasm fetches the footer first, then fetches only the required column chunks (e.g. `trace_id`, `service_name`, `duration_nano`), minimizing data transfer.
3. **CORS & Headers**: S3 bucket must expose `Access-Control-Allow-Origin`, `Access-Control-Expose-Headers: Content-Range, Content-Length, ETag`, and support `Range` requests.
4. **Browser Memory Limits**: WebAssembly environments typically restrict memory to 2GB-4GB. The manifest API limits query scope (e.g., max 50 files or 500MB compressed per query).

---

## Phase 4: Logs Signal & Parquet Storage — COMPLETED

While traces and metrics were implemented in Phases 1 and 2, **Phase 4** extends the pipeline to ingest OpenTelemetry log telemetry (`plog.Logs`).

```mermaid
flowchart LR
    OTLPLogs["OTLP Logs\n(POST :8080/v1/logs)"] --> Ingestion["Backend Ingest Handler\n(IngestLogs)"]
    Ingestion --> ArrowNorm["Arrow Normalization\n(16-column schema)"]
    ArrowNorm --> ParquetWrite["Atomic Parquet Writer\n(/output/logs/*.parquet)"]
    ParquetWrite --> S3Up["S3 Streaming Uploader\n(s3://.../logs/...)"]
```

### Key Capabilities:
1. **Columnar Normalization**: Maps structured log records into a versioned 16-column Arrow schema (`timestamp_unix_nano`, `observed_timestamp_unix_nano`, `severity_number`, `severity_text`, `body_string`, `body_json`, `trace_id`, `span_id`, `service_name`, attributes).
2. **Body Polymorphism**: OpenTelemetry log bodies can be simple strings or complex nested JSON maps/slices. Structured bodies are automatically serialized to canonical JSON strings, enabling fast DuckDB vectorized extraction (`body_json->>'error_code'`).
3. **Trace-to-Log Correlation**: Log records carry optional `trace_id` and `span_id` fields, enabling instantaneous zero-copy joins in DuckDB between trace waterfalls and corresponding application log lines.

---

## Phase 5: Minimal Go Backend Service & Authenticated Storage Proxy

> [!NOTE]
> **Partly superseded by Phase 6.** The storage proxy and footer cache existed to serve browser DuckDB-Wasm. With server-only queries they are removed in Phase 6 step 6d. The ingestion engine, manifest provider and OpenAPI contract remain.

In enterprise cloud deployments, S3 buckets storing telemetry are strictly private. Direct public access and pre-signed URLs are **explicitly disallowed due to security risks** (query-string signature leakage in proxy/browser logs, lack of instant session revocation, and required public S3 CORS). **Phase 5** introduces an ultra-minimal Go backend built on `go-chi/chi/v5` that serves as:
1. **Authenticated Streaming Storage Proxy**: Directly proxies HTTP Range requests (`Range: bytes=X-Y`) from private S3 to browser DuckDB-Wasm, authenticating every chunk via standard Bearer tokens or `HttpOnly` session cookies.
2. **In-Memory Parquet Footer Cache**: Caches immutable file metadata in Go memory, eliminating S3 round trips and accelerating repeated user queries (< 0.5ms footer latency).
3. **Partition-Pruned Manifest Provider**: Resolves the exact subset of Parquet keys covering the queried time window and returns backend proxy endpoints (`/api/v1/storage/{path}`).
4. **OpenObserve-Style Direct OTLP Ingestion Engine**: Exposes standard `/v1/traces`, `/v1/metrics`, and `/v1/logs` HTTP ingestion receivers supporting both Protobuf and JSON payloads, committing directly to Parquet and S3 in-process.
5. **OpenAPI 3.1 Spec-First API**: Statically defined in `api/openapi.yaml`, enabling automated client SDK generation for the web dashboard.

See detailed architecture in [10. Backend Service & Authenticated Storage Proxy](10-backend-service-and-storage-proxy.md) and canonical contract in `api/openapi.yaml`.

---

## Phase 6: Server Query Service — PLANNED

All queries execute on the backend. A bounded native DuckDB executor reads DuckLake tables over private S3 and returns Apache Arrow result tables to a thin dashboard client. There is no browser-side execution, no browser/server routing, and no client-side access to Parquet or S3.

See [11. Server Query Service](11-server-query-service.md) for the full specification.

### Key Capabilities:
1. **Single query endpoint**: `POST /api/v1/query` takes a typed `kind` plus `params` (never SQL text) and returns an Arrow IPC stream. The backend owns all SQL templates.
2. **Bounded executor**: a separate read-only DuckDB instance (isolated from ingest commits), a fixed worker pool and queue (HTTP 429 when full), per-query timeout, memory limit, result-size cap and per-user fairness.
3. **Result cache**: keyed by `(kind, params, tenant, policy version, catalog snapshot)`, with singleflight de-duplication.
4. **Admission control**: catalog-derived scan estimates with per-class memory multipliers reject oversized queries (HTTP 413) instead of risking the node.
5. **Server-side enforcement**: tenancy, row and column policy, and exact audit logging apply where queries run (completed with Phase 10).
6. **Cleanup**: removes DuckDB-Wasm, the unused Mosaic packages, the storage proxy (`/api/v1/storage/*`) and the footer cache.

---

## Phase 7: Durable Spool, WAL Protocol & Batched DuckLake Commit

Before data is written to Parquet, an exporter-owned append-only write-ahead log (WAL) provides crash-resilient durability. The same phase **removes the inline, per-request DuckLake commit** that would otherwise cap ingest throughput: commits become a bounded, batched, per-signal background stage.

```mermaid
flowchart TD
    Ingest["OTLP request"] --> WAL[".spool.tmp write"]
    WAL --> Sync["file.Sync() (fsync boundary)"]
    Sync --> Ack["200 OK (ack upstream)"]
    Sync --> RotateCheck{"Rotation Trigger?\n(64MB / 30s / 50k items)"}
    RotateCheck -->|Yes| Rotate["Atomic Rename to .spool"]
    Rotate --> Builder["Parquet Builder\n(1 file per service)"]
    Builder --> Upload["Upload to S3\n(deterministic key)"]
    Upload --> Committer["Committer per signal\n(group commit, register files)"]
    Committer --> Cleanup["Retire Spool Segment"]
```

### Invariants:
1. Telemetry is acknowledged upstream *only* after `file.Sync()` on the spool segment.
2. Abrupt crashes (`kill -9`, power loss) trigger a startup reconciliation worker in `Start()` that scans for un-rotated, un-uploaded or unregistered spool segments and processes them without telemetry loss.
3. A spool segment is retired only after its files are registered in DuckLake. A failed commit is retried, never dropped.
4. Registration is idempotent (deterministic object keys, catalog check before register), and a reconciliation job closes orphaned-file gaps.
5. Ingestion returns 429/503 when pending spool bytes or commit lag exceed configured limits.

### Throughput Changes vs. Inline Commit:
- Commit rate becomes snapshot rate (one transaction per interval per signal), not request rate.
- Files are registered in DuckLake, not rewritten with `INSERT ... SELECT`, so each batch is written once and keeps its bloom filter and `body_tokens`.
- One committer per signal replaces the single global mutex.

See [03. Durability & WAL Protocol](03-durability-and-wal-protocol.md#design-change-phase-7-decoupled-batched-ducklake-commit-pipeline) for the full pipeline, failure modes and verification plan.

---

## Phase 8: Restart-Safe Compaction & Benchmarks

Small, frequent flushes (e.g. 15-second intervals) generate small Parquet files that degrade analytical scan speeds over days or months. The compactor merges multiple small files into optimal analytical files (e.g. 128MB to 256MB) across traces, metrics, and logs.

```mermaid
flowchart TD
    Scan["Compactor Scanner\nFinds files < 32MB in partition"] --> Read["Read Source Parquet Files"]
    Read --> Merge["Merge Arrow RecordBatches (Sorted by start_time)"]
    WriteNew["Write Merged .tmp.parquet"]
    WriteNew --> Sync["file.Sync() + Atomic Rename to merged_{id}.parquet"]
    Sync --> UpdateManifest["Update Manifest (Add new, Remove old)"]
    UpdateManifest --> RetireSource["Delete or Archive Source Files"]
```

### Compactor Invariants:
1. **Purely Out-of-Band**: Compaction runs asynchronously and does not block real-time trace ingestion.
2. **Safe Restartability**: If the compactor crashes midway, uncommitted merged temporary files are cleaned up, leaving source files completely unaffected.
3. **Atomic Manifest / Catalog Swaps**: Downstream queries switch from individual small files to the compacted file in a single atomic snapshot update.

---

## Phase 9: DuckLake Lakehouse Catalog & Partition Pruning — COMPLETED

RTA incorporates DuckDB's in-process lakehouse engine (**DuckLake**) with embedded Go bindings (`go-duckdb/v2`), providing ACID metadata catalog tracking, instant partition pruning, and Hive-partitioned S3 storage without external lakehouse overhead:

```mermaid
flowchart TD
    subgraph Ingestion ["Ingestion & Commit"]
        Batch["Staged Parquet Batch\n(/tmp/rta/output/...)"] --> DLCommit["DuckLake CommitParquet()\n(INSERT INTO rta_lake.<signal> SELECT * FROM read_parquet)"]
        DLCommit --> S3Lake["S3 Telemetry Bucket\n(s3://rta-telemetry/main/<signal>/service_name=.../*.parquet)"]
        DLCommit --> Metastore["Catalog Metastore\n(SQLite / PostgreSQL / DuckDB)"]
    end

    subgraph QueryManifest ["Manifest Resolution (<1ms)"]
        Req["POST /api/v1/query/manifest\n{signal: traces, services: [payment-gateway]}"] --> Prune["DuckLake PruneFiles()\n(SELECT path, size FROM __ducklake_metadata_rta_lake)"]
        Metastore --> Prune
        Prune --> ProxyURLs["Proxy URLs\n(/api/v1/storage/main/<signal>/...)"]
    end
```

### Core Architecture & Capabilities:
1. **In-Process CGO Lakehouse Driver**:
   - `github.com/marcboeker/go-duckdb/v2` embeds DuckDB directly into the RTA Go backend service.
   - Automatically loads `httpfs`, `ducklake`, and optionally `postgres` extensions at runtime.
2. **ACID Lakehouse Commits to S3**:
   - Staged Parquet files written by the atomic writer are inserted into the DuckLake table via:
     `INSERT INTO rta_lake.<signal> SELECT * FROM read_parquet('<path>');`
   - Parquet data files are automatically partitioned by `service_name` into clean Hive directories in S3:
     `main/<signal>/service_name=<service_name>/ducklake-<uuid>.parquet`
3. **Sub-10ms Partition Pruning**:
   - `PruneFiles()` queries DuckLake's metadata table (`__ducklake_metadata_<alias>.ducklake_data_file`) with partition filters directly.
   - S3 directory scanning and object listing are completely bypassed.
4. **Unified Server Query & Partition Pruning**:
   - Server queries (`POST /api/v1/query`) leverage the DuckLake catalog for zero-listing instant partition pruning, while operators run DuckDB CLI verification directly against S3 with server credentials.

---

## Phase 10: Enterprise Auth & Agent Federation

As organizations scale to hundreds of microservices and multi-tenant telemetry environments, managing access control and identity becomes critical. **Phase 10** introduces **Enterprise SSO (OIDC/SAML)** and first-class programmatic access for **Autonomous AI Agents**:

### Core Architecture & Capabilities:

1. **Enterprise Identity Federation (SSO & OAuth2 / OIDC)**:
   - Integrates with enterprise Identity Providers (Okta, Keycloak, Auth0, Google Workspace, Microsoft Entra ID).
   - Validates signed JWTs against public JWKS endpoints.
   - Maps enterprise user groups to RTA roles (`admin`, `operator`, `analyst`, `auditor`).

2. **First-Class Programmatic Access for Autonomous AI Agents**:
   - Automated AI agents (such as root-cause analysis assistants, performance analyzers, and incident auto-remediation bots) require reliable, secure programmatic data access without human interactive browser logins.
   - Issues scoped, revocable **Agent API Keys** (`X-API-Key: rta_agent_<hex>`).
   - Rate limiting, quota management, and tenant isolation strictly enforce boundaries across agent workloads.

---

## Phase 11: Session Replay & Frontend Observability

Beyond backend telemetry (traces, metrics, and server logs), modern digital experience monitoring requires capturing the user's actual client-side journey. **Phase 10** introduces **Session Replay & Frontend Observability**, enabling engineers to reproduce user-facing bugs, visual regressions, and frontend exceptions pixel-for-pixel:

```mermaid
flowchart TD
    subgraph Client["Browser Client App"]
        rrweb["rrweb Recorder\n(DOM Mutations, Clicks, Scrolls)"]
        WebTracer["OTel Web SDK\n(Client Traces & Fetch Ingress)"]
        rrweb -->|Chunk & Gzip| IngestPayload["Session Event Batches"]
        WebTracer -.->|Correlate trace_id| IngestPayload
    end

    subgraph Backend["RTA Unified Backend"]
        IngestAPI["POST /v1/sessions/events"]
        IngestAPI --> IngestPayload
        IngestPayload --> ArrowNorm["Arrow Normalization\n(sessions table)"]
        ArrowNorm --> WAL[".spool WAL"]
        WAL --> ParquetWriter["Atomic Parquet Writer\n(/output/sessions/*.parquet)"]
        ParquetWriter --> S3["Private S3 Storage\n(sessions/year=YYYY/.../*.parquet)"]
    end

    subgraph Query["RTA Dashboard UI"]
        StorageProxy["Storage Proxy\n(/api/v1/storage/sessions/...)"]
        S3 --> StorageProxy
        StorageProxy --> Player["rrweb-player Visualizer"]
        Player <-->|Synchronized Scrubbing| Waterfall["Distributed Trace Waterfall"]
    end
```

### Core Architecture & Capabilities:

1. **Lightweight Browser DOM Recording (`rrweb` Protocol)**:
   - Adopts the standard open-source `rrweb` specification to record DOM mutations, mouse trajectories, clicks, input events, scroll offsets, and viewport resizes.
   - **Client-Side Privacy & PII Masking**: Default automated redaction of sensitive input fields (passwords, emails, payment cards), support for `data-rr-mask` and `rr-block` DOM classes, and configurable sanitization regexes executed strictly on the client before transmission.
   - Compressed client-side (gzip/deflate) and streamed in periodic chunks (e.g., every 5 seconds or upon page navigation) to `POST /v1/sessions/events`.

2. **Columnar Parquet Storage for Session Recordings**:
   - Session events are normalized into Arrow `RecordBatch` instances and stored as immutable Parquet files partitioned by time: `sessions/year=YYYY/month=MM/day=DD/hour=HH/*.parquet`.
   - **Schema Definition**:
     - `session_id` (`string`, dictionary encoded)
     - `user_id` (`string`, optional identifier)
     - `timestamp_unix_nano` (`timestamp[ns]`)
     - `event_type` (`int8`: FullSnapshot, IncrementalSnapshot, Meta, MouseInteraction, Scroll, Resize, Custom)
     - `chunk_index` (`int32`)
     - `data_payload` (`binary`: compressed raw rrweb event payload)
     - `page_url` (`string`, dictionary encoded)
     - `viewport_width` (`int32`)
     - `viewport_height` (`int32`)
     - `trace_id` (`string`, correlation key linking to distributed traces)
     - `has_errors` (`boolean`)
     - `attributes_json` (`string`: browser, OS, device, geography, custom metadata)

3. **Bi-Directional Full-Stack Correlation**:
   - **Trace-to-Replay**: When inspecting an anomalous distributed trace (e.g. an HTTP 500 error or a 10s database stall), the RTA Trace Waterfall view displays a **"Watch Session Replay"** button that immediately loads the recording at the exact millisecond the request was initiated.
   - **Replay-to-Trace**: While watching a session recording, the player timeline overlays network events. Clicking any failed or slow API call directly opens the corresponding backend trace waterfall and correlated server logs.

4. **Integrated Dashboard Player with Multi-Track Timeline**:
   - Embedded `rrweb-player` inside the React dashboard with playback controls (play, pause, 1x/2x/4x/8x speed, skip inactivity toggle).
   - **Synchronized Multi-Track Timeline**:
     - *Track 1*: Interactive DOM Replay Canvas.
     - *Track 2*: Browser Console Logs (`console.error`, `console.warn`) and uncaught exceptions.
     - *Track 3*: Client Network Waterfall (XHR, Fetch requests with latency and status code badges).
     - *Track 4*: Correlated backend distributed trace spans.
   - Replay chunks and session metadata stream on-demand through server queries without client S3 exposure or unbounded browser RAM consumption.



