# 10. Backend Service & Query API Architecture

> [!NOTE]
> **Superseded in part by Phase 6.** Phase 5 shipped an authenticated byte-range storage proxy (`/api/v1/storage/*`) with a Parquet footer cache so the dashboard could query Parquet through DuckDB-Wasm. RTA now executes **all queries on the server** (see [11. Server Query Service](11-server-query-service.md)), so the storage proxy, footer cache and pre-signed-URL discussion are removed from the target architecture. The proxy code remains in the repository until Phase 6 step 6d removes it. The filename is kept so existing links keep working.

## 1. Executive Summary & Design Mission

In enterprise deployments (AWS S3, Cloudflare R2, Google Cloud Storage, private SeaweedFS):

1. **Telemetry S3 buckets stay strictly private.** Buckets holding traces, metrics, logs and business attributes never have public ingress, public CORS policies or pre-signed URLs. **No client, including the browser, ever reads S3 or Parquet directly.**
2. **Clients receive results, not files.** Queries run on the backend (native DuckDB over DuckLake) and return Apache Arrow result tables. This keeps raw data off endpoints and lets the server enforce tenancy, row filters, column redaction and audit.
3. **Unified ingestion (OpenObserve model).** Applications, SDKs and sidecars send standard OTLP over HTTP directly to the backend. It parses batches in-process into Arrow tables, writes to a durable local spool, and streams Parquet to S3.

The **RTA Backend Service** is a lightweight Go service built on [`go-chi/chi`](https://github.com/go-chi/chi). It provides:

- An **in-process direct OTLP ingestion receiver** (`/v1/traces`, `/v1/metrics`, `/v1/logs`) accepting Protobuf and JSON.
- A **server query service** (`POST /api/v1/query`) returning Arrow IPC results (Phase 6).
- A **service catalog** (`GET /api/v1/services`) and **health** endpoints.
- An **OpenAPI 3.1 contract-first API** ([`api/openapi.yaml`](file:///Users/deepak/Deepak/github/rta/api/openapi.yaml)) from which TypeScript types are generated.

---

## 2. Architecture

```text
+-----------------------------------------------------------------------------------------+
|                                    PRIVATE CLOUD VPC                                    |
|   +---------------------------------------------------------------------------------+   |
|   |                          RTA UNIFIED SERVICE (Go / Chi)                         |   |
|   |                                                                                 |   |
|   |   +----------------------------------+   +----------------------------------+   |   |
|   |   |      INGESTION ENGINE            |   |        QUERY SERVICE             |   |   |
|   |   |      (Direct In-Process)         |   |    (Bounded Native DuckDB)       |   |   |
|   |   |                                  |   |                                  |   |   |
|   |   | • POST /v1/traces                |   | • POST /api/v1/query             |   |   |
|   |   | • POST /v1/metrics               |   | • Result cache (per snapshot)    |   |   |
|   |   | • POST /v1/logs                  |   | • Admission control & quotas     |   |   |
|   |   | • OTel-to-Arrow normalizers      |   | • Row/column policy (Phase 10)   |   |   |
|   |   | • Spool/WAL, Parquet writer,     |   | • Read-only DuckDB instance      |   |   |
|   |   |   batched DuckLake commit        |   |                                  |   |   |
|   |   +----------------┬-----------------+   +----------------▲-----------------+   |   |
|   +--------------------│--------------------------------------│---------------------+   |
|                        │ Parquet upload                       │ Internal S3 reads       |
|                        ▼                                      │                         |
|                 +---------------------------------------------┴----------+              |
|                 |        Private S3 Storage (AWS S3 / SeaweedFS)         |              |
|                 |   ACL: private (ZERO public ingress, ZERO public CORS) |              |
|                 +--------------------------------------------------------+              |
+--------------------------------------------▲--------------------------------------------+
                                             │ HTTPS / Port 8080
              ┌──────────────────────────────┴────────────────────────────────┐
      OTLP Telemetry (:8080/v1/*)                               Web UI (:8080/api/*)
   Applications & OTel Agents                           React dashboard (Arrow results only)
```

### Sequence Workflow

```mermaid
sequenceDiagram
    autonumber
    participant App as Applications / Agents
    participant RTA as RTA Unified Service
    participant S3 as Private S3 Storage
    participant UI as Dashboard

    Note over App,RTA: 1. Direct OTLP ingestion
    App->>RTA: POST /v1/traces (OTLP Protobuf or JSON)
    RTA->>RTA: Parse OTLP, append to spool, fsync
    RTA-->>App: 200 OK
    RTA->>S3: Background: build Parquet, upload, register in DuckLake

    Note over UI,RTA: 2. Server-side query
    UI->>RTA: POST /api/v1/query { kind, params }
    RTA->>RTA: Authorize, prune files via catalog, admission check, cache lookup
    RTA->>S3: Native DuckDB reads pruned Parquet (cache miss only)
    RTA-->>UI: 200 Arrow IPC stream (result rows only)
```

---

## 3. Why No Client-Side Storage Access

| Concern | Client reads Parquet (proxy or pre-signed URLs) | Server executes queries |
| :--- | :---: | :---: |
| **Raw data on endpoints** | Yes (browser memory, HTTP cache) | **No, only result rows** |
| **Row and column redaction** | File-granular only | **Per query, server-side** |
| **Audit** | Files and byte ranges only | **Exact `kind` and `params` per user** |
| **S3 public exposure and CORS** | Required for pre-signed URLs | **None** |
| **Browser memory ceiling** | Query can crash the tab | **No tab involved** |
| **WASM vs native version skew** | Two engines | **One engine** |
| **Credential in query string** | Pre-signed URLs leak signatures | **Standard Authorization header** |

---

## 4. Go Backend Architecture & Chi Router Design

### Why `go-chi/chi`?

1. **100% standard `net/http`.** Standard handler signatures.
2. **Zero-allocation radix router.**
3. **Sub-router composability.** Clean separation between public ingestion endpoints (`/v1/*`) and the authenticated API (`/api/v1/*`).

### Repository Directory Structure (target)

```text
cmd/server/main.go
  │
  ├── internal/
  │    ├── config/          # Environment variables & YAML config
  │    ├── router/          # Chi router setup & middleware assembly
  │    │     └── middleware/ # Auth (Phase 10), CORS, RequestID, Zap Logger, Recoverer
  │    ├── handler/         # HTTP handlers
  │    │     ├── health.go    # /api/v1/health & /api/v1/ready
  │    │     ├── query.go     # POST /api/v1/query (Phase 6)
  │    │     ├── services.go  # /api/v1/services discovery
  │    │     └── otlp.go      # /v1/traces, /v1/metrics, /v1/logs
  │    ├── service/         # Business logic
  │    │     ├── query.go     # Query registry, admission, cache
  │    │     ├── manifest.go  # Partition pruning & file resolution
  │    │     └── ingest.go    # Direct in-process OTLP ingestion
  │    ├── repository/      # Repository interfaces & DuckLake/SQL implementations
  │    └── s3/              # AWS SDK v2 S3 client wrapper
  │
  └── api/
       └── openapi.yaml     # Canonical OpenAPI 3.1 contract
```

`handler/storage.go`, `service/proxy.go` and `service/cache.go` (storage proxy and footer cache) are removed in Phase 6 step 6d.

---

## 5. Authentication Architecture & Deferred Scope (Phase 10)

Phase 5 operates **unauthenticated** to let the pipeline be verified end to end:
- All endpoints (`/api/v1/*` and `/v1/*`) require no credentials in development, testing and staging.
- **Enterprise authentication (Phase 10):** Enterprise SSO / OAuth2 (OIDC) for engineers and scoped API keys (`X-API-Key`) for autonomous agents, plus tenant isolation, row and column policy, and audit logging.
- **Do not expose the service publicly before Phase 10.** The query API will serve raw telemetry content. CORS is currently permissive (`*`) for development and must be restricted to the dashboard origin before any real deployment.

---

## 6. OpenObserve-Style Direct OTLP Ingestion Engine

The backend exposes standard OTLP/HTTP endpoints to accept telemetry directly from OpenTelemetry applications, agents and SDKs without an external proxy:
- `POST /v1/traces`
- `POST /v1/metrics`
- `POST /v1/logs`

### Dual Content-Type Protocol Handling
- `application/x-protobuf`: binary OTLP, uncompressed or gzip-compressed.
- `application/json`: JSON-serialized OTLP.

### Ingestion Path Execution
1. Payloads are deserialized into OpenTelemetry memory models (`ptrace.Traces`, `pmetric.Metrics`, `plog.Logs`).
2. Records are converted into columnar Arrow `RecordBatch` instances.
3. Batches are appended to the durable local spool (WAL) and fsynced, then acknowledged.
4. Background workers build immutable Parquet files, upload them to private S3, and register them in DuckLake in batches. See [03. Durability & WAL Protocol](03-durability-and-wal-protocol.md) for the Phase 7 pipeline.

---

## 7. Contract-First API Workflow (OpenAPI 3.1)

All endpoints, parameters, request schemas and error structures are specified in [`api/openapi.yaml`](file:///Users/deepak/Deepak/github/rta/api/openapi.yaml).

### Frontend Integration

```typescript
import { runQuery } from './db/queryClient';

// One call, one result type. No SQL, no DuckDB-Wasm, no routing.
const table = await runQuery('logs.search', {
  service: selectedService,
  search: 'timeout',
  searchMode: 'word',
  timeRange: { fromUnixNano, toUnixNano },
  limit: 250,
});
// `table` is an Apache Arrow Table; pass columns straight to Observable Plot.
```

Under the hood, `runQuery` POSTs to `/api/v1/query` and decodes the Arrow IPC response. In Phase 10 it also sends `Authorization: Bearer ${token}`.
