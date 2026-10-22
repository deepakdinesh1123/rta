# Collector Exporter Component Design

## Overview

The `parquetexporter` is implemented as a custom OpenTelemetry Collector exporter following the official OpenTelemetry Collector component specifications and builder (`ocb`) conventions.

It plugs into the OpenTelemetry pipeline as a consumer of `ptrace.Traces`.

---

## Component Identity & Registration

- **Type**: `parquet`
- **Stability Level**: Alpha / Beta
- **Signals**: Traces (`component.DataTypeTraces`) and Metrics (`component.DataTypeMetrics`)
- **Package Path**: `github.com/open-telemetry/opentelemetry-collector-contrib/exporter/parquetexporter` (or local module `rta/exporter/parquetexporter`)

### Factory Definition

```go
package parquetexporter

import (
    "context"
    "go.opentelemetry.io/collector/component"
    "go.opentelemetry.io/collector/consumer"
    "go.opentelemetry.io/collector/exporter"
    "go.opentelemetry.io/collector/exporter/exporterhelper"
)

var (
    Type = component.MustNewType("parquet")
)

func NewFactory() exporter.Factory {
    return exporter.NewFactory(
        Type,
        createDefaultConfig,
        exporter.WithTraces(createTracesExporter, component.StabilityLevelAlpha),
        exporter.WithMetrics(createMetricsExporter, component.StabilityLevelAlpha),
    )
}
```

---

## Component Lifecycle

```mermaid
sequenceDiagram
    participant Host as Collector Host
    participant Factory as Exporter Factory
    participant Exporter as ParquetExporter
    participant Spool as Spool Manager
    participant Worker as Background Rotation Worker

    Host->>Factory: CreateTracesExporter(ctx, set, cfg)
    Factory->>Exporter: newParquetExporter(cfg, logger)
    Host->>Exporter: Start(ctx, host)
    Exporter->>Spool: Initialize directories & verify permissions
    Exporter->>Spool: Run Startup Recovery & Reconciliation
    Exporter->>Worker: Launch worker goroutines (spool -> Parquet)
    Exporter-->>Host: Ready to accept traces

    loop Normal Operation
        Host->>Exporter: ConsumeTraces(ctx, traces)
        Exporter->>Spool: Write batch & fsync
        Spool-->>Exporter: Segment committed
        Exporter-->>Host: Ack (nil error)
    end

    Host->>Exporter: Shutdown(ctx)
    Exporter->>Exporter: Stop accepting incoming traces
    Exporter->>Spool: Close active spool segment
    Exporter->>Worker: Signal drain & wait with timeout
    Worker->>Spool: Flush in-flight Parquet files
    Exporter-->>Host: Shutdown complete
```

---

## Exporter Helper Integration

We utilize `go.opentelemetry.io/collector/exporter/exporterhelper` to standardize common exporter behaviors:

1. **Queueing & Retries**:
   - `exporterhelper.WithQueue`: Controls internal in-memory buffering and backpressure.
   - `exporterhelper.WithRetry`: Handles transient write or disk backpressure errors with exponential backoff.
   - `exporterhelper.WithTimeout`: Prevents indefinite hangs on slow I/O.
2. **Persistent Storage Extension Consideration**:
   - While the Collector provides `file_storage` extensions for queue persistence, the `parquetexporter` owns its crash-consistency boundary via its Spool/WAL. This guarantees that once `ConsumeTraces` returns, the trace is either in a durable spool segment or fully committed to Parquet, independent of external queue crash behavior.

```go
func createTracesExporter(
    ctx context.Context,
    set exporter.Settings,
    cfg component.Config,
) (exporter.Traces, error) {
    oCfg := cfg.(*Config)
    exp, err := newParquetExporter(oCfg, set.Logger)
    if err != nil {
        return nil, err
    }

    return exporterhelper.NewTracesExporter(
        ctx,
        set,
        cfg,
        exp.ConsumeTraces,
        exporterhelper.WithStart(exp.Start),
        exporterhelper.WithShutdown(exp.Shutdown),
        exporterhelper.WithCapabilities(consumer.Capabilities{MutatesData: false}),
        exporterhelper.WithTimeout(oCfg.TimeoutSettings),
        exporterhelper.WithRetry(oCfg.RetrySettings),
        exporterhelper.WithQueue(oCfg.QueueSettings),
    )
}

func createMetricsExporter(
    ctx context.Context,
    set exporter.Settings,
    cfg component.Config,
) (exporter.Metrics, error) {
    oCfg := cfg.(*Config)
    exp, err := newParquetExporter(oCfg, set.Logger)
    if err != nil {
        return nil, err
    }

    return exporterhelper.NewMetricsExporter(
        ctx,
        set,
        cfg,
        exp.ConsumeMetrics,
        exporterhelper.WithStart(exp.Start),
        exporterhelper.WithShutdown(exp.Shutdown),
        exporterhelper.WithCapabilities(consumer.Capabilities{MutatesData: false}),
        exporterhelper.WithTimeout(oCfg.TimeoutSettings),
        exporterhelper.WithRetry(oCfg.RetrySettings),
        exporterhelper.WithQueue(oCfg.QueueSettings),
    )
}
```

---

## Concurrency and Thread Safety

- **Multi-threaded Ingestion**: `ConsumeTraces` is invoked concurrently by multiple goroutines from upstream batch processors or OTLP receivers.
- **Mutex Isolation**: Spool segment appending is protected by a fine-grained mutex. In-memory conversion of `ptrace.Traces` to normalized trace records occurs *before* acquiring the write lock, minimizing critical section duration.
- **Worker Decoupling**: File rotation and columnar Arrow conversion operate on closed spool segments asynchronously, isolating compute/compression latency from incoming ingestion RPCs.

