# Future Phases Architecture & Roadmap

## Overview

Following the successful implementation of the MVP local pipeline and S3 storage engine, subsequent phases expand the platform towards interactive web analytics via DuckDB-Wasm, durable WAL spooling, automated background compaction, logs ingestion, and large-scale lakehouse metadata management via DuckLake.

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
| **Ecosystem Synergy** | Written in Go, aligning with our collector and exporter runtime and debugging tools. | Written in Rust; memory-safe with high concurrency. |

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

## Phase 3: File Manifest & DuckDB-Wasm Browser Queries (In Progress)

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

## Phase 4: Logs Signal & Parquet Storage

While traces and metrics were implemented in Phases 1 and 2, **Phase 4** extends the pipeline to ingest OpenTelemetry log telemetry (`plog.Logs`).

```mermaid
flowchart LR
    OTLPLogs["OTLP Logs\n(:4317/:4318)"] --> Receiver["Collector OTLP Receiver"]
    Receiver --> BatchProc["Batch Processor"]
    BatchProc --> LogExporter["Parquet Exporter\n(ConsumeLogs)"]
    LogExporter --> ArrowNorm["Arrow Normalization\n(16-column schema)"]
    ArrowNorm --> ParquetWrite["Atomic Parquet Writer\n(/output/logs/*.parquet)"]
    ParquetWrite --> S3Up["S3 Streaming Uploader\n(s3://.../logs/...)"]
```

### Key Capabilities:
1. **Columnar Normalization**: Maps structured log records into a versioned 16-column Arrow schema (`timestamp_unix_nano`, `observed_timestamp_unix_nano`, `severity_number`, `severity_text`, `body_string`, `body_json`, `trace_id`, `span_id`, `service_name`, attributes).
2. **Body Polymorphism**: OpenTelemetry log bodies can be simple strings or complex nested JSON maps/slices. Structured bodies are automatically serialized to canonical JSON strings, enabling fast DuckDB vectorized extraction (`body_json->>'error_code'`).
3. **Trace-to-Log Correlation**: Log records carry optional `trace_id` and `span_id` fields, enabling instantaneous zero-copy joins in DuckDB between trace waterfalls and corresponding application log lines.

---

## Phase 5: Durable Spool & WAL Protocol

Before data is written to Parquet, an exporter-owned append-only write-ahead log (WAL) provides crash-resilient durability.

```mermaid
flowchart TD
    Ingest["ConsumeTraces / Metrics / Logs"] --> WAL[".spool.tmp write"]
    WAL --> Sync["file.Sync() (fsync boundary)"]
    Sync --> Ack["Return nil (Ack upstream)"]
    Sync --> RotateCheck{"Rotation Trigger?\n(32MB / 15s / 50k items)"}
    RotateCheck -->|Yes| Rotate["Atomic Rename to .spool"]
    Rotate --> Worker["Background Rotation Worker"]
    Worker --> Parquet["Convert to Parquet & Upload S3"]
    Worker --> Cleanup["Retire Spool Segment"]
```

### Invariants:
1. Telemetry is acknowledged upstream *only* after `file.Sync()` on the spool segment.
2. Abrupt crashes (`kill -9`, power loss) trigger a startup reconciliation worker in `Start()` that scans for un-rotated or un-uploaded spool segments and converts them without telemetry loss.

---

## Phase 6: Restart-Safe Compaction & Benchmarks

Small, frequent flushes (e.g. 15-second intervals) generate small Parquet files that degrade analytical scan speeds over days or months. The compactor merges multiple small files into optimal analytical files (e.g. 128MB to 256MB) across traces, metrics, and logs.

```mermaid
flowchart TD
    Scan["Compactor Scanner\nFinds files < 32MB in partition"] --> Read["Read Source Parquet Files"]
    Read --> Merge["Merge Arrow RecordBatches (Sorted by start_time)"]
    Merge --> WriteNew["Write Merged .tmp.parquet"]
    WriteNew --> Sync["file.Sync() + Atomic Rename to merged_{id}.parquet"]
    Sync --> UpdateManifest["Update Manifest (Add new, Remove old)"]
    UpdateManifest --> RetireSource["Delete or Archive Source Files"]
```

### Compactor Invariants:
1. **Purely Out-of-Band**: Compaction runs asynchronously and does not block real-time trace ingestion.
2. **Safe Restartability**: If the compactor crashes midway, uncommitted merged temporary files are cleaned up, leaving source files completely unaffected.
3. **Atomic Manifest Swaps**: Downstream DuckDB-Wasm queries switch from individual small files to the compacted file in a single atomic manifest version update.

---

## Phase 7: DuckLake Catalog & Lakehouse Architecture

For large-scale, multi-tenant, or long-retention deployments (exceeding tens of thousands of Parquet files), querying raw S3 globs directly causes high S3 `ListObjectsV2` API latencies. **DuckLake** introduces a relational metadata catalog layer (backed by DuckDB, SQLite, or PostgreSQL) to manage Parquet files as a unified, ACID-compliant lakehouse.

```mermaid
flowchart TD
    Collector["RTA Exporter / Collector"] -->|1. Write Parquet| S3Storage["S3-Compatible Storage\n(Immutable .parquet files)"]
    Collector -->|2. Register File & Column Stats| DuckLakeCatalog["DuckLake SQL Catalog\n(PostgreSQL / DuckDB / SQLite)"]
    
    subgraph QueryExecution["Dual-Engine Query Execution"]
        ServerDuckDB["Server-Side DuckDB Service"] -->|Fast Metadata Scan (1ms)| DuckLakeCatalog
        ServerDuckDB -->|Pruned S3 Range Reads| S3Storage
        ServerDuckDB -->|Arrow IPC Stream| BrowserWasm["Browser DuckDB-Wasm\n(60 FPS UI Interactivity)"]
    end
```

### Core Architecture & Capabilities:
1. **Sub-10ms Partition Pruning**:
   - Instead of scanning S3 directory trees with `read_parquet('s3://**/*.parquet')`, the query engine checks the DuckLake catalog in 1 millisecond.
   - Column-level min/max statistics identify exact files covering the queried time window, bypassing S3 directory listing entirely.
2. **ACID Transactions for Background Compaction**:
   - Small files merged by Phase 5 compactor are swapped into the catalog via atomic `BEGIN / COMMIT` transactions.
   - Active dashboard queries never observe intermediate or duplicate state.
3. **Hybrid Query Routing (Server DuckDB + Browser DuckDB-Wasm)**:
   - Server-side DuckDB attaches the DuckLake catalog (`ATTACH 'ducklake:catalog'`) to execute heavy historical scans and cross-partition rollups near storage.
   - Server streams resulting Arrow batches to browser DuckDB-Wasm, which powers instant (sub-5ms) client-side filtering, sorting, and trace waterfall exploration with zero network lag.
4. **Time Travel & Auditing**:
   - Supports historical snapshot queries (`AT SNAPSHOT '...'`) for post-mortem investigations and reproducible telemetry audits.


