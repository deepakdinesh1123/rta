# Durability & WAL Protocol Specification

## The Durability Boundary

The fundamental durability invariant of the `parquetexporter` is:
> **The exporter MUST NOT return success to the caller for telemetry that exists only in volatile memory.**

Returning `nil` from `ConsumeTraces` guarantees that the trace batch has been serialized, written to the local persistent filesystem, and flushed via `fsync()`.

---

## File Lifecycle & State Transitions

```mermaid
stateDiagram-v2
    [*] --> SpoolActive: Batch Arrival
    SpoolActive --> SpoolClosed: Rotation Threshold Reached (time/size/count)
    SpoolActive --> SpoolSync: Write & fsync (durable write boundary)
    SpoolSync --> SpoolActive: Acknowledge export call
    
    SpoolClosed --> ParquetWriting: Worker claims spool segment
    ParquetWriting --> ParquetSync: Parquet closed & fsync
    ParquetSync --> ParquetPublished: Atomic rename (.tmp.parquet -> .parquet)
    ParquetPublished --> SpoolRetired: Spool segment marked retired / deleted
    SpoolRetired --> [*]
```

### File Naming Conventions

| Stage | Path Pattern | Description |
| :--- | :--- | :--- |
| **Spool In-Progress** | `/spool/{segment_id}.spool.tmp` | Open segment currently receiving appended batches. |
| **Spool Committed** | `/spool/{segment_id}.spool` | Closed segment ready for Parquet conversion. |
| **Parquet Staging** | `/output/.staging/{file_id}.tmp.parquet` | Active Parquet writer encoding record batches. |
| **Parquet Final** | `/output/{file_id}.parquet` | Fully synced, immutable analytical file. |
| **Spool Checkpoint** | `/spool/{segment_id}.retired` (or deletion) | Spool segment safe for garbage collection. |

Segment and File IDs are globally unique, monotonically increasing or timestamp-prefixed (e.g., `spool-20261020-143000-001.spool`).

---

## Write Path (Synchronous Ingestion)

```mermaid
sequenceDiagram
    participant OTLP as Upstream Batch Processor
    participant Exporter as parquetexporter
    participant Normalizer as Schema Normalizer
    participant Spool as Spool File (Disk)

    OTLP->>Exporter: ConsumeTraces(ctx, ptrace.Traces)
    Exporter->>Normalizer: Normalize to internal binary format
    Normalizer-->>Exporter: Encoded bytes + Record count
    
    Note over Exporter,Spool: Critical Section (Mutex Protected)
    Exporter->>Spool: Append record framing (Length + CRC32 + Payload)
    Exporter->>Spool: file.Sync() (fsync)

    alt Sync Success
        Exporter-->>OTLP: nil (Success acknowledged)
    else Sync Failure (e.g. ENOSPC, EIO)
        Exporter-->>OTLP: error (Collector retries or routes to dead-letter)
    end
```

1. **Serialization**: Convert `ptrace.Traces` into framed protobuf or length-prefixed binary records in memory.
2. **Framing**: Each entry in the spool includes:
   - Magic bytes (`0x53504F4C` - "SPOL")
   - Payload length (`uint32`)
   - CRC32 checksum (`uint32`)
   - Payload bytes (OTLP protobuf serialized traces)
3. **Commit & Sync**: Write buffer to active spool file and execute `file.Sync()`.
4. **Acknowledgment**: On successful sync, return `nil` to caller. If disk write or `Sync()` fails, return error immediately; data is not acknowledged.

---

## Worker Conversion Path (Asynchronous Parquet Generation)

The background worker operates in a decoupled loop:

1. **Segment Rotation**: When the active spool segment exceeds size limit (e.g., 64MB), record limit (e.g., 50,000), or age limit (e.g., 30s):
   - The file handle is flushed, synced, and closed.
   - The file is renamed from `.spool.tmp` to `.spool`.
   - A new `.spool.tmp` is created for new ingestion writes.
2. **Parquet Generation**:
   - The worker picks up completed `.spool` files in chronological order.
   - Reads framed batches, validating CRC32 checksums.
   - Converts traces to Apache Arrow `RecordBatch` instances adhering to the fixed trace schema.
   - Writes record batches to a temporary Parquet file (`.tmp.parquet`) using configured compression (Snappy or ZSTD).
3. **Atomic Publication**:
   - The Parquet writer is closed.
   - The underlying file is synced via `file.Sync()`.
   - The file is atomically renamed from `/output/.staging/{file_id}.tmp.parquet` to `/output/{file_id}.parquet`.
4. **Spool Retirement**:
   - After atomic rename completes, the worker deletes or marks `/spool/{segment_id}.spool` as retired.
   - A checkpoint manifest records the highest processed segment ID.

---

## Startup Recovery & Reconciliation

When the Collector boots (or restarts after a sudden crash):

```mermaid
flowchart TD
    Start(["Exporter Start"]) --> ScanDirs["Scan /spool and /output dirs"]
    ScanDirs --> CleanTemp["Remove incomplete *.tmp.parquet files"]
    CleanTemp --> FindSpools["Find all pending *.spool files"]
    FindSpools --> CheckOutput{"Check if output Parquet exists<br/>for spool segment?"}
    CheckOutput -- Yes --> RetireSpool["Retire spool segment"]
    CheckOutput -- No --> ReplaySpool["Read, rebuild Arrow batches, write Parquet"]
    ReplaySpool --> PublishParquet["Sync + Atomic Rename to .parquet"]
    PublishParquet --> RetireSpool
    RetireSpool --> CheckRemaining{"More spools?"}
    CheckRemaining -- Yes --> CheckOutput
    CheckRemaining -- No --> RecoverPartialSpool["Check for dirty *.spool.tmp"]
    RecoverPartialSpool --> ValidateFrames["Read valid frames up to first corrupt/partial frame"]
    ValidateFrames --> FinalizeSpool["Truncate at last valid frame & close to .spool"]
    FinalizeSpool --> ReplaySpool
    FinalizeSpool --> Ready(["Enter Normal Operation"])
```

### Recovery Invariants:
1. **Incomplete Parquet files (`*.tmp.parquet`)**: Any temporary Parquet files remaining in staging were uncommitted prior to crash. They are deleted immediately.
2. **Unfinished Spool files (`*.spool.tmp`)**: The recovery manager reads frames sequentially from the start. If the tail contains a torn or partial frame (due to abrupt power cut during write), the file is truncated at the last verified CRC32 boundary and promoted to `.spool` for replay.
3. **Deduplication via Segment Metadata**: Each Parquet file includes the source spool `segment_id` in its file-level Parquet KeyValue metadata. If a `.parquet` file with that `segment_id` already exists, the spool is safely retired without re-generating duplicates.

---

## Failure Modes & Guarantees

| Failure Scenario | System Behavior | Data Integrity Result |
| :--- | :--- | :--- |
| **Crash during Spool Write** | Partial frame at tail of `.spool.tmp`. Exporter never returned success. | Recovery truncates partial frame. Client never got ack, will retry. **Zero lost acked data.** |
| **Crash after Spool Ack, before Parquet** | `.spool` intact on disk. | Recovery discovers `.spool`, re-encodes to Parquet. **Zero data loss.** |
| **Crash during Parquet Write** | Incomplete `.tmp.parquet` left on disk. | Incomplete file wiped on startup; spool reprocessed. **Zero data corruption.** |
| **Crash after Parquet Rename, before Spool Delete** | Both `.parquet` and `.spool` exist. | Recovery checks file metadata; sees `.parquet` already published; retires spool. **No duplicate Parquet file created.** |
| **Disk Full (`ENOSPC`)** | Write or `Sync()` returns error. | `ConsumeTraces` propagates error to Collector. Batch processor retries or upstream receives backpressure. Exporter rejects further writes until disk clears. |
| **Permission Denied (`EACCES`)** | Directory initialization or file open fails. | Exporter fails to start (`Start()` returns error). Collector halts cleanly. |

### Documented Delivery Guarantee:
- **At-Least-Once Delivery**: The system guarantees zero loss of acknowledged records. 
- **Duplicate Window**: In the rare event of a crash during segment rotation where upstream re-sends an unacknowledged batch whose predecessor batch was in the same segment, upstream retries may introduce duplicate spans. Applications should rely on `trace_id` + `span_id` deduplication during query execution if duplicate-free exact metrics are required.

