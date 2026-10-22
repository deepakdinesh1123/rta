# Architecture Overview

## Mission

The primary mission is to build a self-hostable observability data pipeline implemented as a custom **Go OpenTelemetry Collector exporter for traces and metrics**. The exporter ingests OpenTelemetry trace data (`ptrace.Traces`) and metric data (`pmetric.Metrics`) via the standard OTLP receiver, enforces crash-consistent durability, and writes immutable, analytical Parquet files suitable for local querying and downstream object storage. Logs are intentionally deferred to a future milestone.

OpenObserve's ingestion and storage lifecycle serves as our architectural reference—specifically its pattern of durable append-only ingestion, decoupled analytical file formation, and immutable storage—without requiring its distributed infrastructure.

---

## Product Principles

1. **Traces & Metrics First**: Focus exclusively on high-performance traces and metrics initially; logs are deferred for later.
2. **Local and Single-Process MVP**: No external queues (NATS/Kafka), databases (PostgreSQL), distributed workers, or Kubernetes dependencies in the MVP.
3. **Standard OpenTelemetry Integration**: Native compatibility with the standard OTLP receiver and batch processor. Applications send standard OTLP/gRPC or OTLP/HTTP.
4. **Immutable Analytical Parquet Files**: Parquet files are written once, closed, synced, and atomically renamed. Never mutate completed files.
5. **Correctness and Durability over Premature Throughput**: Telemetry is never acknowledged to the client until it is durably committed to non-volatile storage.
6. **No Phantom Exactly-Once Claims**: Design for recoverable at-least-once delivery; clearly define and test deduplication mechanisms and duplicate windows.
7. **Empirical Benchmarking**: Baseline and benchmark each release recording workload, hardware, throughput, memory, file counts, and dropped/duplicated records.
8. **Decoupled Analytics**: Validate output using DuckDB CLI first before integrating browser-side querying (DuckDB-Wasm).

---

## Architecture Diagrams

### MVP Ingestion & Storage Pipeline

```mermaid
flowchart TD
    subgraph Client ["Client Layer"]
        App["Application / telemetrygen\n(Traces & Metrics)"]
    end

    subgraph Collector ["OpenTelemetry Collector Process"]
        Recv["OTLP Receiver\n(:4317 gRPC / :4318 HTTP)"]
        BatchTraces["Batch Processor (Traces)"]
        BatchMetrics["Batch Processor (Metrics)"]
        Exp["Custom Parquet Exporter\n(parquetexporter)"]
        
        subgraph ExporterInternal ["Exporter Internals"]
            SpoolWriter["Spool / WAL Writer\n(FS Flush + Sync)"]
            Worker["Rotation & Parquet Worker\n(Background Goroutine)"]
        end
    end

    subgraph LocalStorage ["Local Persistent Storage"]
        SpoolDir["Spool Directory\n(/spool/*.spool)"]
        TempParquet["Staging Directory\n(/active/*.tmp.parquet)"]
        FinalTraces["Traces Staging\n(/output/traces/*.parquet)"]
        FinalMetrics["Metrics Staging\n(/output/metrics/*.parquet)"]
    end

    subgraph ObjectStorage ["Object Storage (Local SeaweedFS / S3)"]
        S3Bucket["s3://rta-telemetry/\n(traces/ & metrics/)"]
    end

    subgraph QueryLayer ["Validation & Benchmark Query"]
        DuckDB["DuckDB CLI / Wasm\n(httpfs S3 Range Queries)"]
    end

    App -->|OTLP/gRPC| Recv
    Recv --> BatchTraces
    Recv --> BatchMetrics
    BatchTraces --> Exp
    BatchMetrics --> Exp
    Exp --> SpoolWriter
    SpoolWriter -->|1. Write + Sync| SpoolDir
    SpoolWriter -->|2. Durable Ack| Exp
    
    Worker -->|3. Read completed spool| SpoolDir
    Worker -->|4. Build Arrow Batch & Write| TempParquet
    Worker -->|5. Flush + Sync + Atomic Rename| FinalTraces
    Worker -->|5. Flush + Sync + Atomic Rename| FinalMetrics
    Worker -->|6. Checkpoint / Retire Spool| SpoolDir
    
    FinalTraces -->|7. Upload| S3Bucket
    FinalMetrics -->|7. Upload| S3Bucket

    S3Bucket -.->|HTTP Range Reads| DuckDB
```

---

## Core Components

| Component | Responsibility | Failure Domain |
| :--- | :--- | :--- |
| **OTLP Receiver** | Standard OTel gRPC/HTTP endpoint receiving `ptrace.Traces`. | Unauthenticated or malformed payloads rejected immediately. |
| **Batch Processor** | Standard Collector component aggregating spans by size/timeout. | Buffered in memory; backpressure applied if downstream stalls. |
| **`parquetexporter`** | Custom Collector traces exporter plugin. | Validates config, translates batches, drives spool persistence. |
| **Spool / WAL** | Append-only disk spool file storing serialized trace batches. | fsync boundary: ensures durability before export acknowledgment. |
| **Rotation Worker** | Background worker reading closed spool segments and writing Parquet. | Decouples I/O-heavy columnar encoding from ingestion path. |
| **Arrow/Parquet Engine**| Apache Arrow Go (`arrow-go/v18`) converting rows to columnar Parquet. | Enforces fixed schema, UTC nanosecond timestamps, and compression. |
| **Atomic Publisher** | Atomically moves `.tmp.parquet` to final `.parquet` via filesystem rename. | Guarantees query engine never reads partially written files. |

---

## System Boundaries and Assumptions

1. **Filesystem Atomicity**: The operating system supports atomic `rename()` operations within the same filesystem mount for both spool files and Parquet files.
2. **Crash Consistency**: The process or host may terminate abruptly (SIGKILL, power failure) at any moment. Startup reconciliation safely restarts from durable spools.
3. **Memory Limits**: Memory is strictly bounded. Backpressure cascades upstream to prevent collector Out-Of-Memory (OOM) errors under sustained load.
4. **Data Mutability**: Completed Parquet files are strictly immutable. Downstream compaction or cloud replication always produces new files.

