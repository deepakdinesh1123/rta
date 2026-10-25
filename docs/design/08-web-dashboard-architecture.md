# 08. Web Dashboard Architecture

## 1. Executive Summary & Design Goals

The **RTA Web Dashboard** provides an interactive, client-side observability interface for visualizing OpenTelemetry traces and metrics. 

Unlike traditional observability systems that require heavy database clusters (e.g., ClickHouse, Elasticsearch, or Cassandra), RTA leverages **DuckDB-Wasm** in the user's browser connected to **UW IDL Mosaic (`@uwdata/vgplot`)** and **Observable Plot**. This enables declarative, zero-copy analytical visualizations directly from Parquet files hosted on S3-compatible object storage (SeaweedFS, MinIO, AWS S3) via HTTP Range requests.

> [!NOTE]
> For concrete dependency manifests, Mosaic Coordinator protocols, TypeScript interfaces, and Vite configuration, consult the companion technical specification: [Dashboard Technical Specification & Protocols](../tech/dashboard-tech-spec.md).

### Core Architectural Goals:
1. **Zero-Copy Arrow Rendering**: Directly feed DuckDB-Wasm Apache Arrow RecordBatches into the visualization layer without converting records into intermediate JavaScript objects.
2. **Coordinated Cross-Filtering**: User interactions on one chart (e.g. brushing a latency histogram) automatically generate SQL queries through the Mosaic Coordinator to update all linked views (waterfalls, metric rollups, tables).
3. **User-Extensible Custom Graphs**: Because visualizations are built on a declarative grammar of graphics, users can construct their own custom dashboard panels via simple JSON/YAML specifications without writing imperative code.
4. **Decoupled Architecture**: Maintain a clean boundary between the S3 storage tier, the DuckDB-Wasm analytical engine, and the declarative frontend presentation layer.

---

## 2. Technical Stack Decisions

| Layer | Selected Technology | Rationale & Trade-offs |
| :--- | :--- | :--- |
| **Build System & Bundler** | **Vite 6 (ESM)** | Instant Hot Module Replacement (HMR), first-class Web Worker bundling (`?worker`), top-level `await` support, and seamless WebAssembly integration. |
| **Language & Typing** | **TypeScript 5.x (Strict)** | End-to-end type safety matching Parquet schemas (`TraceRecord`, `MetricRecord`, `ArrowTable`). |
| **UI Framework** | **React 19 + Tailwind CSS v4** | Component structure, responsive dark-mode styling, accessible layout primitives. |
| **Analytical Query Engine** | **`@duckdb/duckdb-wasm` (v1.32+)** | In-browser vectorized SQL execution against S3 Parquet files via HTTP Range requests. |
| **Visualization & Cross-Filtering** | **UW IDL Mosaic (`@uwdata/vgplot`) + Observable Plot** | Native Apache Arrow ingestion, coordinated SQL cross-filtering, declarative grammar of graphics for histograms, time series, and Gantt waterfalls. |
| **Package Manager** | **`pnpm` via Nix (`devenv`)** | Fast, deterministic package management pinned hermetically inside `devenv.nix`. |

---

## 3. Visualization Architecture: UW IDL Mosaic & Observable Plot

Instead of using imperative charting libraries (like Apache ECharts or Chart.js) that require transforming Arrow data into heavy JavaScript object arrays, RTA uses **UW IDL Mosaic** co-developed with DuckDB Labs.

```mermaid
flowchart TD
    User["User Interaction\n(Brush / Zoom / Click Filter)"] --> Coordinator["Mosaic Coordinator\n(@uwdata/vgplot)"]
    Coordinator -->|1. Generate Parameterized SQL| DuckDB["DuckDB-Wasm\n(Web Worker)"]
    DuckDB -->|2. S3 HTTP Range Requests| S3Storage["S3 Parquet Files\n(SeaweedFS / AWS S3)"]
    S3Storage -->|3. Column Bytes| DuckDB
    DuckDB -->|4. Zero-Copy Arrow IPC Table| Coordinator
    Coordinator -->|5. Declarative Mark Updates| Views["Linked Visualizations"]

    subgraph Views["Dashboard Views (Observable Plot Marks)"]
        Hist["Latency Distribution\n(Plot.rectY / binX)"]
        Waterfall["Trace Waterfall Gantt\n(Plot.barX: x1=start, x2=end)"]
        Metrics["Time-Series Rollups\n(Plot.line / Plot.area)"]
        Heatmap["Span Density Heatmap\n(Plot.raster)"]
    end
```

### Why Mosaic & Observable Plot Fit Telemetry Workflows:

1. **Native Arrow Columnar Processing**:
   DuckDB-Wasm query results arrive as binary Arrow RecordBatches. Observable Plot accesses Arrow column vectors directly (`table.getChild('duration_nano')`), avoiding CPU-intensive object-mapping loops.
2. **Built-in Gantt / Trace Waterfall**:
   Observable Plot natively provides interval marks (`Plot.barX`) with explicit start (`x1`) and end (`x2`) coordinates, rendering distributed trace waterfalls with parent-child hierarchies in concise, declarative code:
   ```javascript
   vg.plot(
     vg.barX(vg.from("spans"), {
       x1: "start_time_unix_nano",
       x2: "end_time_unix_nano",
       y: "span_name",
       fill: "service_name"
     })
   )
   ```
3. **Automatic Linked Cross-Filtering**:
   The Mosaic `Coordinator` links multiple plots to a shared query selection. When an engineer brushes over a spike in the latency histogram, Mosaic immediately updates the trace waterfall and active error logs without custom state glue.

---

## 4. User-Extensible Dashboard Panels

A major requirement for modern observability dashboards is allowing users to create their own charts and custom metrics without modifying application source code.

Because Observable Plot is a **declarative grammar of graphics**, any panel can be described as a JSON specification:

```json
{
  "title": "P99 Latency by Endpoint",
  "table": "traces",
  "mark": "barX",
  "x": "quantile_cont(duration_nano, 0.99) / 1000000",
  "y": "span_name",
  "fill": "service_name",
  "filter": "$timeFilter",
  "sortBy": "-x"
}
```

RTA will include a **Custom Graph Builder UI** where users select:
1. **Target Telemetry**: `traces` or `metrics`
2. **Mark Type**: `line`, `area`, `barX`, `rectY` (histogram), `raster` (heatmap), or `table`
3. **Channels**: X-axis, Y-axis, Color/Fill, Grouping
4. **Aggregations**: `count()`, `avg()`, `sum()`, `quantile(0.95)`, `quantile(0.99)`

Mosaic compiles this JSON specification directly into DuckDB SQL queries and Observable Plot marks at runtime.

---

## 5. Dashboard UI Layout & Workspaces

```text
┌────────────────────────────────────────────────────────────────────────┐
│  [RTA Observability]  Service: [order-service ▼]   Time: [Last 1h ▼]   │
├────────────────────────────────────────────────────────────────────────┤
│  [Traces Explorer]   [Metrics Explorer]   [Custom Builder]   [SQL]     │
├────────────────────────────────────────────────────────────────────────┤
│  ┌──────────────────────────────────────────────────────────────────┐  │
│  │ Latency Distribution Histogram (Brush selection filters below)   │  │
│  └──────────────────────────────────────────────────────────────────┘  │
│  ┌─────────────────────────────────┐ ┌──────────────────────────────┐  │
│  │ Filtered Traces                 │ │ Trace Waterfall View (Gantt) │  │
│  │ - 4bf92... (POST /checkout)     │ │ ─── auth-service (15ms)      │  │
│  │ - 8ce31... (GET /inventory)     │ │   └── db.query (10ms)        │  │
│  │ - 1f0a2... (ERROR 500)          │ │ ─── payment-service (120ms)  │  │
│  └─────────────────────────────────┘ └──────────────────────────────┘  │
└────────────────────────────────────────────────────────────────────────┘
```

1. **Traces Explorer**:
   - Filter bar: Service selector, HTTP status code pills, operation name search.
   - Latency distribution histogram with interactive drag-to-filter brush.
   - Trace list paired with the expandable Gantt waterfall and formatted JSON attribute drawers.
2. **Metrics Explorer**:
   - Multi-metric time-series rollups powered by Mosaic + Plot line/area marks.
   - Dynamic downsampling (M4 algorithm in DuckDB) for smooth exploration of high-frequency series.
3. **Custom Graph Builder**:
   - Visual chart builder allowing users to design custom telemetry panels and save them as reusable dashboard views.
4. **Raw SQL Console**:
   - Full SQL query editor with auto-completion and tabular results.

---

## 6. Dashboard Package & Directory Layout

The `dashboard/` directory contains the complete single-page application (SPA), structured as follows:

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

