# Server Query Service (Phase 6)

> [!NOTE]
> This phase replaces the earlier "query routing" design. **All queries execute on the backend.** There is no browser-side query execution (no DuckDB-Wasm), no browser/server routing, and no client-side access to Parquet or S3. The dashboard is a thin client that receives result tables.

## 1. Goal & API Architecture

Serve every dashboard, API, alert and report query from a **bounded native DuckDB executor** inside `rta-backend`, reading DuckLake tables over private S3.

The query API follows a decoupled, three-tier architecture:

1. **Standard & Pre-Baked Signal Endpoints (`/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`)**:
   - High-performance, parameterized endpoints tailored for core UI views (trace list, waterfall reconstruction by `trace_id`, time-series rollups, log search, and tailing).
   - SQL templates are maintained and bound on the server; clients pass typed parameters.
2. **Custom SQL Query Endpoint (`POST /api/v1/query`)**:
   - Universal analytical query endpoint powering custom user dashboards, ad-hoc exploratory analytics, and alert evaluations.
   - Accepts analytical SQL statements executed against DuckLake tables (`rta_lake.traces`, `rta_lake.metrics`, `rta_lake.logs`).
   - Bounded by native DuckDB execution memory limits, tenant isolation, and catalog partition pruning.
3. **Query Planning Endpoint (`POST /api/v1/query/plan`)**:
   - Endpoint reserved for query optimization and planning, returning the validated, partition-pruned SQL execution plan.
   - *Note: Query planning implementation is deferred; exact format and schema will be defined prior to execution.*

### Core Goals:
1. **Server-side enforcement.** Tenancy, row filters, column redaction, audit and quotas are applied where the query runs, so raw Parquet never reaches an endpoint.
2. **Bounded resources.** A fixed worker pool, queue, cache, timeout and memory limit. Overload returns HTTP 429/503.
3. **No impact on ingestion.** Queries never share a lock or connection with the commit path.
4. **Binary & JSON Content Negotiation.** Default `Accept: application/vnd.apache.arrow.stream` delivers zero-copy Arrow IPC streams to Observable Plot, while `Accept: application/json` provides human-readable responses for CLI and debugging tools.

Non-goals: a distributed query cluster (single node first), and client-side execution.

---

## 2. Design Principles

1. **Pre-baked endpoints for fixed views, SQL for custom dashboards.** Standard signal views use dedicated routes (`/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`) for predictable latency. Custom dashboards and flexible widgets execute via `POST /api/v1/query`.
2. **Estimate from catalog statistics only.** DuckLake already holds file counts and sizes. The estimate comes from the same catalog query that prunes files, so it adds no extra I/O. It is used for **admission control** (§6).
3. **Cache what repeats.** Many viewers open the same dashboard. A result cache keyed by catalog snapshot turns those into cheap hits.
4. **Isolate from ingest.** A separate read-only DuckDB instance serves queries (§5.1).
5. **Everything is bounded.** No unbounded goroutines, channels or queues (invariant 5 in `AGENTS.md`).

---

## 3. Request Flow

```mermaid
sequenceDiagram
    participant UI as Dashboard Panel
    participant C as queryClient.ts
    participant Q as POST /api/v1/query
    participant K as Result Cache
    participant X as Query Executor (native DuckDB)
    participant S as Private S3

    UI->>C: runQuery(kind, params)
    C->>Q: spec
    Q->>Q: authenticate, authorize, apply tenant and policy
    Q->>Q: prune files via catalog, estimate scan bytes, admission check
    Q->>K: lookup (kind, params, tenant, snapshot)
    alt cache hit
        K-->>Q: Arrow IPC bytes
    else miss
        Q->>X: acquire worker slot (bounded, 429 if full)
        X->>S: read pruned Parquet
        X-->>Q: result rows
        Q->>K: store
    end
    Q-->>C: 200 Arrow IPC stream
    C-->>UI: Arrow Table
```

---

## 4. Endpoints & Wire Format

### 4.1 Standard Signal Endpoints (`/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`)

Dedicated endpoints for fixed UI tabs with pre-baked, parameterized query templates:

```http
POST /api/v1/logs
Content-Type: application/json
Accept: application/vnd.apache.arrow.stream
```
```json
{
  "service": "auth-service",
  "search": "connection timeout",
  "search_mode": "word",
  "limit": 250,
  "start_time": 1731100000000000000,
  "end_time": 1731103600000000000
}
```

Similar parameterized contracts serve `POST /api/v1/traces` (e.g. `{"trace_id": "..."}`) and `POST /api/v1/metrics` (e.g. `{"metric_name": "http.requests.total", "step_seconds": 60}`).

### 4.2 Custom Analytical Query Endpoint (`POST /api/v1/query`)

Custom dashboard panels, ad-hoc queries, and exploratory visualizations send analytical SQL directly:

```http
POST /api/v1/query
Content-Type: application/json
Accept: application/vnd.apache.arrow.stream
```
```json
{
  "query": "SELECT histogram(start_time_unix_nano, 60000000000) AS time_bucket, service_name, count(*) AS count FROM rta_lake.traces GROUP BY time_bucket, service_name ORDER BY time_bucket ASC",
  "time_range": {
    "start_time_unix_nano": 1731100000000000000,
    "end_time_unix_nano": 1731103600000000000
  }
}
```

| Field | Meaning |
| :--- | :--- |
| `query` | Analytical DuckDB SQL query executed against `rta_lake` tables. |
| `time_range` | Required query boundary for instant catalog partition pruning. |

### 4.3 Query Planning Endpoint (`POST /api/v1/query/plan`)

*Reserved for future design.* Will accept a query payload and return the planned SQL and partition pruning execution metadata without running the full query.

### 4.4 Response Wire Format

`200`, `Content-Type: application/vnd.apache.arrow.stream`. The body is a complete Arrow IPC *stream* (schema message, record batches, end-of-stream marker).

| Header | Values | Purpose |
| :--- | :--- | :--- |
| `X-RTA-Snapshot` | catalog snapshot id | Result consistency, cache key |
| `X-RTA-Query-Id` | opaque id | Audit and calibration correlation |
| `X-RTA-Cache` | `hit` \| `miss` | Observability |
| `X-RTA-Scanned-Bytes` | integer | Actual bytes scanned (from DuckDB profiling) |

**Errors:** `application/problem+json` (RFC 9457) with `type`, `title`, `status`, `detail`.

| Status | Meaning |
| :--- | :--- |
| `400` | Unknown `kind` or invalid `params` |
| `401` / `403` | Not authenticated / not authorized (Phase 10) |
| `413` | Result exceeds `QUERY_MAX_RESULT_BYTES`, or estimated scan exceeds `QUERY_MAX_SCAN_BYTES` (narrow the time range) |
| `429` / `503` | Worker pool or queue full, with `Retry-After` |
| `504` | Query exceeded `QUERY_TIMEOUT` |

### 4.3 Why Arrow IPC (and not JSON)

| Concern | JSON | Arrow IPC |
| :--- | :--- | :--- |
| `BIGINT` (for example `timestamp_unix_nano`) | Exceeds `Number.MAX_SAFE_INTEGER`; needs string encoding | Native `Int64`, decoded as `bigint` |
| Parse cost | Full text parse | Near zero-copy into Observable Plot |
| Size | Verbose | Columnar and compact |
| Nulls, nested types | Ambiguous | Exact |

The Arrow *stream* format is used because the whole response is produced and bounded. No random access is needed.

### 4.4 Compression

- **Do not use Arrow IPC body compression.** `apache-arrow` for JS cannot decode compressed IPC buffers.
- Use HTTP `Content-Encoding` (`zstd` or `gzip`, negotiated through `Accept-Encoding`) in Chi middleware. Browsers decode this natively.

### 4.5 Result size and failure mode

The executor materializes the result in memory, capped at `QUERY_MAX_RESULT_BYTES` (default 16 MiB), **before** sending any bytes. The client therefore gets either a complete Arrow stream or a clean error status, never a partial body.

To keep charts under the cap, query kinds for charts return **pre-aggregated, bucketed series** (for example a few hundred points), not raw rows.

### 4.6 Type contract

Result columns use only `Int32`, `Int64`, `Float64`, `Utf8`, `Boolean`, `Timestamp` and `List<Utf8>`. Templates cast anything else (`HUGEINT`, `DECIMAL`, `INTERVAL`, `MAP`) explicitly in SQL. Times are `Int64` unix nanoseconds, as stored. The result schema per `kind` is declared in `api/openapi.yaml` and generated into `backend/internal/api/` (invariant 9). No ad-hoc structs.

---

## 5. Query Executor (Embedded DuckDB 2.0)

### 5.1 Embedded DuckDB 2.0 via CGO
The server embeds DuckDB directly into the Go process using the official DuckDB driver [`github.com/duckdb/duckdb-go/v2`](https://github.com/duckdb/duckdb-go) built with `CGO_ENABLED=1`.
- **In-Process Engine**: Zero network hops, shared memory architecture, with C API v2 support.
- **S3 & Lakehouse Integration**: Loads `httpfs` (with async I/O) and `ducklake` extensions to query Parquet files directly from S3.

### 5.2 Isolation from the ingest path

`ducklakeRepository` serializes commit transactions behind one mutex-guarded connection (`c.mu`). Query execution **must not use it**, or a slow query would block ingestion commits.

- Open a **separate read-only DuckDB instance** for queries, attached to the same DuckLake catalog and S3 data path, with its own connections and S3 secret.
- A new `QueryExecutorRepository` interface in `backend/internal/repository/` hides it (invariant 9). `QueryService` depends only on that interface.
- Use a read-only catalog attach where the catalog backend supports it.

### 5.3 Bounded concurrency & resource limits

| Control | Default | Purpose |
| :--- | :--- | :--- |
| `QUERY_WORKERS` | `max(1, NumCPU/2)` | DuckDB connection pool cap (`SetMaxOpenConns`); leaves CPU for ingestion |
| `QUERY_QUEUE_CAPACITY` | `2 * workers` | Admission queue depth; requests beyond this return HTTP 429 with `Retry-After` |
| `QUERY_TIMEOUT` | 30 s | Context deadline cancellation on the DuckDB connection |
| DuckDB `threads` per query | 2 | Intra-query parallelism limit; stops one query from saturating all cores |
| DuckDB `max_memory` per instance | 25% of RAM (1 GB default) | Engine-level limit; stops a runaway query from crashing the process |
| `QUERY_MAX_RESULT_BYTES` | 50 MiB | Output stream memory limit |
| `QUERY_MAX_SCAN_BYTES` | 2 GiB | Catalog-based partition scan admission guard (§6) |
| Per-user concurrency | 2 | One user cannot occupy the entire worker pool |

### 5.4 Result cache

- **Key:** `hash(endpoint, params/sql, tenant, policy version) + catalogSnapshotId`. A new commit changes the snapshot id and invalidates entries with no extra logic. Including tenant and policy version prevents one tenant from reading another's cached result.
- **Stored value:** serialized Arrow IPC bytes, so a hit is a byte copy.
- **Bounded LRU** by total bytes (default 64 MiB) with a TTL (default 15 s).
- **Singleflight:** concurrent identical requests share one execution.
- Hits take no worker slot.

---

## 6. Partition Scoping & Admission Control (No Unbounded Scans)

Observability telemetry grows indefinitely. Without strict boundaries, unconstrained queries (e.g. `SELECT count(*) FROM rta_lake.logs`) would attempt to scan all historical Parquet partitions, exhausting memory and network.

RTA enforces **Partition Scoping (No Unbounded Scans)** across three defense layers:

```
[Layer 1: API Contract]      ──► Enforces mandatory time_range & max time window (<= 14 days)
           │
[Layer 2: DuckLake Catalog]  ──► Prunes files via catalog metadata (< 1ms); rejects if scan > 2 GB
           │
[Layer 3: DuckDB Engine]     ──► Applies memory cap (SET max_memory = '1GB') & execution timeout
```

### 6.1 Layer 1: Mandatory Time Boundaries
- Every query endpoint (`/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`, and `POST /api/v1/query`) requires a valid `time_range: { start_time_unix_nano, end_time_unix_nano }`.
- If the time range is missing, inverted, or spans more than `MAX_QUERY_WINDOW` (default: 14 days), the server immediately rejects the request with `HTTP 400 Bad Request` before touching DuckDB.

### 6.2 Layer 2: Metadata Catalog Scan Estimation
Before DuckDB reads S3:
1. The planner queries DuckLake's metadata table (`__ducklake_metadata_rta_lake.ducklake_data_file`) in `< 1ms` using partition keys (`service_name`, timestamp intervals).
2. Calculates `estimatedScanBytes = sum(file_size_bytes)`.
3. Evaluates admission limits:
   ```text
   if estimatedScanBytes > QUERY_MAX_SCAN_BYTES (default: 2 GB):
       reject with HTTP 413 Payload Too Large
       detail: "Query estimated to scan X GB, exceeding the 2.0 GB limit. Narrow your time window or filter by service."
   ```

### 6.3 Layer 3: DuckDB Execution Sandboxing
- Queries run on connections configured with `SET max_memory = '1GB';`.
- Enforces `context.WithTimeout(ctx, cfg.QueryTimeout)` to terminate runaway joins or slow S3 reads cleanly.

---

## 7. Calibration & Observability

- Record per query: `kind`, class, `estimatedScanBytes`, actual `scannedBytes`, latency, cache hit/miss, queue wait and rejection reason, as backend metrics.
- Tune multipliers and limits from the `actual / estimated` ratio.
- Log `X-RTA-Query-Id` with user and tenant (Phase 10) for audit. The server knows the actual `kind` and `params`, so auditing is exact, not approximate.

---

## 8. Frontend Contract

```ts
// dashboard/src/db/queryClient.ts
runQuery(kind: QueryKind, params: QueryParams): Promise<arrow.Table>
```

The client POSTs the spec, decodes the Arrow stream, and throws a typed error for problem responses (surfacing `Retry-After`). UI components call `runQuery` and nothing else. They contain no SQL, no DuckDB-Wasm, and no executor logic. Charts take the Arrow table directly (Observable Plot reads Arrow column vectors).

Interactivity such as brushing a time range changes `params.timeRange` and triggers a new `runQuery`. Debounce changes (about 250 ms). The result cache absorbs repeated ranges.

---

## 9. API Additions (OpenAPI)

| Endpoint | Change |
| :--- | :--- |
| `POST /api/v1/traces` | Standard trace search, root spans, and waterfall tree queries |
| `POST /api/v1/metrics` | Standard metric series, rollups, and time-window aggregations |
| `POST /api/v1/logs` | Standard log search, token matching, and log tailing |
| `POST /api/v1/query` | Custom analytical SQL queries for custom dashboards & alerts |
| `POST /api/v1/query/plan` | *Deferred.* Query planning returning planned SQL & partition metadata |
| `POST /api/v1/query/manifest` | **Removed.** Superseded by server-side DuckLake admission/pruning |
| `GET /api/v1/storage/*` | **Removed.** No client reads Parquet. S3 stays strictly private |
| `GET /api/v1/config` | Exposes non-sensitive UI settings only. Limits stay server-side |

All request, response and problem DTOs are defined in `api/openapi.yaml` and generated into `backend/internal/api/` (invariant 9).

---

## 10. Implementation Plan

| Step | Scope | Deliverables | Risk |
| :---: | :--- | :--- | :--- |
| **6a** | **DuckDB 2.0 Driver Upgrade** | Migrate from archived `github.com/marcboeker/go-duckdb/v2` to official `github.com/duckdb/duckdb-go/v2`, verify compilation and existing DuckLake tests | Low |
| **6b** | **OpenAPI Contract & DTOs** | Add `/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`, and `POST /api/v1/query` with mandatory time boundaries; run `oapi-codegen` | Low |
| **6c** | **Query Engine & Partition Scoping** | Implement `internal/query/` with DuckLake scan estimation (reject > 2GB), bounded pool (`QUERY_WORKERS`), and Arrow IPC streaming | Medium |
| **6d** | **Signal Handlers & App Wiring** | Wire pre-baked signal templates and custom SQL handler into `internal/app/app.go` | Low |
| **6e** | **Integration Verification** | Test all 4 endpoints over real HTTP via `pipeline_test.go` and `verify:all` | Low |
| **6f** | **Frontend Thin-Client Migration** | `queryClient.ts`; migrate panels to `runTraces`/`runMetrics`/`runLogs`/`runCustomQuery`; drop `@duckdb/duckdb-wasm` and `@uwdata/*` | Medium |
| **6g** | **Legacy Cleanup** | Remove `/api/v1/storage/*`, the footer cache, and legacy proxy service | Low |

Each step ships independently. Until 6d, the old proxy can remain for the dashboard being migrated.

---

## 11. Verification (per `AGENTS.md`)

Integration tests are preferred over unit tests:

1. **End-to-end:** ingest via OTLP, query each `kind`, and assert the Arrow schema and rows.
2. **DuckDB verification:** compare results against the DuckDB CLI reading the generated Parquet files directly (`devenv tasks run verify:all`), asserting row counts, aggregates and column attributes.
3. **Isolation:** run slow queries during ingestion and assert ingest latency and commit success stay within bounds.
4. **Backpressure:** exceed worker and queue limits and assert HTTP 429 with `Retry-After`, with no goroutine growth.
5. **Admission:** a query over `QUERY_MAX_SCAN_BYTES` returns 413 and does not take a worker.
6. **Cache:** a new commit changes the snapshot id and misses the cache. Identical concurrent requests execute once. Different tenants never share an entry.
7. **Result cap:** an oversized result returns 413 with no partial body.
8. **Frontend:** a check that UI code imports only `runQuery` and has no DuckDB-Wasm dependency.
9. Run with `CGO_ENABLED=1` and `-race`.

---

## 12. Risks & Open Questions

- **Server CPU scales with concurrent viewers.** The result cache and worker cap are the main controls. If one node is not enough, the executor needs its own process or horizontal scaling (stateless executors over shared S3 and catalog).
- **Contention with ingestion on one node.** The worker cap and read-only isolation help. Watch ingest latency under query load.
- **Multiplier accuracy** is guesswork until calibration data exists. Start conservative.
- **Read-only DuckLake attach:** confirm per catalog backend (SQLite, PostgreSQL) that it works and sees new snapshots promptly.
- **Arrow in Go:** confirm the `go-duckdb` Arrow interface and `arrow-go` IPC writer produce streams `apache-arrow` JS reads without conversion.
- **Migration size:** step 6c rewrites every panel's data access. Migrate one panel at a time.
- **Auth dependency:** per-tenant cache keys, row and column policy, and audit depend on Phase 10. Until then the service is single-tenant and unauthenticated, and must not be exposed publicly.
- **Operator access to raw files:** with the proxy removed, the DuckDB CLI verification tasks must read S3 directly with server-side credentials, not through the proxy.

---

## 13. Future Optimization: Native Arrow IPC via `duckdb-nanoarrow`

Currently, `query.Serializer.RowsToArrowIPC` scans `*sql.Rows` into `arrow-go/v18` builders and encodes an Arrow IPC stream. Because dashboard endpoints return bounded result sets (`100–5,000` rows), Go serialization takes ~1.5 ms and repeated dashboard loads hit `ResultCache` with zero allocations.

If RTA later introduces **large unaggregated exports (50k+ rows per request)** and profiling shows Go heap/GC pressure in `RowsToArrowIPC`, DuckDB's [`duckdb-nanoarrow`](https://github.com/duckdb/duckdb-nanoarrow) extension (`SELECT ipc FROM to_arrow_ipc((<query>))`) is a candidate drop-in optimization behind `QueryExecutorRepository`:

| Result Rows | `RowsToArrowIPC` (Go) | `nanoarrow` (`to_arrow_ipc`) | Latency Ratio | Go Heap Allocs |
| ---: | ---: | ---: | :---: | :---: |
| 1,000 | 1.52 ms | 1.88 ms | 0.8× | 585 KB vs 243 KB |
| 10,000 | 5.36 ms | 1.88 ms | 2.9× faster | 5.8 MB vs 2.3 MB |
| 50,000 | 23.36 ms | 7.47 ms | 3.1× faster | 28.3 MB vs 11.4 MB |

**Prerequisites before adopting:**
1. **Extension distribution**: On DuckDB v2.0.0, `nanoarrow` still installs via `INSTALL nanoarrow FROM community` (core returns 404); pre-bake it into the Docker image or wait until it is served from the core repository.
2. **Frontend type normalization**: `apache-arrow@18.1.0` decodes native Arrow `Decimal128` as `DecimalBigNum` (`Uint32Array`) instead of a JS `number`, and `List<Utf8>` (`body_tokens`) as an Arrow `Vector`; normalize these in `dashboard/src/db/queryClient.ts` (`tableToObjects`) before switching.
3. **`X-RTA-Row-Count` header**: `to_arrow_ipc` yields raw IPC `BLOB` chunks without row counts; either omit the header for Arrow streams or inspect IPC batch headers.
