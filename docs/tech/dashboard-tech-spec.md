# Dashboard Technical Specification & Protocols

## 1. Executive Summary & Purpose

This document defines the concrete technical parameters, protocols, type definitions, and dependencies for the **RTA Web Dashboard (Phase 3)**.

While the high-level system workflows and UI design are documented in [08. Web Dashboard Architecture](../design/08-web-dashboard-architecture.md), this specification establishes:
1. Pinned frontend dependencies for **UW IDL Mosaic (`@uwdata/vgplot`)** and **Observable Plot**.
2. Web Worker communication protocols and Mosaic database connector configuration.
3. HTTP Range and CORS header requirements for S3/SeaweedFS.
4. Data interfaces matching the Arrow/Parquet schemas.
5. Declarative Chart Specification schema for user-constructed custom graphs.
6. Vite bundling and cross-origin isolation configuration.

---

## 2. Dependency Manifest & Pinned Versions

### `package.json` Dependencies

| Package | Version | Purpose |
| :--- | :--- | :--- |
| `react` | `^19.0.0` | UI component runtime |
| `react-dom` | `^19.0.0` | DOM reconciliation |
| `@duckdb/duckdb-wasm` | `^1.32.0` | Vectorized SQL engine in WebAssembly |
| `apache-arrow` | `^18.1.0` | In-memory Arrow table and IPC stream processing |
| `@uwdata/vgplot` | `^0.11.0` | Declarative grammar of graphics linked to DuckDB |
| `@uwdata/mosaic-core` | `^0.11.0` | Cross-filtering coordinator and query management |
| `@observablehq/plot` | `^0.6.16` | Visualization renderer for SVG and Canvas marks |
| `lucide-react` | `^0.475.0` | UI icons |
| `tailwindcss` | `^4.0.0` | Utility-first styling engine |
| `@tailwindcss/vite` | `^4.0.0` | Zero-config Tailwind CSS Vite plugin |
| `vite` | `^6.1.0` | ESM bundler and development server |
| `typescript` | `^5.7.3` | Strict static typing |

---

## 3. Package Structure & Directory Layout

```text
dashboard/
├── devenv.nix                     # Hermetic Node.js 22 & pnpm environment definition
├── package.json                   # Dependencies (@uwdata/vgplot, @duckdb/duckdb-wasm, etc.)
├── pnpm-lock.yaml                 # Pinned frontend lockfile
├── tsconfig.json                  # Strict TypeScript compiler options
├── tsconfig.node.json             # Vite config TypeScript options
├── vite.config.ts                 # Vite bundler, worker format, and COOP/COEP isolation headers
├── index.html                     # Root HTML shell
└── src/
    ├── main.tsx                   # React 19 application entry point
    ├── App.tsx                    # Top-level application shell with tabbed navigation
    ├── index.css                  # Tailwind CSS v4 styling rules
    ├── components/
    │   ├── common/                # Shared layout and UI widgets
    │   │   ├── Navigation.tsx     # Top navbar (service filter, time picker, tab switcher)
    │   │   ├── TimeRangePicker.tsx# Time window selector (Last 15m, 1h, 24h, custom)
    │   │   └── ServiceSelector.tsx# Dynamic service dropdown populated from DuckDB
    │   ├── traces/                # Traces workspace components
    │   │   ├── TracesExplorer.tsx # Master traces page container
    │   │   ├── TraceList.tsx      # Paginated/virtualized list of candidate traces
    │   │   ├── LatencyHistogram.tsx # Mosaic rectY histogram with drag-to-filter brush
    │   │   ├── TraceWaterfall.tsx # Gantt chart (Plot.barX) of parent-child spans
    │   │   └── SpanDrawer.tsx     # Side-sheet inspecting JSON attributes and timed events
    │   ├── metrics/               # Metrics workspace components
    │   │   ├── MetricsExplorer.tsx# Master metrics page container
    │   │   ├── MetricTimeSeries.tsx# Time-series line/area plots (Plot.line / Plot.area)
    │   │   └── MetricGrid.tsx     # Faceted grid of available metric names
    │   ├── builder/               # User-extensible graph builder
    │   │   ├── CustomBuilder.tsx  # Visual chart creator (mark, table, x/y channels)
    │   │   └── SpecEditor.tsx     # Declarative JSON/YAML spec editor and previewer
    │   └── sql/                   # Raw DuckDB console
    │       ├── SQLEditor.tsx      # Interactive query editor with syntax highlighting
    │       └── ResultsTable.tsx   # Virtualized tabular query result viewer
    ├── db/
    │   ├── mosaic.ts              # Mosaic Coordinator initialization & vgplot connector
    │   ├── duckdb.worker.ts       # Dedicated Web Worker hosting DuckDB-Wasm & HTTPFS
    │   └── queries.ts             # Parameterized SQL query builders for traces & metrics
    └── types/
        ├── telemetry.ts           # TraceSpanRow, MetricPointRow, and Attribute interfaces
        └── chartSpec.ts           # Declarative UserChartSpec schema for custom panels
```

---

## 4. Mosaic Coordinator & DuckDB-Wasm Integration

Mosaic uses a centralized `Coordinator` to synchronize user interactions across multiple visualizations. The coordinator is backed by a custom DuckDB-Wasm connector running in a Web Worker.

```mermaid
sequenceDiagram
    participant UI as Dashboard View (React)
    participant Coord as Mosaic Coordinator
    participant Worker as DuckDB-Wasm Web Worker
    participant S3 as S3 Storage (SeaweedFS)

    UI->>Coord: Register Plot Marks (barX, rectY)
    Coord->>Worker: Dispatch SQL Query
    Worker->>S3: GET /traces/*.parquet (HTTP Range bytes=X-Y)
    S3-->>Worker: Column Chunks
    Worker->>Worker: Vectorized SQL Filter/Aggregation
    Worker-->>Coord: Arrow RecordBatch (IPC Stream)
    Coord-->>UI: Rendered Plot Elements
```

### Connector Implementation

```typescript
import * as duckdb from '@duckdb/duckdb-wasm';
import { Coordinator } from '@uwdata/mosaic-core';
import { wasmConnector } from '@uwdata/vgplot';

export class RtaDuckDBConnector {
  private coordinator: Coordinator;
  private worker: Worker;

  constructor() {
    this.coordinator = new Coordinator();
    this.worker = new Worker(
      new URL('./duckdb.worker.ts', import.meta.url),
      { type: 'module' }
    );
  }

  async init(s3Endpoint: string, bucket: string): Promise<void> {
    // Initialize Web Worker and register S3 HTTPFS endpoints
    this.worker.postMessage({
      type: 'INIT',
      payload: { s3Endpoint, bucket, useSSL: false }
    });

    // Wire Mosaic Coordinator to the Worker's Arrow stream output
    this.coordinator.databaseConnector(wasmConnector({ worker: this.worker }));
  }

  getCoordinator(): Coordinator {
    return this.coordinator;
  }
}
```

---

## 5. HTTP Range & CORS Requirements

For DuckDB-Wasm to issue partial byte-range queries directly to S3 Parquet files without downloading full files, the storage server (SeaweedFS / MinIO / AWS S3) must satisfy these exact HTTP header policies:

### Storage Server (SeaweedFS / S3) Headers
```http
Access-Control-Allow-Origin: *
Access-Control-Allow-Methods: GET, HEAD, OPTIONS
Access-Control-Allow-Headers: Range, Content-Type, Authorization, x-amz-*
Access-Control-Expose-Headers: Content-Range, Content-Length, Accept-Ranges, ETag
Accept-Ranges: bytes
```

### Dashboard Dev Server Headers (Cross-Origin Isolation)
To unlock multi-threaded WebAssembly execution and `SharedArrayBuffer`, the Vite dev server must serve:
```http
Cross-Origin-Opener-Policy: same-origin
Cross-Origin-Embedder-Policy: require-corp
```

---

## 6. Declarative User Graph Schema (Extensibility)

To let users construct their own custom telemetry graphs without writing code, dashboard panels are defined using a declarative JSON/YAML specification that compiles directly to Mosaic `@uwdata/vgplot` marks:

```typescript
export interface UserChartSpec {
  id: string;
  title: string;
  description?: string;
  table: 'traces' | 'metrics';
  markType: 'barX' | 'barY' | 'line' | 'area' | 'rectY' | 'raster' | 'dot';
  channels: {
    x?: string;            // Column name or SQL expression (e.g. "duration_nano / 1e6")
    x1?: string;           // Start coordinate for intervals (e.g. "start_time_unix_nano")
    x2?: string;           // End coordinate for intervals (e.g. "end_time_unix_nano")
    y?: string;            // Column name or SQL aggregation (e.g. "count()", "avg(value_double)")
    fill?: string;         // Column name for categorical color coding (e.g. "service_name")
    stroke?: string;       // Column name for line colors
    opacity?: number;
  };
  binning?: {
    field: string;
    steps?: number;
  };
  filterSelection?: string; // Links to shared Mosaic cross-filter selection (e.g. "$brush")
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
  "table": "traces",
  "markType": "barX",
  "channels": {
    "x1": "start_time_unix_nano",
    "x2": "end_time_unix_nano",
    "y": "span_name",
    "fill": "service_name"
  },
  "options": {
    "grid": true,
    "xScale": "time"
  }
}
```

### Example: Latency Distribution Histogram Specification
```json
{
  "id": "latency-hist",
  "title": "Latency Distribution by Status",
  "table": "traces",
  "markType": "rectY",
  "channels": {
    "x": "duration_nano / 1000000",
    "y": "count()",
    "fill": "status_code"
  },
  "binning": {
    "field": "x",
    "steps": 40
  },
  "filterSelection": "$brush"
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

## 8. Vite Configuration (`vite.config.ts`)

```typescript
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 3000,
    headers: {
      'Cross-Origin-Opener-Policy': 'same-origin',
      'Cross-Origin-Embedder-Policy': 'require-corp',
    },
  },
  worker: {
    format: 'es',
  },
  optimizeDeps: {
    exclude: ['@duckdb/duckdb-wasm'],
  },
});
```
