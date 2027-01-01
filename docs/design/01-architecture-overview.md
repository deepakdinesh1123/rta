# Architecture Overview

## Mission

The primary mission is to build a self-hostable observability data pipeline implemented as a unified **Go Backend Service for OpenTelemetry traces, metrics, and logs**. The backend directly ingests standard OTLP HTTP data (`/v1/traces`, `/v1/metrics`, `/v1/logs`), enforces crash-consistent durability, writes immutable columnar Parquet files suitable for local querying and downstream object storage, and serves an authenticated streaming byte-range storage proxy with in-memory footer caching for zero-copy DuckDB analysis.

OpenObserve's ingestion and storage lifecycle serves as our architectural reference—specifically its pattern of durable append-only ingestion, direct OTLP HTTP intake, decoupled analytical file formation, and immutable storage—without requiring its distributed infrastructure.

---

## Product Principles

1. **Unified Signals**: Native support for traces, metrics, and logs in columnar Parquet format using standard OpenTelemetry schemas.
2. **Local and Single-Process Architecture**: Ingestion receiver, Parquet engine, durable spool, storage uploader, and query proxy in a single Go binary. No Kafka, Zookeeper, or JVM overhead.
3. **Standard OpenTelemetry Integration**: Native compatibility with standard OTLP HTTP exporters (Protobuf and JSON). Applications send directly to `:8080/v1/traces`, `:8080/v1/metrics`, and `:8080/v1/logs`.
4. **Immutable Analytical Parquet Files**: Parquet files are written once, closed, synced, and atomically renamed. Completed files are never mutated.
5. **Correctness and Durability over Premature Throughput**: Telemetry is acknowledged only after being durably committed to non-volatile storage.
6. **No Phantom Exactly-Once Claims**: Designed for recoverable at-least-once delivery; idempotency handled via trace/span IDs and metric series timestamps.
7. **Zero Client Access to S3 or Parquet**: S3 storage remains strictly private. No pre-signed URLs, no public CORS, and no client-side Parquet reads. All client data access goes through the server query API (`POST /api/v1/query`), which returns Arrow IPC result tables only. There is no browser-side query engine (DuckDB-Wasm).
8. **Decoupled Server Analytics**: Query execution runs on the server using an isolated native DuckDB executor bounded by memory multipliers and result caches, leaving browser clients thin and lightweight.

---

## Architecture Diagram

```mermaid
flowchart TD
    subgraph Client ["Client Layer"]
        App["Application / telemetrygen\n(Traces, Metrics, Logs)"]
    end

    subgraph Backend ["RTA Go Backend Service (rta-backend)"]
        Router["Go Chi Router & Middlewares\n(:8080)"]
        
        subgraph IngestPlane ["Ingestion Plane"]
            OTLPRcv["OTLP HTTP Handlers\n(/v1/traces, /v1/metrics, /v1/logs)"]
            SpoolWriter["Spool / WAL Writer\n(FS Flush + Sync)"]
            ArrowEngine["Arrow Go v18 Normalizer\n(Traces, Metrics, Logs)"]
            ParquetWriter["Atomic Parquet Writer\n(Staging -> Sync -> Rename)"]
            S3Uploader["S3 Streaming Uploader"]
        end

        subgraph QueryPlane ["Server Query Plane"]
            QueryAPI["Server Query Service\n(POST /api/v1/query)"]
            DuckDBExec["Bounded Native DuckDB Executor\n(DuckLake Catalog Engine)"]
            ResultCache["Result Cache (LRU)"]
            ManifestAPI["Query Manifest Provider\n(/api/v1/query/manifest)"]
        end
    end

    subgraph LocalStorage ["Local Persistent Storage"]
        SpoolDir["Spool Directory\n(/spool/*.spool)"]
        TempParquet["Staging Directory\n(/output/.staging/*.tmp.parquet)"]
        FinalParquet["Output Directory\n(/output/{signal}/*.parquet)"]
    end

    subgraph ObjectStorage ["Object Storage (Local SeaweedFS / S3)"]
        S3Bucket["s3://rta-telemetry/\n(traces/, metrics/, logs/)"]
    end

    subgraph FrontendQuery ["Analysis & Dashboard Layer"]
        DuckDBCLI["DuckDB CLI\n(Operator direct access)"]
        Dashboard["Web Dashboard\n(Thin Client, Observable Plot)"]
    end

    App -->|OTLP HTTP Protobuf/JSON| Router
    Router --> OTLPRcv
    OTLPRcv --> SpoolWriter
    SpoolWriter -->|1. Write + Sync| SpoolDir
    SpoolWriter -->|2. Durable Ack| OTLPRcv
    
    SpoolWriter --> ArrowEngine
    ArrowEngine --> ParquetWriter
    ParquetWriter -->|3. Write| TempParquet
    ParquetWriter -->|4. Sync + Atomic Rename| FinalParquet
    FinalParquet -->|5. Upload| S3Uploader
    S3Uploader -->|6. PUT S3| S3Bucket

    Dashboard -->|"POST /api/v1/query (Typed Kind)"| QueryAPI
    QueryAPI --> ResultCache
    QueryAPI --> DuckDBExec
    DuckDBExec -->|Internal Read / DuckLake| S3Bucket
    QueryAPI -->|Arrow IPC Table| Dashboard

    DuckDBCLI -->|Direct Parquet verification| FinalParquet
```

---

## Core Components

| Component | Responsibility | Failure Domain |
| :--- | :--- | :--- |
| **OTLP Ingestion Handlers** | High-throughput HTTP endpoints (`/v1/*`) parsing Protobuf & JSON. | Malformed payloads rejected immediately with HTTP 400. |
| **Spool / WAL** | Append-only disk spool file storing serialized batches. | fsync boundary: ensures durability before export acknowledgment. |
| **Arrow/Parquet Engine**| Apache Arrow Go (`arrow-go/v18`) converting telemetry into columnar Parquet. | Enforces schema validation, UTC nanosecond timestamps, and Snappy compression. |
| **Atomic Publisher** | Atomically moves `.tmp.parquet` to final partition path via filesystem rename. | Guarantees query engine never reads partially written files. |
| **S3 Streaming Uploader** | Streams completed Parquet files to SeaweedFS or AWS S3. | Network retry with backoff; WAL protects uncommitted files. |
| **Server Query Service** | Executes bounded native DuckDB queries (`POST /api/v1/query`) over DuckLake and streams Arrow IPC results. | Admission control rejects oversized queries; isolated executor protects ingestion. |
| **Result LRU Cache** | In-memory cache for executed query results keyed by kind, parameters, and DuckLake snapshot ID. | Bounded memory; cache misses fall through to the native executor. |
| **Manifest Provider** | Resolves time-partitioned Parquet files for query planning and operator inspection (`/api/v1/query/manifest`). | Prunes partitions based on query time window and service filters. |

---

## System Boundaries and Assumptions

1. **Filesystem Atomicity**: The operating system supports atomic `rename()` operations within the same filesystem mount for both spool files and Parquet files.
2. **Crash Consistency**: The process or host may terminate abruptly (SIGKILL, power failure) at any moment. Startup reconciliation safely recovers from durable spools.
3. **Decoupled Planes**: Query plane and ingestion plane are decoupled. Slow queries or network hiccups reading S3 never stall or crash incoming telemetry ingestion.
4. **Data Mutability**: Completed Parquet files are strictly immutable. Downstream compaction produces new files.
