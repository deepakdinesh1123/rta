# Testing and Benchmarking Guide

## Overview

Testing the RTA backend and telemetry pipeline requires validating four strict quality gates:

1. **Durability Invariant**: No acknowledged record is ever lost across abrupt process termination.
2. **Schema Correctness**: Generated Parquet files conform to specification and load cleanly into DuckDB.
3. **Thread Safety**: Concurrent ingestion produces zero race conditions or data corruption.
4. **Predictable Performance**: Memory consumption is bounded under sustained throughput.

---

## Automated Test Suites

### 1. Unit Tests (`backend/internal/...`)
- `traces_test.go`: Asserts exact Arrow schema generation, dictionary encodings, and attribute normalization for traces.
- `metrics_test.go`: Tests columnar Arrow generation for Gauges, Sums, and Histograms.
- `logs_test.go`: Tests 17-column Arrow normalization for logs (`body_tokens`) and polymorphic JSON body representations.
- `writer_test.go` & `bloom_test.go`: Asserts atomic file publishing (`.tmp.parquet` -> `fsync` -> rename), `trace_id` bloom filters, and compression codecs (`snappy`, `zstd`).
- `query_test.go`: Verifies AST SQL validation, time-range scoping, two-stage metric rollups, Arrow IPC / JSON serialization limits, result cache, and admission backpressure.
- `config_test.go` & `catalog_test.go`: Verifies environment config parsing, DSN redaction, and service catalog caching.

Run:
```bash
devenv tasks run test:unit
```

### 2. End-to-End Integration Tests (`backend/test/integration/...`)
Comprehensive tests spinning up the backend over real HTTP transports and SeaweedFS, verifying:
- Database connectivity check and dynamic SQLite migrations on startup.
- Direct OTLP HTTP Protobuf intake for `/v1/traces`, `/v1/metrics`, and `/v1/logs`.
- Dynamic microservice registration across all three signals via `GET /api/v1/services`.
- Atomic Parquet staging, DuckLake ACID commits to S3, and partition pruning.
- Server-side query execution across `/api/v1/traces`, `/api/v1/metrics`, `/api/v1/logs`, and `POST /api/v1/query` returning Apache Arrow IPC and JSON results.

Run:
```bash
devenv tasks run test:integration
```

### 3. Comprehensive Analysis (Linter + Unit + Integration)
```bash
devenv tasks run check:all
```

---

## Ingesting Traces with `telemetrygen`

The repository provides a hermetic workload generator in `cmd/telemetrygen` that streams realistic traces, metrics, and logs directly to the RTA backend (`http://127.0.0.1:8080/v1/*`) via compressed OTLP HTTP Protobuf.

### 1. Generate Synthetic Telemetry via Task
```bash
# Ingest 14 days of realistic traces, metrics, and logs
devenv tasks run telemetry:generate
```

### 2. Run Direct Telemetry Generator
```bash
go run ./cmd/telemetrygen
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
| **Backend RSS Memory** | MiB | Resident memory usage under sustained load. |
| **Backend CPU** | % of 1 Core / total | CPU consumption during active compression. |
| **Parquet File Count** | integer | Total files generated over duration. |
| **Average File Size** | MiB | Mean size of published Parquet files. |
| **Dropped Spans** | count | Must be strictly 0. |
| **Duplicated Spans** | count | Counted via `count(*) - count(distinct span_id)`. |

