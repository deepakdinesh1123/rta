package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	mathrand "math/rand"
	"net/http"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"
)

var (
	endpointFlag = flag.String("endpoint", "", "OTLP HTTP endpoint (default from OTLP_ENDPOINT or http://127.0.0.1:8080)")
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

func sendOTLP(ctx context.Context, client *http.Client, url string, data []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-protobuf")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

func main() {
	flag.Parse()

	endpoint := *endpointFlag
	if endpoint == "" {
		endpoint = os.Getenv("OTLP_ENDPOINT")
	}
	if endpoint == "" {
		endpoint = "http://127.0.0.1:8080"
	}
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		endpoint = "http://" + endpoint
	}
	endpoint = strings.TrimRight(endpoint, "/")

	fmt.Printf("=== RTA High-Fidelity Telemetry Generator ===\n")
	fmt.Printf("Target OTLP HTTP endpoint: %s\n", endpoint)
	fmt.Printf("Generating historical telemetry across the past 14 days with diurnal traffic & 5-10s incident...\n")

	httpClient := &http.Client{Timeout: 30 * time.Second}
	ctx := context.Background()

	now := time.Now()
	totalSpans := 0
	totalMetrics := 0
	totalLogs := 0

	// 14 days history: from 14 days ago down to today (day 0)
	for day := 14; day >= 0; day-- {
		hours := []int{3, 9, 14, 18, 22}
		isIncidentDay := (day == 3)

		for _, hr := range hours {
			isIncidentWindow := isIncidentDay && (hr == 14)
			windowTime := now.AddDate(0, 0, -day).Truncate(24 * time.Hour).Add(time.Duration(hr) * time.Hour)

			allServices := []ServiceConfig{
				{Name: "frontend-web", BaseLatencyMs: 4.2, LatencyJitter: 3.5, NormalError: 0.01, BaseCPU: 0.25, BaseMemMB: 512, BaseActiveReq: 45},
				{Name: "api-gateway", BaseLatencyMs: 3.1, LatencyJitter: 2.0, NormalError: 0.005, BaseCPU: 0.35, BaseMemMB: 384, BaseActiveReq: 60},
				{Name: "auth-service", BaseLatencyMs: 8.5, LatencyJitter: 4.0, NormalError: 0.02, BaseCPU: 0.20, BaseMemMB: 256, BaseActiveReq: 25},
				{Name: "order-processor", BaseLatencyMs: 14.0, LatencyJitter: 8.0, NormalError: 0.015, BaseCPU: 0.45, BaseMemMB: 768, BaseActiveReq: 40},
				{Name: "checkout-service", BaseLatencyMs: 18.0, LatencyJitter: 12.0, NormalError: 0.02, BaseCPU: 0.50, BaseMemMB: 896, BaseActiveReq: 35},
				{Name: "payment-gateway", BaseLatencyMs: 35.0, LatencyJitter: 20.0, NormalError: 0.01, BaseCPU: 0.30, BaseMemMB: 400, BaseActiveReq: 20},
				{Name: "inventory-service", BaseLatencyMs: 6.5, LatencyJitter: 3.0, NormalError: 0.005, BaseCPU: 0.18, BaseMemMB: 320, BaseActiveReq: 15},
				{Name: "notification-worker", BaseLatencyMs: 25.0, LatencyJitter: 15.0, NormalError: 0.03, BaseCPU: 0.15, BaseMemMB: 192, BaseActiveReq: 10},
			}

			// 1. Build and export traces batch
			traces := ptrace.NewTraces()
			logs := plog.NewLogs()

			for _, svc := range allServices {
				rs := traces.ResourceSpans().AppendEmpty()
				rs.Resource().Attributes().PutStr("service.name", svc.Name)
				rs.Resource().Attributes().PutStr("deployment.environment", "production")
				rs.Resource().Attributes().PutStr("host.name", "rta-node-"+svc.Name)

				rl := logs.ResourceLogs().AppendEmpty()
				rl.Resource().Attributes().PutStr("service.name", svc.Name)
				rl.Resource().Attributes().PutStr("deployment.environment", "production")

				ss := rs.ScopeSpans().AppendEmpty()
				ss.Scope().SetName("rta.telemetry.generator")
				ss.Scope().SetVersion("1.0.0")

				sl := rl.ScopeLogs().AppendEmpty()
				sl.Scope().SetName("rta.telemetry.generator")

				batchSize := 20 + mathrand.Intn(15)
				if isIncidentWindow && (svc.Name == "payment-gateway" || svc.Name == "checkout-service") {
					batchSize = 80 + mathrand.Intn(40)
				}

				for i := 0; i < batchSize; i++ {
					tid := randomTraceID()
					sid := randomSpanID()

					span := ss.Spans().AppendEmpty()
					span.SetTraceID(tid)
					span.SetSpanID(sid)
					span.SetName("Handle" + strings.Title(svc.Name))
					span.SetKind(ptrace.SpanKindServer)

					offsetMs := mathrand.Intn(50000)
					spanStart := windowTime.Add(time.Duration(offsetMs) * time.Millisecond)

					latencyMs := svc.BaseLatencyMs + (mathrand.Float64()-0.5)*svc.LatencyJitter*2
					if latencyMs < 0.5 {
						latencyMs = 0.5
					}

					isError := (mathrand.Float64() < svc.NormalError)
					errorMsg := ""

					if isIncidentWindow && (svc.Name == "payment-gateway" || svc.Name == "checkout-service") {
						latencyMs = 5000.0 + mathrand.Float64()*5000.0 // 5.0s - 10.0s huge latency!
						isError = (mathrand.Float64() < 0.85)          // 85% error rate!
						errorMsg = "gateway timeout: upstream payment processor failed to respond within 5000ms"
					}

					durationNano := int64(latencyMs * 1e6)
					span.SetStartTimestamp(pcommon.NewTimestampFromTime(spanStart))
					span.SetEndTimestamp(pcommon.NewTimestampFromTime(spanStart.Add(time.Duration(durationNano))))

					span.Attributes().PutStr("http.method", "POST")
					span.Attributes().PutStr("http.route", "/api/v1/"+svc.Name)
					span.Attributes().PutInt("http.status_code", 200)

					if isError {
						span.Status().SetCode(ptrace.StatusCodeError)
						if errorMsg == "" {
							errorMsg = "connection pool exhausted or internal error"
						}
						span.Status().SetMessage(errorMsg)
						span.Attributes().PutInt("http.status_code", 500)

						logRec := sl.LogRecords().AppendEmpty()
						logRec.SetTimestamp(pcommon.NewTimestampFromTime(spanStart.Add(time.Duration(durationNano))))
						logRec.SetObservedTimestamp(logRec.Timestamp())
						logRec.SetSeverityNumber(plog.SeverityNumberError)
						logRec.SetSeverityText("ERROR")
						logRec.SetTraceID(tid)
						logRec.SetSpanID(sid)
						logRec.Body().SetStr(fmt.Sprintf("[%s] Error processing request: %s", svc.Name, errorMsg))
						logRec.Attributes().PutStr("error.type", "DatabaseTimeout")
						logRec.Attributes().PutInt("error.code", 500)
					} else {
						span.Status().SetCode(ptrace.StatusCodeOk)

						if mathrand.Float64() < 0.15 {
							logRec := sl.LogRecords().AppendEmpty()
							logRec.SetTimestamp(pcommon.NewTimestampFromTime(spanStart))
							logRec.SetObservedTimestamp(logRec.Timestamp())
							logRec.SetSeverityNumber(plog.SeverityNumberInfo)
							logRec.SetSeverityText("INFO")
							logRec.SetTraceID(tid)
							logRec.SetSpanID(sid)
							logRec.Body().SetStr(fmt.Sprintf("[%s] Successfully executed %s in %.2fms", svc.Name, span.Name(), latencyMs))
						}
					}

					// Child Span
					childSpan := ss.Spans().AppendEmpty()
					childSpan.SetTraceID(tid)
					childSpan.SetSpanID(randomSpanID())
					childSpan.SetParentSpanID(sid)
					childSpan.SetName("DB " + svc.Name + ".query")
					childSpan.SetKind(ptrace.SpanKindClient)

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
			if pb, err := traceReq.MarshalProto(); err == nil {
				if err := sendOTLP(ctx, httpClient, endpoint+"/v1/traces", pb); err != nil {
					log.Printf("Warning: trace export failed: %v", err)
				}
			}
			totalSpans += traces.SpanCount()

			logReq := plogotlp.NewExportRequestFromLogs(logs)
			if pb, err := logReq.MarshalProto(); err == nil {
				if err := sendOTLP(ctx, httpClient, endpoint+"/v1/logs", pb); err != nil {
					log.Printf("Warning: log export failed: %v", err)
				}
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

				cpuVal := svc.BaseCPU + (mathrand.Float64()-0.5)*0.15
				memVal := svc.BaseMemMB + (mathrand.Float64()-0.5)*50.0
				activeReqs := svc.BaseActiveReq + mathrand.Intn(15) - 7

				if isIncidentWindow && (svc.Name == "payment-gateway" || svc.Name == "checkout-service") {
					cpuVal = 0.94 + mathrand.Float64()*0.05
					memVal *= 2.8
					activeReqs = 380 + mathrand.Intn(100)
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
			if pb, err := metricReq.MarshalProto(); err == nil {
				if err := sendOTLP(ctx, httpClient, endpoint+"/v1/metrics", pb); err != nil {
					log.Printf("Warning: metric export failed: %v", err)
				}
			}
			totalMetrics += metrics.DataPointCount()

			time.Sleep(5 * time.Millisecond)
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
