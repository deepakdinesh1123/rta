# File Rotation & Memory Management Design

## Overview

A robust telemetry pipeline must guard against two critical failure modes:

1. **Unbounded Memory Growth**: High-throughput telemetry spikes causing Out-Of-Memory (OOM) crashes.
2. **Small-File Proliferation**: Rotating files too rapidly, creating millions of tiny files that degrade filesystem inode limits and query performance.

This document details the rotation policies, queue bounding, and graceful shutdown mechanisms.

---

## Rotation Policy & Thresholds

Rotation occurs along two dimensions: **Spool Segments** (ingestion durability) and **Parquet Files** (analytical compaction).

```mermaid
flowchart LR
    Batch["Incoming Batches"] -->|Append| ActiveSpool["Active Spool Segment\n(.spool.tmp)"]
    ActiveSpool --> Condition{"Rotation Condition Met?<br/>• Max Bytes (32MB)<br/>• Max Spans (50,000)<br/>• Max Duration (15s)"}
    Condition -- Yes --> CloseSpool["Close & Sync Spool\nRename to .spool"]
    CloseSpool --> WorkerQueue["Worker Queue"]
    WorkerQueue --> ParquetWorker["Parquet Conversion Worker"]
    ParquetWorker --> WriteParquet["Write & Sync .tmp.parquet"]
    WriteParquet --> AtomicRename["Atomic Rename to .parquet"]
```

### Rotation Triggers

A segment rotates whenever **any** of the following conditions is satisfied:

1. **Size Threshold (`max_segment_size_bytes`)**:
   - Default: `32 MiB` (33,554,432 bytes).
   - Prevents memory bloat during Arrow record batch construction and keeps single-file reads manageable.
2. **Span Count Threshold (`max_span_count`)**:
   - Default: `50,000` spans.
   - Prevents huge memory arrays when individual spans are small.
3. **Time Interval Threshold (`max_segment_duration`)**:
   - Default: `15s`.
   - Bounds the latency between span generation and analytical visibility in DuckDB. Ensures low-traffic environments still rotate data regularly.

---

## Bounded Memory & Backpressure Model

The exporter operates under strict memory bounds. No unbounded buffers or goroutines are permitted.

```mermaid
flowchart TD
    OTLP["OTLP Ingestion Stream"] --> CollectorQueue["Collector Bounded Queue\n(exporterhelper.QueueSettings)"]
    CollectorQueue -->|Batch (Worker Pool)| ExporterWrite["Exporter Append & Sync"]
    
    subgraph MemoryGuard ["Memory Guard & Backpressure"]
        ExporterWrite --> CheckSpoolBacklog{"Pending .spool backlog > Max Limit?"}
        CheckSpoolBacklog -- "Yes (Stalled Disk / Worker)" --> Backpressure["Return Error / 429 Retry Later"]
        CheckSpoolBacklog -- No --> AppendSpool["Write to Active Spool"]
    end

    Backpressure -->|Upstream Cascade| CollectorQueue
    CollectorQueue -->|Queue Full| OTLP
```

### Upstream Backpressure Cascade:
1. **Spool Backlog Limit**: If the background worker falls behind and uncompressed `.spool` files exceed a configurable threshold (e.g., 500 files or 10 GB), `ConsumeTraces` returns a transient retryable error.
2. **Collector Queue Full**: Upstream `exporterhelper` queue fills up.
3. **HTTP 429 / gRPC ResourceExhausted**: The OTLP receiver returns rate-limit or retry codes to the client application or telemetrygen generator.
4. **Zero Silent Dropping**: Telemetry is never dropped silently in memory. The client is explicitly informed to back off.

---

## Graceful Shutdown Protocol

When the Collector receives `SIGTERM` or `SIGINT`:

```mermaid
sequenceDiagram
    participant Host as Collector Engine
    participant Exp as parquetexporter
    participant Spool as Spool File
    participant Worker as Rotation Worker

    Host->>Exp: Shutdown(ctx with timeout, e.g. 30s)
    Exp->>Exp: Set draining state = true (Reject new ConsumeTraces)
    
    Note over Exp,Spool: Flush Active Spool
    Exp->>Spool: Flush active in-flight buffer
    Exp->>Spool: file.Sync()
    Exp->>Spool: Rename .spool.tmp -> .spool

    Exp->>Worker: Signal Stop & Wait
    loop Process Remaining Spools
        Worker->>Worker: Drain queued .spool files to .parquet
    end
    Worker-->>Exp: Drained successfully
    Exp-->>Host: Shutdown complete (nil)
```

### Shutdown Safeguards:
- **Timeout Protection**: If the provided `context.Context` expires before all spools can be converted to Parquet, the process exits cleanly leaving durable `.spool` files on disk.
- **Resumption upon Restart**: The next startup's Recovery Reconciliation step automatically completes the pending conversion of any remaining `.spool` files.

