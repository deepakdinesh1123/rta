# Configuration

Sutra is configured entirely through environment variables. Defaults work out of the box for local Docker Compose; override them for production PostgreSQL, AWS S3, or tighter resource budgets.

## Core Server

| Variable | Default | Description |
| :--- | :--- | :--- |
| `ENV` | `production` | Runtime environment (`dev` enables verbose dev logging; surfaced via `GET /api/v1/config`). |
| `HOST` | `0.0.0.0` | HTTP server bind address. |
| `PORT` | `8080` | HTTP server port. |
| `READ_TIMEOUT` | `15s` | Maximum duration for reading HTTP requests. |
| `WRITE_TIMEOUT` | `45s` | Maximum duration for writing responses (auto-raised to at least `QUERY_TIMEOUT + 5s`). |
| `CORS_ALLOWED_ORIGINS` | `*` | Comma-separated allowed browser origins (set to your dashboard URL in production). |

## Storage & Catalog

| Variable | Default | Description |
| :--- | :--- | :--- |
| `DB_DRIVER` | `sqlite` | Catalog metadata backend: `sqlite` or `postgres`. |
| `DB_DSN` | `data/rta.db` | SQLite file path or PostgreSQL connection string (credentials are automatically redacted in logs). |
| `S3_ENDPOINT` | `http://127.0.0.1:8333` | S3-compatible endpoint (`http://` or `https://`). |
| `S3_BUCKET` | `rta-telemetry` | Private S3 bucket for DuckLake Parquet data files. |
| `S3_REGION` | `us-east-1` | S3 region. |
| `S3_FORCE_PATH_STYLE` | `true` | `true` for SeaweedFS / MinIO, `false` for AWS S3 virtual-hosted buckets. |
| `AWS_ACCESS_KEY_ID` | `any` | S3 access key. |
| `AWS_SECRET_ACCESS_KEY` | `any` | S3 secret key. |

## OTLP Ingestion Limits

| Variable | Default | Description |
| :--- | :--- | :--- |
| `OUTPUT_DIRECTORY` | `/tmp/rta/output` | Local staging directory for atomic Parquet writes. |
| `SPOOL_DIRECTORY` | `/tmp/rta/spool` | Local directory reserved for Phase 7 durable WAL spool segments (checked by `/api/v1/ready`; see [Roadmap](../roadmap.md#phase-7-durable-spool-wal-protocol)). |
| `COMPRESSION` | `snappy` | Parquet compression codec (`snappy`, `zstd`, or `none`). |
| `OTLP_MAX_BODY_BYTES` | `33554432` (32 MiB) | Maximum raw OTLP HTTP request body size. |
| `OTLP_MAX_DECOMPRESSED_BYTES` | `67108864` (64 MiB) | Maximum decompressed gzip OTLP payload size. |
| `INGEST_MAX_CONCURRENT` | `16` | Max concurrent in-flight OTLP requests before HTTP `429`. |

## Query Engine Guardrails

| Variable | Default | Description |
| :--- | :--- | :--- |
| `QUERY_WORKERS` | `4` | Bounded concurrent DuckDB query workers. |
| `QUERY_QUEUE_CAPACITY` | `32` | Admission queue depth before HTTP `429`. |
| `QUERY_TIMEOUT` | `30s` | Per-query execution timeout. |
| `QUERY_MAX_SCAN_BYTES` | `2147483648` (2 GiB) | Max estimated scan size from DuckLake metadata before HTTP `413`. |
| `QUERY_MAX_RESULT_BYTES` | `52428800` (50 MiB) | Max serialized Arrow IPC or JSON response size before HTTP `413`. |
| `QUERY_CACHE_BYTES` | `67108864` (64 MiB) | In-memory LRU query result cache size. |
| `QUERY_CACHE_TTL` | `15s` | Result cache entry TTL. |
| `MAX_QUERY_WINDOW_DAYS` | `14` | Maximum allowed query time range window. |
