# 08. Web Dashboard Architecture

> [!NOTE]
> **Updated for Phase 6.** The dashboard originally ran DuckDB-Wasm in the browser and read Parquet through the storage proxy. The dashboard is now a **thin client**: it sends typed query specs to `POST /api/v1/query` and renders the Apache Arrow results. There is no browser-side query engine, no Mosaic coordinator, and no direct access to Parquet or S3. See [11. Server Query Service](11-server-query-service.md).

## 1. Executive Summary & Design Goals

The **RTA Web Dashboard** is an interactive observability interface for OpenTelemetry traces, metrics and logs. All data access goes through the backend query service, which runs queries on native DuckDB over DuckLake and returns result tables.

### Core Architectural Goals

1. **Thin client.** The UI contains no SQL, no query engine and no routing logic. A single data-layer function, `runQuery(kind, params)`, returns an Arrow table.
2. **Raw data stays on the server.** Only result rows reach the browser. Tenancy, redaction and audit are enforced server-side (Phase 10).
3. **Arrow end to end.** Results arrive as Arrow IPC and feed Observable Plot column vectors directly, without converting rows into JavaScript objects.
4. **Small, bounded results.** Chart `kind`s return pre-aggregated, bucketed series. Large raw results are paginated or rejected by the server.
5. **User-extensible panels.** Charts are declarative specs (mark, x/y channels, data `kind`) so users can build custom panels without imperative code.

> [!NOTE]
> Concrete dependency manifests, the `runQuery` protocol and TypeScript interfaces are in [Dashboard Technical Specification & Protocols](../tech/dashboard-tech-spec.md).

---

## 2. Technical Stack Decisions

| Layer | Selected Technology | Rationale |
| :--- | :--- | :--- |
| **Build System & Bundler** | **Vite 6 (ESM)** | Fast HMR and simple bundling. Cross-origin isolation headers and Web Workers are no longer required. |
| **Language & Typing** | **TypeScript 5.x (strict)** | Types generated from `api/openapi.yaml` match backend result schemas. |
| **UI Framework** | **React 19 + Tailwind CSS v4** | Component structure, responsive dark-mode styling. |
| **Data Access** | **`fetch` + `apache-arrow`** | `POST /api/v1/query`, decode Arrow IPC streams. |
| **Visualization** | **Observable Plot** | Declarative marks for histograms, time series and Gantt waterfalls, reading Arrow vectors directly. |
| **Package Manager** | **`pnpm` via Nix (`devenv`)** | Deterministic package management pinned in `devenv.nix`. |

Removed: `@duckdb/duckdb-wasm`, `@uwdata/mosaic-core`, `@uwdata/vgplot`. (They were not used by components; the Wasm client and the unused Mosaic packages go away in Phase 6 step 6c.)

---

## 3. Data Flow

```mermaid
flowchart LR
    UI["Panel / Interaction"] --> RQ["runQuery(kind, params)"]
    RQ -->|"POST /api/v1/query"| API["Backend Query Service"]
    API -->|"Arrow IPC (result rows only)"| RQ
    RQ --> Table["Arrow Table"]
    Table --> Plot["Observable Plot marks"]
```

### Interactivity

Interactions (brush, zoom, click filter) update `params` (for example `timeRange` or `service`), which triggers a new `runQuery`.

- **Debounce** continuous interactions (about 250 ms).
- **Cancel** in-flight requests when params change (`AbortController`).
- The server **result cache** (keyed by catalog snapshot) absorbs repeated ranges, so re-brushing the same window is cheap.
- **Cross-filtering** is modeled as extra `params` on the relevant `kind` (for example a selected service filtering the log list). The server owns the SQL and access rules. There is no client-side SQL generation.

### Chart data shapes

| Chart | `kind` | Result shape |
| :--- | :--- | :--- |
| Latency distribution | `traces.latencyHistogram` | Bucket start, bucket end, count |
| Trace waterfall | `traces.spans` | Spans for one `trace_id` (point lookup, bloom-filter assisted) |
| Metric time series | `metrics.series` | Bucketed `(time, value, series)`, downsampled server-side |
| Service overview (RED) | `services.red` | One row per service |
| Log explorer | `logs.search` | Up to `limit` rows, whole-word (token index) or substring search |
| Severity breakdown | `logs.severityCounts` | One row per severity |

---

## 4. UI Layout & Features

1. **Traces Explorer.** Service selector, status pills, operation search; latency histogram with drag-to-filter; trace list with expandable Gantt waterfall and JSON attribute drawers.
2. **Metrics Explorer.** Multi-metric time-series with server-side downsampling for high-frequency series.
3. **Logs Explorer.** Severity filter, whole-word / substring toggle, trace correlation.
4. **Custom Graph Builder.** Users assemble panels from a `kind`, a mark and x/y channels, and save them as dashboard views.
5. **SQL Console (optional).** Disabled by default. When the backend enables the `sql.custom` kind, it runs on a read-only role with tenant and column policy applied server-side (see 11 §5.5).

---

## 5. Dashboard Package & Directory Layout

```text
dashboard/
├── devenv.nix                     # Hermetic Node.js 22 & pnpm environment
├── package.json                   # Dependencies (apache-arrow, @observablehq/plot, react, ...)
├── pnpm-lock.yaml
├── tsconfig.json
├── tsconfig.node.json
├── vite.config.ts                 # Vite bundler and dev proxy to the backend
├── index.html
└── src/
    ├── main.tsx
    ├── App.tsx                    # Application shell with tabbed navigation
    ├── index.css
    ├── components/
    │   ├── common/                # Navigation, time picker, service selector
    │   ├── traces/                # TracesExplorer, TraceList, LatencyHistogram, TraceWaterfall, SpanDrawer
    │   ├── metrics/               # MetricsExplorer, MetricTimeSeries
    │   ├── logs/                  # LogsExplorer
    │   ├── services/              # ServicesOverview
    │   ├── builder/               # CustomBuilder, spec editor
    │   └── sql/                   # Optional SQL console
    ├── db/
    │   └── queryClient.ts         # runQuery(kind, params): POST /api/v1/query, decode Arrow IPC
    └── types/
        ├── telemetry.ts           # Row types generated or derived from OpenAPI result schemas
        └── chartSpec.ts           # Declarative UserChartSpec schema for custom panels
```

`db/duckdb.worker.ts`, `db/mosaic.ts`, `db/sources.ts` and `db/queries.ts` (SQL builders) are removed once their panels move to `runQuery`; the SQL templates move to the backend query registry.
