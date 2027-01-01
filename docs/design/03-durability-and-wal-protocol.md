# Durability & WAL Protocol Specification

!!! info "Planned Feature — Phase 7"
    Durable `.spool` WAL ingestion and asynchronous batched DuckLake commits are **not yet implemented** in `v0.0.1` Alpha. Currently, OTLP ingestion writes atomic local Parquet files and commits synchronously to DuckLake/S3 before returning `200 OK`. See the [Roadmap](../roadmap.md#phase-7-durable-spool-wal-protocol).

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
        Exporter-->>OTLP: 200 OK (Success acknowledged)
    else Sync Failure (e.g. ENOSPC, EIO)
        Exporter-->>OTLP: error (Client receives HTTP 503/429 and retries)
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

When the backend service boots (or restarts after a sudden crash):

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
| **Disk Full (`ENOSPC`)** | Write or `Sync()` returns error. | Ingestion handler returns HTTP 503 / 429. Upstream receives backpressure and retries. Backend rejects further writes until disk clears. |
| **Permission Denied (`EACCES`)** | Directory initialization or file open fails. | Backend fails to start (`Start()` returns error). Server process halts cleanly. |

### Documented Delivery Guarantee:
- **At-Least-Once Delivery**: The system guarantees zero loss of acknowledged records. 
- **Duplicate Window**: In the rare event of a crash during segment rotation where upstream re-sends an unacknowledged batch whose predecessor batch was in the same segment, upstream retries may introduce duplicate spans. Applications should rely on `trace_id` + `span_id` deduplication during query execution if duplicate-free exact metrics are required.


---

## Design Change (Phase 7): Decoupled, Batched DuckLake Commit Pipeline

### Problem with the inline commit

Today each OTLP request writes its own Parquet file and calls `LakehouseRepository.CommitParquet` before responding. That call runs `INSERT ... SELECT * FROM read_parquet(staged)` behind a single mutex (`c.mu`). Consequences:

1. **Commit rate is capped by one commit's latency.** Requests queue behind the mutex, across all signals.
2. **Double write.** DuckLake re-reads the staged file and writes a new Parquet file to S3, so each batch is written twice. The staged file (with its bloom filter and `body_tokens`) is not the file that lands in S3.
3. **Failed commits are only logged.** The client already received success, and the data stays local and unregistered (an orphan).
4. **Catalog growth.** One snapshot and one tiny file per request, with S3 `PUT` costs to match.

### New pipeline

The request path only appends to the spool. Everything else runs in bounded background stages.

```mermaid
flowchart LR
    Req["OTLP request"] --> Spool["Append to spool + fsync"]
    Spool --> Ack["200 OK"]
    Spool --> Rotate["Rotate segment\n(size / age / records)"]
    Rotate --> Build["Parquet Builder\n(1 file per service per segment)"]
    Build --> Upload["Upload to S3\n(deterministic key)"]
    Upload --> Commit["Committer (per signal)\nregister N files in one snapshot"]
    Commit --> Retire["Retire spool segment"]
```

| Stage | Responsibility | Bounded by |
| :--- | :--- | :--- |
| **Append** (request path) | Frame, write and `fsync` into `.spool.tmp`, then ack | Spool byte budget (§Backpressure) |
| **Rotate** | Close the segment and rename it to `.spool` | Size 64 MiB, age 30 s, 50k records (as above) |
| **Parquet Builder** | Decode frames, split rows by `service_name`, write one Parquet file per service (`.tmp.parquet` → fsync → rename) with bloom filter and `body_tokens` | Worker pool of `BUILDER_WORKERS` |
| **Uploader** | Stream the final file to its deterministic key, e.g. `logs/service_name=auth/{segment_id}-{n}.parquet` | `UPLOAD_WORKERS`, retries with backoff |
| **Committer** (one per signal) | Register uploaded files in DuckLake with `ducklake_add_data_files`, several files per transaction | One in-flight commit per signal, bounded queue |
| **Retire** | Delete the spool segment only after the commit succeeds | n/a |

### Key decisions

1. **Ack boundary is the spool, not the commit.** This also fixes the "failed commit only logged" problem: a segment stays in `.spool` until its files are registered, so a failed commit is retried and never dropped.
2. **Register, do not rewrite.** The committer registers the already-built Parquet file instead of `INSERT ... SELECT`. This removes the second write and keeps the bloom filter, `body_tokens` and footer metadata exactly as written.
   - Because tables are `PARTITIONED BY (service_name)`, the builder writes one file per service under a Hive-style path so registration can map files to partitions.
3. **Group commit.** One transaction registers every file that is ready for that signal (up to `COMMIT_MAX_FILES`, or after `COMMIT_INTERVAL`, default 10 s). This turns request rate into snapshot rate: snapshots per hour depend on the commit interval, not on traffic.
4. **One committer per signal.** Traces, metrics and logs commit independently, replacing the single global mutex. Each committer retries on DuckLake snapshot conflicts with jittered backoff.
5. **Idempotent registration.** Object keys are deterministic (`segment_id` + service + index). Before registering, the committer checks the catalog for the path and skips files already registered. A crash between upload and registration therefore replays safely and produces no duplicates.
6. **Reconciliation job.** At startup and then periodically, list the S3 prefix and compare it with the catalog:
   - In S3 but not in the catalog and the matching segment is gone: register it (if its footer `rta.segment_id` is valid) or delete it after a grace period. This closes the orphaned-file gap.
   - In the catalog but missing in S3: raise an alert (never silently ignore).
7. **Writer isolation.** The committer uses its own DuckDB connection. The read-only query executor from Phase 6 uses a different instance, so queries never block commits and commits never block queries.

### Backpressure (invariant 5)

Ingestion returns `429`/`503` with `Retry-After` when any of these holds:

| Condition | Default |
| :--- | :--- |
| Pending spool bytes (unrotated + unregistered) exceed `SPOOL_MAX_BYTES` | 2 GiB |
| Commit lag (oldest unregistered segment age) exceeds `COMMIT_MAX_LAG` | 5 min |
| Disk full (`ENOSPC`) | n/a |

All stage queues are bounded channels. No unbounded goroutines.

### Freshness tradeoff

Data becomes queryable after rotation + build + upload + commit. With default settings that is roughly `COMMIT_INTERVAL` + build/upload time (tens of seconds), not per-request. This does not provide live tail; that remains a separate concern. Lower the interval if freshness matters more than snapshot count.

### Additional failure modes

| Failure Scenario | System Behavior | Data Integrity Result |
| :--- | :--- | :--- |
| **Crash after upload, before registration** | Object in S3, segment still in `.spool` | Replay rebuilds to the same key, registration is idempotent. **No loss, no duplicate.** |
| **Crash after registration, before spool retire** | File registered, segment still present | Recovery finds the path in the catalog and retires the segment. **No duplicate.** |
| **Catalog unavailable** | Committer retries with backoff, spool grows | Ack is unaffected until `SPOOL_MAX_BYTES` or `COMMIT_MAX_LAG`, then ingest returns 503. **No loss.** |
| **S3 unavailable** | Uploader retries, spool grows | Same as above |
| **Snapshot conflict** | Committer retries with backoff | No data effect |

Delivery guarantee is unchanged: **at-least-once**, with duplicates possible only in the window described above.

### Verification (per `AGENTS.md`)

1. **Baseline benchmark first.** Run `telemetrygen` at rising request rates against the current inline path. Record commit latency, requests/s at the knee, snapshots/hour and file count. Repeat after the change and keep both results in `docs/tech/testing-and-benchmarking-guide.md`.
2. **Crash tests:** `kill -9` at each stage boundary (after spool, after build, after upload, after registration) and assert, with the DuckDB CLI, that spans, metric points and log records are all present exactly once per `segment_id`.
3. **Idempotency:** run the committer twice over the same segment and assert one catalog entry per file.
4. **Backpressure:** stall the catalog and S3, and assert 429/503 and no unbounded goroutine or memory growth.
5. **Snapshot count:** with a 10 s commit interval, assert snapshots per hour stay near 360 per signal regardless of request rate.
6. **Registration check:** confirm the bloom filter and `body_tokens` survive in S3 objects by reading their footers.
7. Run with `CGO_ENABLED=1` and `-race`.

### Open questions

- Confirm `ducklake_add_data_files` behavior with `PARTITIONED BY (service_name)` (Hive path requirements, `body_tokens` list type, schema evolution with `ADD COLUMN`).
- Confirm that concurrent commits to different tables only conflict at the snapshot level, and how the retry behaves under PostgreSQL vs. SQLite catalogs.
- Whether one file per service per segment produces files that are too small at low traffic. Compaction (Phase 8) is the intended fix.
