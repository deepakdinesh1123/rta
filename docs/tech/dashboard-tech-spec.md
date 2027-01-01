# Dashboard Technical Specification & Protocols

> [!NOTE]
> **Updated for Phase 6.** The dashboard is a thin client. It does not run DuckDB-Wasm, Mosaic, or any SQL, and it never reads Parquet or S3. All queries execute on the backend ([11. Server Query Service](../design/11-server-query-service.md)).

## 1. Executive Summary & Purpose

This document defines the concrete technical parameters, protocols, type definitions and dependencies for the **RTA Web Dashboard**.

The high-level design is in [08. Web Dashboard Architecture](../design/08-web-dashboard-architecture.md). This specification establishes:
1. Pinned frontend dependencies.
2. The `runQuery` protocol over `POST /api/v1/query` with Arrow IPC results.
3. The declarative chart specification for user-built panels.
4. Data interfaces matching the Arrow result schemas.
5. Vite configuration.

---

## 2. Dependency Manifest & Pinned Versions

| Package | Version | Purpose |
| :--- | :--- | :--- |
| `react` | `^19.0.0` | UI component runtime |
| `react-dom` | `^19.0.0` | DOM reconciliation |
| `apache-arrow` | `^18.1.0` | Decoding Arrow IPC streams from the query API |
| `@observablehq/plot` | `^0.6.16` | Visualization renderer for SVG and Canvas marks |
| `lucide-react` | `^0.475.0` | UI icons |
| `tailwindcss` | `^4.0.0` | Utility-first styling engine |
| `@tailwindcss/vite` | `^4.0.0` | Tailwind CSS Vite plugin |
| `vite` | `^6.1.0` | ESM bundler and development server |
| `typescript` | `^5.7.3` | Strict static typing |

**Removed:** `@duckdb/duckdb-wasm`, `@uwdata/vgplot`, `@uwdata/mosaic-core`.

---

## 3. Package Structure & Directory Layout

See section 5 of [08. Web Dashboard Architecture](../design/08-web-dashboard-architecture.md#5-dashboard-package-directory-layout). The only data-access module is `src/db/queryClient.ts`.

---

## 4. The `runQuery` Protocol

```typescript
// dashboard/src/db/queryClient.ts
import { tableFromIPC, Table } from 'apache-arrow';

export type QueryKind = string; // e.g. 'logs.search', 'traces.spans', 'metrics.series'
export type QueryParams = Record<string, unknown>;

export class QueryError extends Error {
  constructor(
    public status: number,
    public title: string,
    public detail?: string,
    public retryAfterSeconds?: number,
  ) { super(detail ?? title); }
}

export async function runQuery(
  kind: QueryKind,
  params: QueryParams,
  signal?: AbortSignal,
): Promise<Table> {
  const res = await fetch('/api/v1/query', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/vnd.apache.arrow.stream' },
    body: JSON.stringify({ kind, params }),
    signal,
  });
  if (!res.ok) {
    // application/problem+json (RFC 9457)
    const p = await res.json().catch(() => ({}));
    const retry = Number(res.headers.get('Retry-After')) || undefined;
    throw new QueryError(res.status, p.title ?? res.statusText, p.detail, retry);
  }
  return tableFromIPC(await res.arrayBuffer());
}
```

### Rules

- Components import `runQuery` only. They contain no SQL strings and no executor logic.
- `params` are typed per `kind`, generated from `api/openapi.yaml`. The backend binds them; the client never builds SQL.
- 64-bit columns (for example `timestamp_unix_nano`) arrive as Arrow `Int64` and decode to `bigint`. Convert explicitly when passing to charts that need `number`.
- Debounce continuous interactions (about 250 ms) and cancel superseded requests with the `AbortSignal`.
- On `429`/`503`, show a retry message using `retryAfterSeconds`. On `413`, tell the user to narrow the time range or add a service filter.

### Response headers

| Header | Meaning |
| :--- | :--- |
| `X-RTA-Snapshot` | Catalog snapshot the result was computed against |
| `X-RTA-Query-Id` | Correlation id for support and audit |
| `X-RTA-Cache` | `hit` or `miss` |
| `X-RTA-Scanned-Bytes` | Actual bytes scanned |

---

## 5. HTTP & CORS Requirements

- The dashboard talks only to the RTA backend (`/api/v1/*`). The S3 / SeaweedFS endpoint is **not** reachable from the browser, so no S3 CORS, `Range` header or `Accept-Ranges` configuration is needed.
- Use gzip or zstd `Content-Encoding` on query responses (negotiated through `Accept-Encoding`). Do **not** rely on Arrow IPC body compression, which `apache-arrow` for JS cannot decode.
- Cross-origin isolation headers (`COOP`/`COEP`) are no longer required, because there is no `SharedArrayBuffer` use.
- Restrict the backend's CORS `AllowedOrigins` to the dashboard origin for any real deployment (currently `*` for development).

---

## 6. Declarative User Graph Schema (Extensibility)

Custom panels are declared as JSON/YAML that name a backend query `kind` and map its **result columns** to Observable Plot marks. Specs contain no SQL expressions: filtering, aggregation and binning belong to the `kind` on the server.

```typescript
export interface UserChartSpec {
  id: string;
  title: string;
  description?: string;
  kind: string;                         // backend query kind, e.g. 'traces.latencyHistogram'
  params?: Record<string, unknown>;     // default params for the kind
  markType: 'barX' | 'barY' | 'line' | 'area' | 'rectY' | 'dot';
  channels: {
    x?: string;            // result column name
    x1?: string;           // interval start column (e.g. "start_time_unix_nano")
    x2?: string;           // interval end column (e.g. "end_time_unix_nano")
    y?: string;            // result column name
    fill?: string;         // categorical color column (e.g. "service_name")
    stroke?: string;       // line color column
    opacity?: number;
  };
  options?: {
    height?: number;
    width?: number;
    grid?: boolean;
    xScale?: 'linear' | 'log' | 'time';
    yScale?: 'linear' | 'log';
  };
}
```

### Example: Trace Waterfall Specification
```json
{
  "id": "trace-waterfall",
  "title": "Trace Span Execution Waterfall",
  "kind": "traces.spans",
  "markType": "barX",
  "channels": {
    "x1": "start_time_unix_nano",
    "x2": "end_time_unix_nano",
    "y": "span_name",
    "fill": "service_name"
  },
  "options": { "grid": true, "xScale": "time" }
}
```

### Example: Latency Distribution Histogram Specification
```json
{
  "id": "latency-hist",
  "title": "Latency Distribution by Status",
  "kind": "traces.latencyHistogram",
  "markType": "rectY",
  "channels": {
    "x1": "bucket_start_ms",
    "x2": "bucket_end_ms",
    "y": "count",
    "fill": "status_code"
  }
}
```

---

## 7. TypeScript Telemetry Interfaces

These interfaces match the Parquet Arrow schemas defined in [`parquet-schema-spec.md`](parquet-schema-spec.md) and [`metrics-parquet-schema-spec.md`](metrics-parquet-schema-spec.md).

### Traces Record Interface
```typescript
export interface TraceSpanRow {
  schema_version: number;
  trace_id: string;
  span_id: string;
  parent_span_id: string | null;
  service_name: string;
  span_name: string;
  start_time_unix_nano: bigint;
  end_time_unix_nano: bigint;
  duration_nano: bigint;
  span_kind: 'SERVER' | 'CLIENT' | 'PRODUCER' | 'CONSUMER' | 'INTERNAL' | 'UNSPECIFIED';
  status_code: 'OK' | 'ERROR' | 'UNSET';
  status_message: string | null;
  resource_attributes_json: string;
  span_attributes_json: string;
  events_json: string | null;
  links_json: string | null;
  scope_name: string | null;
  scope_version: string | null;
}
```

### Metrics Record Interface
```typescript
export interface MetricPointRow {
  schema_version: number;
  metric_name: string;
  metric_description: string | null;
  metric_unit: string | null;
  metric_type: 'GAUGE' | 'SUM' | 'HISTOGRAM' | 'EXP_HISTOGRAM' | 'SUMMARY';
  time_unix_nano: bigint;
  start_time_unix_nano: bigint | null;
  value_double: number | null;
  value_int: bigint | null;
  service_name: string;
  resource_attributes_json: string;
  metric_attributes_json: string;
  is_monotonic: boolean | null;
  aggregation_temporality: string | null;
  histogram_count: bigint | null;
  histogram_sum: number | null;
  histogram_min: number | null;
  histogram_max: number | null;
  histogram_bucket_counts_json: string | null;
  histogram_explicit_bounds_json: string | null;
  scope_name: string | null;
  scope_version: string | null;
}
```

---

---

## 8. Vite Configuration (`vite.config.ts`)

Vite only needs the React and Tailwind plugins and a dev proxy to the backend. No Web Worker format, WASM handling or cross-origin isolation headers are required.

```typescript
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
});
```
