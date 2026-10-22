# Testing and Benchmarking Guide

## Overview

Testing the `parquetexporter` requires validating four strict quality gates:

1. **Durability Invariant**: No acknowledged span is ever lost across abrupt process termination.
2. **Schema Correctness**: Generated Parquet files conform to the v1 specification and load cleanly into DuckDB.
3. **Thread Safety**: Concurrent ingestion produces zero race conditions or data corruption.
4. **Predictable Performance**: Memory consumption is bounded under sustained throughput.

---

## Automated Test Suites

### 1. Unit Tests
- `config_test.go`: Validates valid/invalid configuration thresholds and defaults.
- `schema_test.go`: Asserts exact Arrow schema generation and attribute normalization.
- `spool_test.go`: Tests binary framing, CRC32 verification, and byte-level frame decoding.

Run:
```bash
go test -v -race ./exporter/parquetexporter/...
```

### 2. Durability & Crash Recovery Tests (`recovery_test.go`)
- **Torn Write Test**: Simulates an abrupt crash by appending half of a frame's bytes to `.spool.tmp`, invoking `RecoverSegment()`, and asserting that the valid preceding frames are recovered and the partial tail is truncated.
- **Corrupt Checksum Test**: Bit-flips bytes in the payload, verifying that the frame is rejected.
- **Uncommitted Cleanup Test**: Places dangling `.tmp.parquet` files in staging, verifying they are scrubbed on startup.
- **Reconciliation Test**: Ensures that if a Parquet file was already generated and published for a spool segment, restarting the exporter does not produce duplicate Parquet rows.

### 3. Integration Tests (`integration/`)
Automated test spinning up an in-process Collector instance with `parquetexporter`, ingesting test spans, waiting for rotation, and invoking `duckdb` via Go's `os/exec` or database driver to assert:

- Total row count matches input span count exactly.
- Specific attributes (`service.name`, `http.method`) match input spans.

### 4. Object Storage Integration Tests (Local SeaweedFS / RustFS)
For testing the Phase 5 S3 adapter locally:
```bash
# Start local SeaweedFS with S3 API on :8333
weed server -s3 -dir=/tmp/weed_data

# Run S3 integration tests against local endpoint
AWS_ENDPOINT_URL=http://localhost:8333 AWS_ACCESS_KEY_ID=any AWS_SECRET_ACCESS_KEY=any \
go test -v -tags=s3 ./integration/...
```

---

## Ingesting Traces with `telemetrygen`

`telemetrygen` is used to generate synthetic, realistic distributed traces.

### 1. Install `telemetrygen`
```bash
go install go.opentelemetry.io/collector/cmd/telemetrygen@latest
```

### 2. Run Single Verification Batch (e.g. 10,000 Spans)
```bash
telemetrygen traces \
  --otlp-endpoint localhost:4317 \
  --otlp-insecure \
  --traces 10000 \
  --workers 4
```

### 3. Run Sustained Load Benchmark (Traces)
```bash
telemetrygen traces \
  --otlp-endpoint localhost:4317 \
  --otlp-insecure \
  --duration 5m \
  --rate 5000 \
  --workers 8
```

### 4. Generate Test Metrics
```bash
telemetrygen metrics \
  --otlp-endpoint localhost:4317 \
  --otlp-insecure \
  --metrics 5000 \
  --workers 4
```

---

## DuckDB Verification Scripts

### 1. Traces Verification
Verify the output traces directory:
```bash
duckdb -c "
SELECT 
    service_name,
    count(*) AS total_spans,
    min(start_time_unix_nano) AS min_ts,
    max(end_time_unix_nano) AS max_ts
FROM read_parquet('output/traces/*.parquet')
GROUP BY service_name;
"
```

### 2. Metrics Verification
Verify the output metrics directory:
```bash
duckdb -c "
SELECT 
    service_name,
    metric_name,
    metric_type,
    count(*) AS total_points,
    min(to_timestamp(time_unix_nano / 1e9)) AS earliest_point,
    max(to_timestamp(time_unix_nano / 1e9)) AS latest_point
FROM read_parquet('output/metrics/*.parquet')
GROUP BY service_name, metric_name, metric_type;
"
```

Verify zero NULLs in required metric columns:
```bash
duckdb -c "
SELECT count(*) AS invalid_records 
FROM read_parquet('output/metrics/*.parquet')
WHERE metric_name IS NULL 
   OR metric_type IS NULL 
   OR service_name IS NULL 
   OR time_unix_nano IS NULL;
"
```
Expected output: `invalid_records = 0`.

---

## Benchmark Reporting Protocol

When publishing performance benchmarks, record the following standard parameters:

| Metric | Measurement Unit | Description |
| :--- | :--- | :--- |
| **Ingestion Rate** | spans / second | Sustained input rate from `telemetrygen`. |
| **Export Latency (p50/p99)** | milliseconds | Time spent inside `ConsumeTraces` (includes disk fsync). |
| **S3 Upload Latency (p50/p99)**| milliseconds | Time taken to stream finalized Parquet file to SeaweedFS/S3. |
| **DuckDB S3 Query Latency** | milliseconds | Cold-start and warm query execution time over S3 via `httpfs`. |
| **Collector RSS Memory** | MiB | Resident memory usage under sustained load. |
| **Collector CPU** | % of 1 Core / total | CPU consumption during active compression. |
| **Parquet File Count** | integer | Total files generated over duration. |
| **Average File Size** | MiB | Mean size of published Parquet files. |
| **Dropped Spans** | count | Must be strictly 0. |
| **Duplicated Spans** | count | Counted via `count(*) - count(distinct span_id)`. |

