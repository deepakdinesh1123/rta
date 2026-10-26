package main

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"math"
	mathrand "math/rand"
	"os"
	"time"

	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	endpointFlag = flag.String("endpoint", "", "OTLP gRPC endpoint (default from OTLP_ENDPOINT or 127.0.0.1:4317)")
)

func randomTraceID() pcommon.TraceID {
	var tid [16]byte
	rand.Read(tid[:])
	return pcommon.TraceID(tid)
}

func randomSpanID() pcommon.SpanID {
	var sid [8]byte
	rand.Read(sid[:])
	return pcommon.SpanID(sid)
}

type ServiceConfig struct {
	Name          string
	BaseLatencyMs float64
	LatencyJitter float64
	NormalError   float64
	BaseCPU       float64
	BaseMemMB     float64
	BaseActiveReq int
}

var allServices = []ServiceConfig{
	{Name: "frontend-web", BaseLatencyMs: 45.0, LatencyJitter: 25.0, NormalError: 0.005, BaseCPU: 0.35, BaseMemMB: 512, BaseActiveReq: 60},
	{Name: "auth-service", BaseLatencyMs: 12.0, LatencyJitter: 8.0, NormalError: 0.008, BaseCPU: 0.22, BaseMemMB: 256, BaseActiveReq: 35},
	{Name: "checkout-service", BaseLatencyMs: 140.0, LatencyJitter: 60.0, NormalError: 0.010, BaseCPU: 0.48, BaseMemMB: 768, BaseActiveReq: 50},
	{Name: "payment-gateway", BaseLatencyMs: 180.0, LatencyJitter: 80.0, NormalError: 0.015, BaseCPU: 0.38, BaseMemMB: 384, BaseActiveReq: 30},
	{Name: "inventory-api", BaseLatencyMs: 18.0, LatencyJitter: 10.0, NormalError: 0.005, BaseCPU: 0.28, BaseMemMB: 1024, BaseActiveReq: 40},
	{Name: "order-processor", BaseLatencyMs: 95.0, LatencyJitter: 35.0, NormalError: 0.005, BaseCPU: 0.62, BaseMemMB: 1536, BaseActiveReq: 65},
	{Name: "shipping-service", BaseLatencyMs: 30.0, LatencyJitter: 15.0, NormalError: 0.002, BaseCPU: 0.18, BaseMemMB: 320, BaseActiveReq: 25},
	{Name: "recommendation-engine", BaseLatencyMs: 380.0, LatencyJitter: 140.0, NormalError: 0.005, BaseCPU: 0.82, BaseMemMB: 3072, BaseActiveReq: 85},
}

func main() {
	flag.Parse()

	endpoint := *endpointFlag
	if endpoint == "" {
		endpoint = os.Getenv("OTLP_ENDPOINT")
	}
	if endpoint == "" {
		endpoint = "127.0.0.1:4317"
	}

	fmt.Printf("=== RTA High-Fidelity Telemetry Generator ===\n")
	fmt.Printf("Target OTLP gRPC endpoint: %s\n", endpoint)
	fmt.Printf("Generating historical telemetry across the past 14 days with diurnal traffic & 5-10s incident...\n")

	conn, err := grpc.Dial(endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect to %s: %v", endpoint, err)
	}
	defer conn.Close()

	traceClient := ptraceotlp.NewGRPCClient(conn)
	metricClient := pmetricotlp.NewGRPCClient(conn)
	logClient := plogotlp.NewGRPCClient(conn)
	ctx := context.Background()

	now := time.Now()
	totalSpans := 0
	totalMetrics := 0
	totalLogs := 0

	// 14 days history: from 14 days ago down to today (day 0)
	for day := 14; day >= 0; day-- {
		// Hours throughout the day: 03:00 (night low), 09:30 (morning rush), 14:15 (afternoon peak), 18:00 (evening), 22:30 (late evening)
		hours := []int{3, 9, 14, 18, 22}

		// Day 3 at 14:00 is our major incident outage!
		isIncidentDay := (day == 3)

		for _, hr := range hours {
			isIncidentWindow := isIncidentDay && (hr == 14)
			windowTime := now.AddDate(0, 0, -day).Truncate(24 * time.Hour).Add(time.Duration(hr)*time.Hour + 15*time.Minute)

			// Determine load factor: peak hours (9, 14, 18) have higher trace volume
			loadFactor := 15
			if hr == 14 || hr == 9 {
				loadFactor = 30
			}

			// 1. Build and export traces & logs batch
			traces := ptrace.NewTraces()
			logs := plog.NewLogs()
			for _, svc := range allServices {
				rs := traces.ResourceSpans().AppendEmpty()
				rs.Resource().Attributes().PutStr("service.name", svc.Name)
				rs.Resource().Attributes().PutStr("deployment.environment", "production")

				ss := rs.ScopeSpans().AppendEmpty()
				ss.Scope().SetName("rta.telemetry.pipeline")
				ss.Scope().SetVersion("2.0.0")

				rl := logs.ResourceLogs().AppendEmpty()
				rl.Resource().Attributes().PutStr("service.name", svc.Name)
				rl.Resource().Attributes().PutStr("deployment.environment", "production")

				sl := rl.ScopeLogs().AppendEmpty()
				sl.Scope().SetName("rta.telemetry.logger")
				sl.Scope().SetVersion("2.0.0")

				for i := 0; i < loadFactor; i++ {
					traceID := randomTraceID()
					rootSpanID := randomSpanID()

					// Check if this span is during the 5-10 second latency incident!
					var durationNano int64
					isError := false
					var errorMsg string
					var httpStatus int64 = 200

					if isIncidentWindow && (svc.Name == "payment-gateway" || svc.Name == "checkout-service" || svc.Name == "frontend-web") {
						// CRITICAL INCIDENT: 5.0 to 9.8 seconds latency!
						latencySec := 5.2 + mathrand.Float64()*4.6 // 5.2s - 9.8s
						durationNano = int64(latencySec * 1_000_000_000)

						// 40% error rate during outage
						if mathrand.Float64() < 0.40 {
							isError = true
							httpStatus = 504
							errorMsg = fmt.Sprintf("Upstream gateway timeout after %.2fs", latencySec)
						}
					} else {
						// Normal healthy execution
						durationMs := svc.BaseLatencyMs + (mathrand.Float64()-0.5)*svc.LatencyJitter
						if durationMs < 2.0 {
							durationMs = 2.0
						}
						durationNano = int64(durationMs * 1_000_000)

						if mathrand.Float64() < svc.NormalError {
							isError = true
							httpStatus = 500
							errorMsg = "Internal processing error: transient failure"
						}
					}

					spanStart := windowTime.Add(time.Duration(i*3) * time.Second)
					spanEnd := spanStart.Add(time.Duration(durationNano))

					// Root Span
					span := ss.Spans().AppendEmpty()
					span.SetTraceID(traceID)
					span.SetSpanID(rootSpanID)
					span.SetName(fmt.Sprintf("%s.handleRequest", svc.Name))
					span.SetKind(ptrace.SpanKindServer)
					span.SetStartTimestamp(pcommon.NewTimestampFromTime(spanStart))
					span.SetEndTimestamp(pcommon.NewTimestampFromTime(spanEnd))
					span.Attributes().PutStr("http.method", "POST")
					span.Attributes().PutStr("http.route", fmt.Sprintf("/api/v1/%s", svc.Name))
					span.Attributes().PutInt("http.status_code", httpStatus)

					if isError {
						span.Status().SetCode(ptrace.StatusCodeError)
						span.Status().SetMessage(errorMsg)
					} else {
						span.Status().SetCode(ptrace.StatusCodeOk)
					}

					// Correlated Log Record:
					lr := sl.LogRecords().AppendEmpty()
					lr.SetTimestamp(pcommon.NewTimestampFromTime(spanStart))
					lr.SetObservedTimestamp(pcommon.NewTimestampFromTime(spanStart))
					lr.SetTraceID(traceID)
					lr.SetSpanID(rootSpanID)
					lr.Attributes().PutStr("http.route", fmt.Sprintf("/api/v1/%s", svc.Name))
					lr.Attributes().PutStr("http.method", "POST")
					lr.Attributes().PutInt("http.status_code", httpStatus)

					if isError {
						lr.SetSeverityNumber(plog.SeverityNumberError)
						lr.SetSeverityText("ERROR")
						m := lr.Body().SetEmptyMap()
						m.PutStr("error_message", errorMsg)
						m.PutStr("service", svc.Name)
						m.PutDouble("latency_sec", math.Round((float64(durationNano)/1e9)*100)/100)
						m.PutInt("http_status", httpStatus)

						// Extra Warn log during incident
						lrWarn := sl.LogRecords().AppendEmpty()
						lrWarn.SetTimestamp(pcommon.NewTimestampFromTime(spanStart.Add(500 * time.Millisecond)))
						lrWarn.SetObservedTimestamp(pcommon.NewTimestampFromTime(spanStart.Add(500 * time.Millisecond)))
						lrWarn.SetTraceID(traceID)
						lrWarn.SetSpanID(rootSpanID)
						lrWarn.SetSeverityNumber(plog.SeverityNumberWarn)
						lrWarn.SetSeverityText("WARN")
						lrWarn.Body().SetStr(fmt.Sprintf("Degraded downstream latency detected for %s (took >500ms)", svc.Name))
					} else {
						lr.SetSeverityNumber(plog.SeverityNumberInfo)
						lr.SetSeverityText("INFO")
						lr.Body().SetStr(fmt.Sprintf("HTTP POST /api/v1/%s completed with %d in %.2fms", svc.Name, httpStatus, float64(durationNano)/1e6))
					}

					// Add child span for multi-tier tracing
					childSpan := ss.Spans().AppendEmpty()
					childSpan.SetTraceID(traceID)
					childSpan.SetSpanID(randomSpanID())
					childSpan.SetParentSpanID(rootSpanID)
					childSpan.SetName(fmt.Sprintf("%s.executeOperation", svc.Name))
					childSpan.SetKind(ptrace.SpanKindInternal)
					childSpanStart := spanStart.Add(time.Millisecond * 3)
					childDurationNano := int64(float64(durationNano) * 0.75)
					childSpan.SetStartTimestamp(pcommon.NewTimestampFromTime(childSpanStart))
					childSpan.SetEndTimestamp(pcommon.NewTimestampFromTime(childSpanStart.Add(time.Duration(childDurationNano))))
					childSpan.Attributes().PutStr("component", "core-engine")
					if isError {
						childSpan.Status().SetCode(ptrace.StatusCodeError)
						childSpan.Status().SetMessage(errorMsg)
					} else {
						childSpan.Status().SetCode(ptrace.StatusCodeOk)
					}
				}
			}

			traceReq := ptraceotlp.NewExportRequestFromTraces(traces)
			if _, err := traceClient.Export(ctx, traceReq); err != nil {
				log.Printf("Warning: trace export failed: %v", err)
			}
			totalSpans += traces.SpanCount()

			logReq := plogotlp.NewExportRequestFromLogs(logs)
			if _, err := logClient.Export(ctx, logReq); err != nil {
				log.Printf("Warning: log export failed: %v", err)
			}
			totalLogs += logs.LogRecordCount()

			// 2. Build and export metrics batch
			metrics := pmetric.NewMetrics()
			for _, svc := range allServices {
				rm := metrics.ResourceMetrics().AppendEmpty()
				rm.Resource().Attributes().PutStr("service.name", svc.Name)
				rm.Resource().Attributes().PutStr("deployment.environment", "production")

				sm := rm.ScopeMetrics().AppendEmpty()
				sm.Scope().SetName("rta.telemetry.metrics")

				ts := pcommon.NewTimestampFromTime(windowTime)

				// Calculate CPU & Mem based on incident or normal load
				cpuVal := svc.BaseCPU + (mathrand.Float64()-0.5)*0.15
				memVal := svc.BaseMemMB + (mathrand.Float64()-0.5)*50.0
				activeReqs := svc.BaseActiveReq + mathrand.Intn(15) - 7

				if isIncidentWindow && (svc.Name == "payment-gateway" || svc.Name == "checkout-service") {
					cpuVal = 0.94 + mathrand.Float64()*0.05 // 94% - 99% CPU spike during incident!
					memVal *= 2.8                           // Memory leak / ballooning during incident!
					activeReqs = 380 + mathrand.Intn(100)   // Connection backlog during incident!
				}

				// CPU Utilization (Gauge)
				mCPU := sm.Metrics().AppendEmpty()
				mCPU.SetName("system.cpu.utilization")
				mCPU.SetUnit("1")
				dpCPU := mCPU.SetEmptyGauge().DataPoints().AppendEmpty()
				dpCPU.SetDoubleValue(math.Min(1.0, math.Max(0.05, cpuVal)))
				dpCPU.SetTimestamp(ts)

				// Memory Usage (Gauge)
				mMem := sm.Metrics().AppendEmpty()
				mMem.SetName("system.memory.usage")
				mMem.SetUnit("MB")
				dpMem := mMem.SetEmptyGauge().DataPoints().AppendEmpty()
				dpMem.SetDoubleValue(math.Max(128.0, memVal))
				dpMem.SetTimestamp(ts)

				// Active Requests (Gauge)
				mReq := sm.Metrics().AppendEmpty()
				mReq.SetName("http.server.active_requests")
				mReq.SetUnit("{requests}")
				dpReq := mReq.SetEmptyGauge().DataPoints().AppendEmpty()
				dpReq.SetIntValue(int64(activeReqs))
				dpReq.SetTimestamp(ts)

				// DB Active Connections (Gauge)
				mDB := sm.Metrics().AppendEmpty()
				mDB.SetName("db.client.connections.active")
				mDB.SetUnit("{connections}")
				dpDB := mDB.SetEmptyGauge().DataPoints().AppendEmpty()
				dpDB.SetIntValue(int64(5 + mathrand.Intn(20)))
				dpDB.SetTimestamp(ts)

				// Go Goroutines (Gauge)
				mGR := sm.Metrics().AppendEmpty()
				mGR.SetName("process.runtime.go.goroutines")
				mGR.SetUnit("{goroutines}")
				dpGR := mGR.SetEmptyGauge().DataPoints().AppendEmpty()
				dpGR.SetIntValue(int64(45 + mathrand.Intn(250)))
				dpGR.SetTimestamp(ts)

				// Request Counter (Sum)
				mSum := sm.Metrics().AppendEmpty()
				mSum.SetName("http.server.requests")
				mSum.SetUnit("{requests}")
				dpSum := mSum.SetEmptySum().DataPoints().AppendEmpty()
				dpSum.SetIntValue(int64(1000 + (14-day)*500 + hr*50))
				dpSum.SetTimestamp(ts)
			}

			metricReq := pmetricotlp.NewExportRequestFromMetrics(metrics)
			if _, err := metricClient.Export(ctx, metricReq); err != nil {
				log.Printf("Warning: metric export failed: %v", err)
			}
			totalMetrics += metrics.DataPointCount()

			time.Sleep(10 * time.Millisecond)
		}

		if day%2 == 0 {
			incidentTag := ""
			if isIncidentDay {
				incidentTag = " <-- [INJECTED 5-10s OUTAGE INCIDENT]"
			}
			fmt.Printf("  Ingested Day %2d ago (%s)%s\n", day, now.AddDate(0, 0, -day).Format("2006-01-02"), incidentTag)
		}
	}

	fmt.Printf("=== Finished Ingestion ===\n")
	fmt.Printf("Successfully generated %d spans, %d metric points, and %d log records across 14 days and 8 microservices!\n", totalSpans, totalMetrics, totalLogs)
}

