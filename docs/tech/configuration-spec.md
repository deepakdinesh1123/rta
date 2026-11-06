# Configuration Specification

## Backend Service Configuration

The RTA backend service is configured via environment variables with safe development defaults.

```go
package config

import "time"

type Config struct {
    // Server
    Port         int           `env:"PORT" default:"8080"`
    ReadTimeout  time.Duration `env:"READ_TIMEOUT" default:"15s"`
    WriteTimeout time.Duration `env:"WRITE_TIMEOUT" default:"60s"`
    IdleTimeout  time.Duration `env:"IDLE_TIMEOUT" default:"120s"`

    // Telemetry Engine & Storage
    OutputDir   string `env:"OUTPUT_DIR" default:"output"`
    SpoolDir    string `env:"SPOOL_DIR" default:"spool"`
    Compression string `env:"PARQUET_COMPRESSION" default:"snappy"` // snappy, zstd, none

    // S3 Object Storage
    S3Endpoint       string `env:"S3_ENDPOINT" default:"http://127.0.0.1:8333"`
    S3Bucket         string `env:"S3_BUCKET" default:"rta-telemetry"`
    S3Region         string `env:"S3_REGION" default:"us-east-1"`
    S3ForcePathStyle bool   `env:"S3_FORCE_PATH_STYLE" default:"true"`
    S3AccessKey      string `env:"AWS_ACCESS_KEY_ID" default:""`
    S3SecretKey      string `env:"AWS_SECRET_ACCESS_KEY" default:""`

    // In-Memory Footer LRU Cache
    FooterCacheCapacity int `env:"FOOTER_CACHE_CAPACITY" default:"512"`
}
```

---

## Environment Variables Reference

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8080` | TCP port the HTTP backend listens on. |
| `READ_TIMEOUT` | `15s` | Maximum duration for reading the entire request (including headers & body). |
| `WRITE_TIMEOUT` | `60s` | Maximum duration before timing out writes of the response (supports streaming downloads). |
| `IDLE_TIMEOUT` | `120s` | Maximum amount of time to wait for the next request when keep-alives are enabled. |
| `OUTPUT_DIR` | `output` | Local staging and output root directory for Parquet files. |
| `SPOOL_DIR` | `spool` | Local directory for append-only durable write-ahead log segments. |
| `PARQUET_COMPRESSION` | `snappy` | Compression algorithm used when generating Parquet column chunks (`snappy`, `zstd`, `none`). |
| `S3_ENDPOINT` | `http://127.0.0.1:8333` | S3-compatible API endpoint (e.g., SeaweedFS, MinIO, or AWS S3). |
| `S3_BUCKET` | `rta-telemetry` | Destination bucket name in S3. |
| `S3_REGION` | `us-east-1` | S3 region identifier. |
| `S3_FORCE_PATH_STYLE`| `true` | Must be `true` for SeaweedFS, MinIO, or local emulation. |
| `AWS_ACCESS_KEY_ID` | `""` | Optional access key for authenticated S3 endpoints. |
| `AWS_SECRET_ACCESS_KEY`| `""` | Optional secret key for authenticated S3 endpoints. |
| `DB_DRIVER` | `sqlite` | Database catalog driver (`sqlite` or `postgres`). |
| `DB_DSN` | `data/rta.db` | Database file path or connection string. |
| `FOOTER_CACHE_CAPACITY`| `512` | Maximum number of Parquet file footers held in RAM LRU cache. |

---

## Docker Compose Configuration

The unified deployment is defined in `docker-compose.yml`:

```yaml
services:
  seaweedfs:
    image: chrislusf/seaweedfs:latest
    command: "server -s3 -dir=/data -s3.port=8333 -s3.config=/etc/seaweedfs/s3.json"
    ports:
      - "8333:8333" # S3 API
      - "8888:8888" # Filer UI & HTTP
      - "9333:9333" # Master
    volumes:
      - seaweed_data:/data

  backend:
    build:
      context: .
      dockerfile: backend/Dockerfile
    ports:
      - "8080:8080" # Backend API & Storage Proxy
    environment:
      - HOST=0.0.0.0
      - PORT=8080
      - DB_DRIVER=sqlite
      - DB_DSN=/data/rta.db
      - S3_ENDPOINT=http://seaweedfs:8333
      - S3_BUCKET=rta-telemetry
      - S3_REGION=us-east-1
      - S3_FORCE_PATH_STYLE=true
      - AWS_ACCESS_KEY_ID=any
      - AWS_SECRET_ACCESS_KEY=any
    volumes:
      - backend_data:/data
    depends_on:
      - seaweedfs

  dashboard:
    build:
      context: dashboard
      dockerfile: Dockerfile
    ports:
      - "3000:3000"
    depends_on:
      - backend
```
