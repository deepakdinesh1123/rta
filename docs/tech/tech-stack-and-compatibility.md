# Tech Stack & Dependency Compatibility Matrix

## Core Technology Stack

| Technology | Role | Version Line | Notes |
| :--- | :--- | :--- | :--- |
| **Go** | Primary Language | `1.26+` | Modern standard library, context, iterators. |
| **Go Chi** | HTTP Router & Middleware | `v5.2+` | High-performance, lightweight, idiomatic HTTP router. |
| **OpenAPI / oapi-codegen** | API Contract & Code Generation | `v2.5+` | Contract-first API generation from `api/openapi.yaml`. |
| **pdata** | OpenTelemetry Data Model | `v1.26.0` | Standard `go.opentelemetry.io/collector/pdata` Protobuf and JSON deserialization. |
| **Apache Arrow Go** | In-Memory Columnar Engine | `github.com/apache/arrow-go/v18` | Use official v18 module; avoid deprecated `arrow/go/vXX` paths. |
| **Parquet Engine** | Columnar On-Disk Format | `apache-arrow-go/v18/parquet/pqarrow` | Native Arrow RecordBatch to Parquet file writer. |
| **DuckDB CLI** | Validation Engine | `v1.1.0+` | Direct verification of output `.parquet` files. |
| **go-duckdb** | Server Query & DuckLake Engine | `v2.4+` | Bounded in-process DuckDB executor over DuckLake catalog (`CGO_ENABLED=1`). |
| **Apache Arrow JS** | Frontend IPC Deserializer | `^19.0.0` | Decodes server Arrow IPC streams directly into zero-copy columnar tables. |
| **Observable Plot** | Dashboard Visualization Engine | `^0.6.16` | Declarative charting rendering Arrow columns directly. |
| **SeaweedFS** | Local S3 Emulation | `v3.80+` | Recommended local S3 test store; Apache-2.0, HTTP range request support. |
| **telemetrygen** | Synthetic Workload Generator | Custom `cmd/telemetrygen` | Streams realistic traces, metrics, and logs to `http://127.0.0.1:8080/v1/*`. |
| **devenv / Nix** | Hermetic Development Env | `devenv 2.3.1+` | Provisions Go, oapi-codegen, DuckDB, linters, and tools hermetically. |

---

## Pinned OpenTelemetry Dependencies

To prevent dependency version mismatches, all `go.opentelemetry.io/collector/pdata` dependencies remain pinned on the exact same release line:

```text
go.opentelemetry.io/collector/pdata v1.26.0
```

---

## Arrow Go (`arrow-go/v18`) Rationale & API Mapping

The project utilizes `github.com/apache/arrow-go/v18`:

- **Import Paths**:
  - `github.com/apache/arrow-go/v18/arrow` (Core types, Schema, Fields)
  - `github.com/apache/arrow-go/v18/arrow/array` (RecordBatch, Builders: StringBuilder, Int64Builder, Int32Builder)
  - `github.com/apache/arrow-go/v18/arrow/memory` (Go allocator: `memory.NewGoAllocator()`)
  - `github.com/apache/arrow-go/v18/parquet` (Compression codecs, writer properties)
  - `github.com/apache/arrow-go/v18/parquet/pqarrow` (Direct Arrow-to-Parquet writer)

### Compatibility Checks
- **Memory Allocation**: Must use `memory.NewGoAllocator()` for Arrow Go buffers.
- **DuckDB Compatibility**: Parquet files written by `pqarrow` with standard dictionary encoding and Snappy/ZSTD compression are natively readable by DuckDB 1.0+ and DuckLake.
- **CGO Enabled**: Build with `CGO_ENABLED=1` for in-process DuckDB / DuckLake integration (`go-duckdb/v2`).
- **Server-Only Querying**: S3 and Parquet remain private; queries run via `POST /api/v1/query` and the dashboard receives Arrow IPC streams.

---

## Development Environment (`devenv`)

The project uses `devenv` (built on Nix) to provide a reproducible local developer environment across macOS (ARM64/x86_64) and Linux.

### Key Tools Provided:
- `go`: Go compiler and toolchain.
- `oapi-codegen`: OpenAPI 3.1 Go code generator.
- `duckdb`: Command-line SQL client for Parquet inspection.
- `seaweedfs`: Fast local S3-compatible daemon (`weed server -s3`) for testing.
- `golangci-lint`: Static code analysis and style enforcement.
- `gopls`: Language server protocol for IDE integration.

### Quick Start with devenv tasks:
```bash
# List all workflow tasks
devenv tasks list

# Run linter and tests
devenv tasks run check:all

# Run documentation server with hot reloading
devenv tasks run docs:serve
```
