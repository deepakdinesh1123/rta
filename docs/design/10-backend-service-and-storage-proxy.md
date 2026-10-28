# 10. Minimal Go Backend Service & Authenticated Storage Proxy Architecture

## 1. Executive Summary & Design Mission

In local development (Phases 2–4), the web dashboard queried an unauthenticated local SeaweedFS S3 endpoint directly via DuckDB-Wasm over HTTP range requests.

In enterprise cloud deployments (AWS S3, Cloudflare R2, Google Cloud Storage, private SeaweedFS):
1. **Telemetry S3 Buckets Must Remain Strictly Private**: S3 buckets containing sensitive traces, metrics, logs, and business attributes **must never have public internet ingress or public CORS policies**.
2. **Pre-Signed URLs Are Rejected Due to Security Risks**: While common for public asset downloads, pre-signed URLs introduce critical security vulnerabilities for sensitive telemetry:
   - **Query-String Secret Leakage**: The AWS SigV4 signature is embedded in URL query parameters (`?X-Amz-Signature=...`), which leak into browser history, corporate proxy access logs, CDN cache keys, and `Referer` headers.
   - **Irrevocable Until TTL Expiration**: A pre-signed URL is a bearer token that remains valid until expiration (typically 15–60 minutes) even if a user is revoked, logs out, or their session is compromised.
   - **Required Public S3 Exposure**: S3 buckets must be exposed to the public internet with permissive CORS headers (`AllowedOrigins: *` or dashboard domain).
3. **Clients Must Prune Partitions Before Fetching**: Running unconstrained `read_parquet('s3://bucket/**/*.parquet')` from thousands of browser clients would trigger massive S3 `ListObjectsV2` costs and exhaust browser WebAssembly memory limits (typically 2GB–4GB).
4. **Unified Ingestion Architecture (OpenObserve Model)**: Modern observability systems require a direct HTTP ingress that accepts standard OTLP telemetry from applications, SDKs, and sidecars, parses batches directly in-process into columnar Arrow tables, writes to durable local spooling, and streams Parquet directly to S3.

**Phase 5 introduces the RTA Backend Service**: an ultra-lightweight, high-throughput Go service built on the minimal [`go-chi/chi`](https://github.com/go-chi/chi) router. It serves as:
- An **authenticated streaming storage proxy** (`GET /api/v1/storage/{path}`) that proxies HTTP Range requests (`Range: bytes=X-Y`) directly from private S3 to DuckDB-Wasm in the browser, authenticating every chunk via standard Bearer tokens or `HttpOnly` cookies.
- An **in-memory Parquet footer cache** that caches immutable file metadata in Go RAM, eliminating redundant S3 round trips and accelerating repeated queries.
- A **secure manifest provider** (`POST /api/v1/query/manifest`) that prunes partition keys and returns internal backend proxy URLs.
- An **in-process direct OTLP ingestion receiver** (`/v1/traces`, `/v1/metrics`, `/v1/logs`) following the **OpenObserve unified model**, accepting standard Protobuf and JSON payloads and converting them directly to Parquet and S3 without external proxy hops.
- An **OpenAPI 3.1 contract-first API** ([`api/openapi.yaml`](file:///Users/deepak/Deepak/github/rta/api/openapi.yaml)) from which TypeScript client SDKs are statically generated.

---

## 2. Production Architecture: OpenObserve Unified Engine

### Architecture Overview (OpenObserve Unified Model)

```text
+-----------------------------------------------------------------------------------------+
|                                    PRIVATE CLOUD VPC                                    |
|                                                                                         |
|   +---------------------------------------------------------------------------------+   |
|   |                          RTA UNIFIED SERVICE (Go / Chi)                         |   |
|   |                                                                                 |   |
|   |   +----------------------------------+   +----------------------------------+   |   |
|   |   |      INGESTION ENGINE            |   |       QUERY & STORAGE PROXY      |   |   |
|   |   |      (Direct In-Process)         |   |       (Streaming Range Engine)   |   |   |
|   |   |                                  |   |                                  |   |   |
|   |   | • POST /v1/traces                |   | • POST /api/v1/query/manifest    |   |   |
|   |   | • POST /v1/metrics               |   | • GET  /api/v1/storage/{path}    |   |   |
|   |   | • POST /v1/logs                  |   | • In-Memory Footer LRU Cache     |   |   |
|   |   | • Direct OTel-to-Arrow Parser    |   | • Byte-Range S3 Passthrough      |   |   |
|   |   | • Atomic Parquet Writer & WAL    |   | • Zero Public S3 Exposure        |   |   |
|   |   +----------------┬-----------------+   +----------------▲-----------------+   |   |
|   +--------------------│--------------------------------------│---------------------+   |
|                        │ Streaming Arrow/Parquet Upload       │ Internal S3 Range Read  |
|                        │ (Direct In-Process)                  │ (< 1ms LAN / VPC Hop)   |
|                        ▼                                      │                         |
|                 +---------------------------------------------┴----------+              |
|                 |        Private S3 Storage (AWS S3 / SeaweedFS)         |              |
|                 |   ACL: private (ZERO Public Ingress, ZERO Public CORS) |              |
|                 +--------------------------------------------------------+              |
+--------------------------------------------▲--------------------------------------------+
                                             │
                       HTTPS / Port 8080     │
             ┌───────────────────────────────┴───────────────────────────────┐
             │                                                               │
     OTLP Telemetry (:8080/v1/*)                             Web UI & Range Reads (:8080/api/*)
             │                                                               │
+------------┴--------------------+                     +--------------------┴------------+
|   Applications & OTel Agents    |                     |       Client Web Browser        |
|  (telemetrygen, microservices)  |                     |  (React Dashboard + DuckDB-Wasm)|
+---------------------------------+                     +---------------------------------+
```

### Sequence Workflow

```mermaid
sequenceDiagram
    autonumber
    participant App as Applications / Agents
    participant RTA as RTA Unified Service (In-Process)
    participant S3 as Private S3 Storage (VPC Only)
    participant Browser as Browser UI / DuckDB-Wasm

    Note over App,RTA: 1. Direct OTLP Ingestion (OpenObserve Model - Zero Proxy Hops!)
    App->>RTA: POST /v1/traces (OTLP Protobuf or JSON)
    RTA->>RTA: In-Process: Parse OTLP -> Arrow RecordBatch -> Parquet
    RTA->>S3: Stream Parquet file to s3://rta-telemetry/traces/...
    RTA-->>App: 200 OK {}

    Note over Browser,RTA: 2. Manifest Resolution
    Browser->>RTA: POST /api/v1/query/manifest { signals: ["traces"], timeRange: { from, to }, service: "order-processor" }
    RTA->>RTA: Prune hourly partition keys (traces/year=YYYY/month=MM/day=DD/hour=HH/*.parquet)
    RTA->>S3: ListObjectsV2 (Targeted hourly prefixes inside VPC)
    S3-->>RTA: Matched object keys & metadata
    RTA-->>Browser: 200 OK { files: [{ key, proxy_url: "/api/v1/storage/traces/...", size_bytes }] }

    Note over Browser,S3: 3. Authenticated Range Proxy Streaming
    Browser->>RTA: GET /api/v1/storage/traces/...parquet (Range: bytes=last 4096)
    alt Footer in In-Memory Cache
        RTA-->>Browser: 206 Partial Content (Served from Go RAM in < 0.5ms!)
    else Footer Cache Miss
        RTA->>S3: GetObject (Range: bytes=last 4096)
        S3-->>RTA: 206 Partial Content
        RTA->>RTA: Populate In-Memory Footer Cache
        RTA-->>Browser: 206 Partial Content (Forwarded directly)
    end

    Browser->>Browser: DuckDB-Wasm parses metadata & determines required column byte offsets
    Browser->>RTA: GET /api/v1/storage/traces/...parquet (Range: bytes=offset-length)
    RTA->>S3: GetObject (Range: bytes=offset-length)
    S3-->>RTA: 206 Partial Content (Column chunks)
    RTA-->>Browser: 206 Partial Content (Streamed via io.Copy)
    Browser->>Browser: Execute client-side vector SQL & render chart
```

---

## 3. Why the Authenticated Storage Proxy is Superior to Pre-Signed URLs

| Security & Performance Vector | Pre-Signed S3 URLs | Authenticated Backend Range Proxy |
| :--- | :---: | :---: |
| **S3 Public Network Ingress** | Required (Public bucket endpoint) | **Zero (Private VPC / Gateway endpoint only)** |
| **S3 CORS Exposure** | Required (`AllowedOrigins: *` or app domain) | **Zero (S3 has NO public CORS configuration)** |
| **Credential in Query String** | Yes (`?X-Amz-Signature=...` leaked in logs) | **Zero (Standard Authorization Header / Cookie)** |
| **Session Revocation** | Impossible until TTL expires (15–60 min) | **Instantaneous on every chunk request** |
| **Audit Logging & DLP** | S3 bucket logs only (lacks application user context) | **Exact user ID, tenant ID, and byte-range logged** |
| **Parquet Footer Caching** | None (Each client query hits S3 over WAN) | **In-memory Go LRU cache (saves 20–50ms per query)** |
| **Self-Hosting Portability** | Complex CORS & DNS setup per environment | **Native standard HTTP; runs identically anywhere** |

---

## 4. In-Memory Parquet Footer Cache Design

DuckDB-Wasm executes analytical queries by first requesting the file metadata footer (typically the last 4KB to 32KB of the Parquet file). Because Parquet files written by the RTA Exporter are **strictly immutable**:
1. The backend inspects incoming `Range: bytes=-N` or `Range: bytes=offset-fileEnd` requests.
2. If the requested byte range covers the footer, the backend checks an in-memory LRU cache (`sync.Map` or `ristretto`).
3. **On Cache Hit**: The metadata is returned to DuckDB-Wasm in **under 0.5 milliseconds directly from RAM**, completely bypassing the network hop to S3.
4. **On Cache Miss**: The backend fetches the chunk from S3, stores it in the LRU cache (capped at e.g. 256MB total memory), and streams it to the client.

This optimization offsets the internal network hop and frequently makes queries **faster than direct S3 pre-signed URLs**.

---

## 5. Go Backend Architecture & Chi Router Design

### Why `go-chi/chi`?

1. **100% Standard `net/http`**: Standard handler signatures allow clean integration with Go's `http.ServeContent` and `io.Copy`.
2. **Zero Allocation Radix Router**: Radix tree router with zero heap allocations during URL matching.
3. **Sub-Router Composability**: Clean separation between public ingestion endpoints (`/v1/*`) and authenticated storage/manifest APIs (`/api/v1/*`).

### Repository Directory Structure

```text
cmd/server/main.go
  │
  ├── internal/
  │    ├── config/          # Environment variables & YAML config
  │    ├── router/          # Chi router setup & middleware assembly
  │    │     ├── middleware/  # Auth (Phase 8), CORS, RequestID, Zap Logger, Recoverer
  │    │     └── routes.go    # Route definitions & mount points
  │    ├── handler/         # HTTP Handlers
  │    │     ├── health.go    # /api/v1/health & /api/v1/ready
  │    │     ├── manifest.go  # /api/v1/query/manifest
  │    │     ├── storage.go   # /api/v1/storage/{path} (Streaming Range Proxy)
  │    │     ├── services.go  # /api/v1/services discovery
  │    │     └── otlp.go      # /v1/traces, /v1/metrics, /v1/logs
  │    ├── service/         # Business Logic
  │    │     ├── manifest.go  # Partition pruning & file resolution
  │    │     ├── proxy.go     # Range forwarding & S3 streaming
  │    │     ├── cache.go     # In-memory Parquet footer LRU cache
  │    │     └── ingest.go    # Direct in-process OTLP-to-Parquet ingestion
  │    └── s3/              # AWS SDK v2 S3 client wrapper
  │
  └── api/
       └── openapi.yaml     # Canonical OpenAPI 3.1 Contract
```

### Storage Proxy Handler Implementation Pattern

```go
func (h *StorageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    path := chi.URLParam(r, "path")
    rangeHeader := r.Header.Get("Range")

    // Check footer cache if applicable
    if data, ok := h.cache.GetFooter(path, rangeHeader); ok {
        w.Header().Set("Content-Type", "application/vnd.apache.parquet")
        w.Header().Set("Accept-Ranges", "bytes")
        w.WriteHeader(http.StatusPartialContent)
        w.Write(data)
        return
    }

    // Stream from private S3 using IAM client
    obj, err := h.s3Client.GetObject(r.Context(), &s3.GetObjectInput{
        Bucket: aws.String(h.bucket),
        Key:    aws.String(path),
        Range:  aws.String(rangeHeader),
    })
    if err != nil {
        handleS3Error(w, err)
        return
    }
    defer obj.Body.Close()

    // Pass through S3 response headers
    w.Header().Set("Content-Type", *obj.ContentType)
    w.Header().Set("Accept-Ranges", "bytes")
    if obj.ContentRange != nil {
        w.Header().Set("Content-Range", *obj.ContentRange)
        w.WriteHeader(http.StatusPartialContent)
    } else {
        w.WriteHeader(http.StatusOK)
    }

    io.Copy(w, obj.Body)
}
```

---

## 6. Authentication Architecture & Deferred Scope (Phase 8)

To ensure rapid, frictionless verification of the end-to-end pipeline, **Phase 5 operates unauthenticated**:
- All endpoints (`/api/v1/services`, `/api/v1/query/manifest`, `/api/v1/storage/{path}`, and `/v1/*`) require zero credentials during development, testing, and staging.
- **Enterprise Authentication (Deferred to Phase 8)**: Full authentication—including Enterprise SSO / OAuth2 (OIDC) federation for human engineers and scoped API keys (`X-API-Key`) for autonomous AI agents—will be implemented as part of the final Lakehouse & Catalog phase (Phase 8).
- This separation ensures that the core storage proxy, byte-range streaming, in-memory footer caching, and direct OTLP ingestion engine can be verified, benchmarked, and stabilized first without authentication friction.

---

## 7. OpenObserve-Style Direct OTLP Ingestion Engine

Following the **OpenObserve model**, the backend exposes standard OTLP/HTTP endpoints to accept telemetry directly from standard OpenTelemetry applications, agents, and SDKs without requiring an external proxy or intermediate forwarder:
- `POST /v1/traces`
- `POST /v1/metrics`
- `POST /v1/logs`

### Dual Content-Type Protocol Handling
- `application/x-protobuf`: Standard binary payload containing uncompressed or gzip-compressed OpenTelemetry Protocol buffers (`ExportTraceServiceRequest`, `ExportMetricsServiceRequest`, `ExportLogsServiceRequest`).
- `application/json`: Standard JSON-serialized OTLP representation.

### Ingestion Path Execution
Incoming batches are parsed directly in-process using RTA's shared Arrow/Parquet engine:
1. Payloads are deserialized from Protobuf/JSON into OpenTelemetry memory models (`ptrace.Traces`, `pmetric.Metrics`, `plog.Logs`).
2. Telemetry records are converted into columnar Arrow `RecordBatch` instances using zero-copy conversion routines.
3. Batches are appended to the durable local spool (WAL) and fsynced.
4. The background rotation worker commits immutable Parquet files directly to private S3 partitions.

---

## 8. Contract-First API Workflow (OpenAPI 3.1)

All endpoints, query parameters, request schemas, and error structures are specified strictly in [`api/openapi.yaml`](file:///Users/deepak/Deepak/github/rta/api/openapi.yaml).

### Frontend Integration with DuckDB-Wasm

```typescript
import { paths } from './api/schema';

// 1. Fetch Manifest with internal storage proxy URLs
const response = await fetch('/api/v1/query/manifest', {
  method: 'POST',
  headers: { 
    'Content-Type': 'application/json',
    // In Phase 5, auth is unauthenticated. In Phase 8: 'Authorization': `Bearer ${token}`
  },
  body: JSON.stringify({
    signals: ['traces'],
    time_range: { from: startTime.toISOString(), to: endTime.toISOString() },
    service: selectedService,
  }),
});
const manifest = await response.json();

// 2. Query DuckDB-Wasm directly via authenticated proxy URLs
// Every range request automatically hits the streaming proxy endpoint
const urls = manifest.files.map((f: any) => `'${f.proxy_url}'`).join(', ');
const sql = `SELECT * FROM read_parquet([${urls}]) WHERE duration_nano > 5000000;`;
const results = await dbClient.query(sql);
```
```
