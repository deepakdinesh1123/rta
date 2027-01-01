# Sending Telemetry

Sutra natively speaks **OTLP/HTTP** (Protobuf and JSON, with optional `gzip` compression) on port `8080`:

- **Traces:** `POST http://localhost:8080/v1/traces`
- **Metrics:** `POST http://localhost:8080/v1/metrics`
- **Logs:** `POST http://localhost:8080/v1/logs`

Any standard OpenTelemetry SDK works out of the box with just two environment variables:

```bash
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:8080
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_SERVICE_NAME=my-service
```

---

## SDK & Collector Examples

=== "Go"

    ```go
    package main

    import (
    	"context"
    	"log"

    	"go.opentelemetry.io/otel"
    	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
    	"go.opentelemetry.io/otel/sdk/resource"
    	sdktrace "go.opentelemetry.io/otel/sdk/trace"
    	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
    )

    func main() {
    	ctx := context.Background()

    	exp, err := otlptracehttp.New(ctx,
    		otlptracehttp.WithEndpoint("localhost:8080"),
    		otlptracehttp.WithInsecure(),
    	)
    	if err != nil {
    		log.Fatal(err)
    	}

    	tp := sdktrace.NewTracerProvider(
    		sdktrace.WithBatcher(exp),
    		sdktrace.WithResource(resource.NewWithAttributes(
    			semconv.SchemaURL,
    			semconv.ServiceName("checkout-api"),
    		)),
    	)
    	defer tp.Shutdown(ctx)
    	otel.SetTracerProvider(tp)

    	_, span := otel.Tracer("checkout-api").Start(ctx, "POST /checkout")
    	span.End()
    }
    ```

=== "Python"

    Install the OpenTelemetry SDK and auto-instrumentation:

    ```bash
    pip install opentelemetry-distro opentelemetry-exporter-otlp-proto-http
    opentelemetry-bootstrap -a install
    ```

    Run your application with `opentelemetry-instrument`:

    ```bash
    OTEL_SERVICE_NAME=billing-service \
    OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:8080 \
    OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf \
    opentelemetry-instrument python app.py
    ```

=== "Node.js"

    Install the Node SDK and OTLP/HTTP exporters:

    ```bash
    npm install @opentelemetry/sdk-node \
      @opentelemetry/auto-instrumentations-node \
      @opentelemetry/exporter-trace-otlp-proto \
      @opentelemetry/exporter-metrics-otlp-proto
    ```

    Run your app with environment variables:

    ```bash
    OTEL_SERVICE_NAME=web-api \
    OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:8080 \
    OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf \
    NODE_OPTIONS="--require @opentelemetry/auto-instrumentations-node/register" \
    node server.js
    ```

=== "OpenTelemetry Collector"

    Point an existing collector's `otlphttp` exporter at Sutra:

    ```yaml
    exporters:
      otlphttp/rta:
        endpoint: http://localhost:8080
        encoding: proto
        compression: gzip
        timeout: 30s

    processors:
      batch:
        timeout: 5s
        send_batch_size: 1024

    service:
      pipelines:
        traces:
          receivers: [otlp]
          processors: [batch]
          exporters: [otlphttp/rta]
        metrics:
          receivers: [otlp]
          processors: [batch]
          exporters: [otlphttp/rta]
        logs:
          receivers: [otlp]
          processors: [batch]
          exporters: [otlphttp/rta]
    ```

=== "cURL (JSON)"

    Send a quick test log record directly with `curl`:

    ```bash
    curl -X POST http://localhost:8080/v1/logs \
      -H "Content-Type: application/json" \
      -d '{
        "resourceLogs": [{
          "resource": {
            "attributes": [{"key": "service.name", "value": {"stringValue": "smoke-test"}}]
          },
          "scopeLogs": [{
            "logRecords": [{
              "timeUnixNano": "'"$(date +%s)000000000"'",
              "severityNumber": 9,
              "severityText": "INFO",
              "body": {"stringValue": "Hello from Sutra!"}
            }]
          }]
        }]
      }'
    ```

---

## Backpressure & Limits

Sutra protects itself under burst load with explicit HTTP status codes that standard OpenTelemetry SDKs and Collectors handle automatically:

| Status | Meaning | Client Behavior |
| :--- | :--- | :--- |
| `200 OK` | Batch written and committed to DuckLake/S3 | Done |
| `400 Bad Request` | Malformed Protobuf/JSON or invalid gzip | Do not retry |
| `413 Payload Too Large` | Exceeds `OTLP_MAX_BODY_BYTES` (32 MiB) or `OTLP_MAX_DECOMPRESSED_BYTES` (64 MiB) | Reduce batch size |
| `429 Too Many Requests` | Exceeds `INGEST_MAX_CONCURRENT` (includes `Retry-After` header) | Retry with backoff |
| `503 Service Unavailable` | Transient storage or catalog error (includes `Retry-After` header) | Retry with backoff |
