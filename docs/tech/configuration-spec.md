# Configuration Specification

## Backend Service Configuration

The RTA backend service is configured via environment variables parsed into `backend/internal/config.Config` with safe development defaults.

---

## Environment Variables Reference

### Server & HTTP
| Variable | Default | Description |
| :--- | :--- | :--- |
| `ENV` | `production` | Runtime environment (`dev` enables development zap logging; exposed in `GET /api/v1/config`). |
| `HOST` | `0.0.0.0` | Bind address for the HTTP server. |
| `PORT` | `8080` | TCP port the HTTP backend listens on. |
| `READ_TIMEOUT` | `15s` | Maximum duration for reading the entire request (including headers & body). |
| `WRITE_TIMEOUT` | `45s` | Maximum duration before timing out response writes (auto-adjusted to at least `QUERY_TIMEOUT + 5s`). |
| `CORS_ALLOWED_ORIGINS` | `*` | Comma-separated list of allowed CORS origins (e.g., `http://localhost:3000,http://127.0.0.1:3000`). |

### Ingestion & Local Staging
| Variable | Default | Description |
| :--- | :--- | :--- |
| `SPOOL_DIRECTORY` | `/tmp/rta/spool` | Local directory reserved for Phase 7 durable WAL spool segments (checked by `/api/v1/ready`; see [Roadmap](../roadmap.md#phase-7-durable-spool-wal-protocol)). |
| `OUTPUT_DIRECTORY` | `/tmp/rta/output` | Local staging root directory for atomic Parquet writes before DuckLake commit. |
| `COMPRESSION` | `snappy` | Parquet compression codec (`snappy`, `zstd`, `none`). |
| `OTLP_MAX_BODY_BYTES` | `33554432` (32 MiB) | Maximum allowed raw HTTP request body size on `/v1/{traces,metrics,logs}`. |
| `OTLP_MAX_DECOMPRESSED_BYTES` | `67108864` (64 MiB) | Maximum allowed decompressed gzip payload size on OTLP endpoints. |
| `INGEST_MAX_CONCURRENT` | `16` | Maximum concurrent in-flight OTLP ingest requests (returns HTTP `429` when saturated). |

### S3 Object Storage
| Variable | Default | Description |
| :--- | :--- | :--- |
| `S3_ENDPOINT` | `http://127.0.0.1:8333` | S3-compatible API endpoint (`http://` or `https://` URL for SeaweedFS, MinIO, or AWS S3). |
| `S3_BUCKET` | `rta-telemetry` | Destination private S3 bucket name for DuckLake Parquet files. |
| `S3_REGION` | `us-east-1` | S3 region identifier. |
| `S3_FORCE_PATH_STYLE` | `true` | Use path-style S3 URLs (`true` for SeaweedFS/MinIO, `false` for virtual-hosted AWS S3). |
| `AWS_ACCESS_KEY_ID` | `any` | Access key for S3 authentication. |
| `AWS_SECRET_ACCESS_KEY` | `any` | Secret key for S3 authentication. |

### Metadata Catalog Database
| Variable | Default | Description |
| :--- | :--- | :--- |
| `DB_DRIVER` | `sqlite` | Catalog database driver (`sqlite` or `postgres`). |
| `DB_DSN` | `data/rta.db` | SQLite file path or PostgreSQL connection string (credentials are redacted in logs). |

### Server Query Engine
| Variable | Default | Description |
| :--- | :--- | :--- |
| `QUERY_WORKERS` | `4` | Concurrent DuckDB query worker pool size. |
| `QUERY_QUEUE_CAPACITY` | `32` | Maximum queued queries before returning HTTP `429 Too Many Requests`. |
| `QUERY_TIMEOUT` | `30s` | Per-query execution timeout (`QUERY_TIMEOUT_SECONDS` integer override also supported). |
| `QUERY_MAX_SCAN_BYTES` | `2147483648` (2 GiB) | Maximum estimated scan bytes allowed by DuckLake metadata admission control. |
| `QUERY_MAX_RESULT_BYTES` | `52428800` (50 MiB) | Maximum serialized Arrow IPC or JSON response payload size. |
| `QUERY_CACHE_BYTES` | `67108864` (64 MiB) | In-memory LRU query result cache capacity. |
| `QUERY_CACHE_TTL` | `15s` | Default TTL for cached query results (`QUERY_CACHE_TTL_SECONDS` integer override also supported). |
| `MAX_QUERY_WINDOW_DAYS` | `14` | Maximum allowed query time range window in days. |

---

## Docker Compose Configuration

The unified deployment is defined in [`docker-compose.yml`](https://github.com/deepakdinesh1123/rta/blob/main/docker-compose.yml):

- **`seaweedfs`**: Local S3-compatible object storage with S3/Filer/Master ports bound to `127.0.0.1` only and authenticated admin credentials (no anonymous access).
- **`seaweedfs-init`**: One-shot idempotent bucket initializer that creates `rta-telemetry` before the backend starts.
- **`backend`**: Runs `rta-backend` as non-root `USER rta` with pre-installed DuckDB extensions, exposing `:8080` for OTLP ingestion and server query APIs.
- **`dashboard`**: Serves the compiled static React SPA via unprivileged Nginx on `:3000`.
- **`telemetrygen`** *(optional `telemetry` profile)*: On-demand synthetic OTLP workload generator.
