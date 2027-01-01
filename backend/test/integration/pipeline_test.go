package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/app"
	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"
	"go.uber.org/zap"
)

// TestEndToEndPipeline exercises the complete data pipeline over real HTTP transports:
// OTLP Ingestion -> SQLite Catalog -> Parquet Generator -> S3 & Storage Proxy -> Query Manifest
func TestEndToEndPipeline(t *testing.T) {
	s3Server := startSeaweedFS(t)

	tempDir := t.TempDir()
	spoolDir := filepath.Join(tempDir, "spool")
	outputDir := filepath.Join(tempDir, "output")
	dbPath := filepath.Join(tempDir, "catalog.db")

	cfg := &config.Config{
		Host:        "127.0.0.1",
		Port:        0,
		SpoolDir:    spoolDir,
		OutputDir:   outputDir,
		Compression: "snappy",
	}
	cfg.S3.Endpoint = s3Server.URL
	cfg.S3.Bucket = "rta-telemetry"
	cfg.S3.Region = "us-east-1"
	cfg.S3.ForcePathStyle = true
	cfg.S3.AccessKeyID = "any"
	cfg.S3.SecretAccessKey = "any"
	cfg.DB.Driver = "sqlite"
	cfg.DB.DSN = dbPath

	logger := zap.NewNop()
	application, err := app.New(t.Context(), cfg, logger)
	require.NoError(t, err)
	defer func() { _ = application.Close() }()

	// Start real network listener
	ts := httptest.NewServer(application.Router())
	defer ts.Close()
	client := ts.Client()

	// 2. Test Health Endpoint
	resp, err := client.Get(ts.URL + "/api/v1/health")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var health api.HealthResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&health))
	_ = resp.Body.Close()
	assert.Equal(t, "healthy", health.Status)
	assert.Equal(t, "1.0.0", health.Version)

	// 3. Ingest Traces via OTLP Protobuf (/v1/traces)
	tracesReq := buildSampleTraces("order-service", 5)
	tracesBytes, err := tracesReq.MarshalProto()
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/traces", bytes.NewReader(tracesBytes))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-protobuf")
	resp, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	// 4. Ingest Metrics via OTLP Protobuf (/v1/metrics)
	metricsReq := buildSampleMetrics("inventory-worker", 10)
	metricsBytes, err := metricsReq.MarshalProto()
	require.NoError(t, err)

	req, err = http.NewRequest(http.MethodPost, ts.URL+"/v1/metrics", bytes.NewReader(metricsBytes))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-protobuf")
	resp, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	// 5. Ingest Logs via OTLP Protobuf (/v1/logs)
	logsReq := buildSampleLogs("auth-gateway", 8)
	logsBytes, err := logsReq.MarshalProto()
	require.NoError(t, err)

	req, err = http.NewRequest(http.MethodPost, ts.URL+"/v1/logs", bytes.NewReader(logsBytes))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-protobuf")
	resp, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	// 6. Verify Services Endpoint dynamically queried from SQLite
	resp, err = client.Get(ts.URL + "/api/v1/services")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var servicesResp api.ServicesResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&servicesResp))
	_ = resp.Body.Close()
	assert.ElementsMatch(t, []string{"auth-gateway", "inventory-worker", "order-service"}, servicesResp.Services)

	// 7. Verify local staged Parquet files were cleaned up after DuckLake commit (no disk leak)
	traceFiles, err := filepath.Glob(filepath.Join(outputDir, "traces", "*.parquet"))
	require.NoError(t, err)
	assert.Empty(t, traceFiles, "expected staged traces parquet file to be removed after DuckLake commit")

	metricFiles, err := filepath.Glob(filepath.Join(outputDir, "metrics", "*.parquet"))
	require.NoError(t, err)
	assert.Empty(t, metricFiles, "expected staged metrics parquet file to be removed after DuckLake commit")

	logFiles, err := filepath.Glob(filepath.Join(outputDir, "logs", "*.parquet"))
	require.NoError(t, err)
	assert.Empty(t, logFiles, "expected staged logs parquet file to be removed after DuckLake commit")

	// 8. Test Server Query API - Traces (POST /api/v1/traces)
	nowNano := time.Now().UTC().UnixNano()
	oneHourAgoNano := nowNano - int64(1*time.Hour)
	tracesQueryBody, _ := json.Marshal(api.TracesQueryRequest{
		TimeRange: api.TimeRange{
			StartTimeUnixNano: oneHourAgoNano,
			EndTimeUnixNano:   nowNano + int64(time.Hour),
		},
	})
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/traces", bytes.NewReader(tracesQueryBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	require.NoError(t, err)
	traceArrowBytes, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("traces query failed: %d, body=%s", resp.StatusCode, string(traceArrowBytes))
	}
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/vnd.apache.arrow.stream", resp.Header.Get("Content-Type"))
	assert.NotEmpty(t, traceArrowBytes)

	// 12. Test Server Query API - Metrics (POST /api/v1/metrics)
	metricsQueryBody, _ := json.Marshal(api.MetricsQueryRequest{
		TimeRange: api.TimeRange{
			StartTimeUnixNano: oneHourAgoNano,
			EndTimeUnixNano:   nowNano + int64(time.Hour),
		},
	})
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/metrics", bytes.NewReader(metricsQueryBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/vnd.apache.arrow.stream", resp.Header.Get("Content-Type"))
	metricArrowBytes, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	assert.NotEmpty(t, metricArrowBytes)

	// 13. Test Server Query API - Logs (POST /api/v1/logs)
	logsQueryBody, _ := json.Marshal(api.LogsQueryRequest{
		TimeRange: api.TimeRange{
			StartTimeUnixNano: oneHourAgoNano,
			EndTimeUnixNano:   nowNano + int64(time.Hour),
		},
	})
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/logs", bytes.NewReader(logsQueryBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/vnd.apache.arrow.stream", resp.Header.Get("Content-Type"))
	logArrowBytes, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	assert.NotEmpty(t, logArrowBytes)

	// 14. Test Server Query API - Custom SQL (POST /api/v1/query)
	customQueryBody, _ := json.Marshal(api.CustomQueryRequest{
		Sql: "SELECT service_name, count(*) as cnt FROM rta_lake.traces GROUP BY service_name",
		TimeRange: api.TimeRange{
			StartTimeUnixNano: oneHourAgoNano,
			EndTimeUnixNano:   nowNano + int64(time.Hour),
		},
	})
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/query", bytes.NewReader(customQueryBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	require.NoError(t, err)
	customArrowBytes, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, "custom query failed: %s", string(customArrowBytes))
	assert.Equal(t, "application/vnd.apache.arrow.stream", resp.Header.Get("Content-Type"))
	assert.NotEmpty(t, customArrowBytes)

	// 15. Test Partition Scoping Validation (Unbounded / Invalid time range rejected)
	badQueryBody, _ := json.Marshal(map[string]any{
		"time_range": map[string]any{
			"start_time_unix_nano": nowNano,
			"end_time_unix_nano":   nowNano - 1000, // inverted
		},
	})
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/traces", bytes.NewReader(badQueryBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	_ = resp.Body.Close()

	// 16. Test Custom SQL Validation & Sandboxing (CTE allowed, dangerous/write/introspection queries rejected)
	limitVal := 1
	cteQueryBody, _ := json.Marshal(api.CustomQueryRequest{
		Sql:   "WITH recent AS (SELECT service_name FROM rta_lake.traces) SELECT service_name, count(*) AS cnt FROM recent GROUP BY service_name;",
		Limit: &limitVal,
		TimeRange: api.TimeRange{
			StartTimeUnixNano: oneHourAgoNano,
			EndTimeUnixNano:   nowNano + int64(time.Hour),
		},
	})
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/query", bytes.NewReader(cteQueryBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	require.NoError(t, err)
	cteBytes, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, "CTE query failed: %s", string(cteBytes))
	assert.Equal(t, "application/vnd.apache.arrow.stream", resp.Header.Get("Content-Type"))
	assert.Equal(t, "1", resp.Header.Get("X-RTA-Row-Count"))
	assert.NotEmpty(t, cteBytes)

	disallowedQueries := []struct {
		name string
		sql  string
	}{
		{"drop_table", "DROP TABLE rta_lake.traces"},
		{"insert", "INSERT INTO rta_lake.traces (trace_id) VALUES ('evil')"},
		{"copy_to_file", "COPY (SELECT 1) TO '/tmp/rta_evil.csv'"},
		{"set_config", "SET disabled_filesystems = ''"},
		{"stacked_ddl", "SELECT 1; DROP TABLE rta_lake.traces"},
		{"stacked_select", "SELECT 1; SELECT 2"},
		{"duckdb_secrets", "SELECT * FROM duckdb_secrets()"},
		{"read_parquet_local", "SELECT * FROM read_parquet('/etc/hosts')"},
		{"replacement_scan_local", "SELECT * FROM '/etc/hosts'"},
		{"ducklake_metadata", "SELECT * FROM __ducklake_metadata_rta_lake.ducklake_data_file"},
		{"current_setting", "SELECT current_setting('max_memory')"},
		{"subquery_cte_escape", "SELECT * FROM '/etc/hosts' WHERE EXISTS (WITH \"/etc/hosts\" AS (SELECT 1) SELECT * FROM \"/etc/hosts\")"},
	}

	for _, tc := range disallowedQueries {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			body, _ := json.Marshal(api.CustomQueryRequest{
				Sql: tc.sql,
				TimeRange: api.TimeRange{
					StartTimeUnixNano: oneHourAgoNano,
					EndTimeUnixNano:   nowNano + int64(time.Hour),
				},
			})
			qReq, qErr := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/query", bytes.NewReader(body))
			require.NoError(t, qErr)
			qReq.Header.Set("Content-Type", "application/json")
			qResp, qErr := client.Do(qReq)
			require.NoError(t, qErr)
			respBody, _ := io.ReadAll(qResp.Body)
			_ = qResp.Body.Close()
			assert.Equal(t, http.StatusBadRequest, qResp.StatusCode, "expected 400 for %s, got body=%s", tc.name, string(respBody))
		})
	}

	// 17. Test OTLP Error Semantics: malformed payload -> 400 (non-retryable), S3 outage -> 503 + Retry-After (retryable)
	badOTLPReq, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/traces", bytes.NewReader([]byte("not-valid-protobuf")))
	require.NoError(t, err)
	badOTLPReq.Header.Set("Content-Type", "application/x-protobuf")
	badOTLPResp, err := client.Do(badOTLPReq)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, badOTLPResp.StatusCode)
	_ = badOTLPResp.Body.Close()

	// Shut down S3 to simulate a storage outage; ingestion must return 503 (never 200 OK) and clean up staging files
	s3Server.Close()
	outageReq, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/traces", bytes.NewReader(tracesBytes))
	require.NoError(t, err)
	outageReq.Header.Set("Content-Type", "application/x-protobuf")
	outageResp, err := client.Do(outageReq)
	require.NoError(t, err)
	outageBody, _ := io.ReadAll(outageResp.Body)
	_ = outageResp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, outageResp.StatusCode, "S3 outage must return 503, got body=%s", string(outageBody))
	assert.Equal(t, "5", outageResp.Header.Get("Retry-After"))

	leakedFiles, err := filepath.Glob(filepath.Join(outputDir, "traces", "*.parquet"))
	require.NoError(t, err)
	assert.Empty(t, leakedFiles, "failed commit must still clean up local staging parquet file")
}

func buildSampleTraces(serviceName string, count int) ptraceotlp.ExportRequest {
	req := ptraceotlp.NewExportRequest()
	td := req.Traces()
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("service.name", serviceName)
	ss := rs.ScopeSpans().AppendEmpty()

	now := time.Now().UTC()
	for i := 0; i < count; i++ {
		span := ss.Spans().AppendEmpty()
		span.SetName(fmt.Sprintf("operation-%d", i))
		span.SetTraceID(pcommon.TraceID([16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, byte(i + 1)}))
		span.SetSpanID(pcommon.SpanID([8]byte{1, 2, 3, 4, 5, 6, 7, byte(i + 1)}))
		span.SetKind(ptrace.SpanKindServer)
		span.SetStartTimestamp(pcommon.NewTimestampFromTime(now.Add(time.Duration(i) * time.Millisecond)))
		span.SetEndTimestamp(pcommon.NewTimestampFromTime(now.Add(time.Duration(i+5) * time.Millisecond)))
		span.Status().SetCode(ptrace.StatusCodeOk)
	}
	return req
}

func buildSampleMetrics(serviceName string, count int) pmetricotlp.ExportRequest {
	req := pmetricotlp.NewExportRequest()
	md := req.Metrics()
	rm := md.ResourceMetrics().AppendEmpty()
	rm.Resource().Attributes().PutStr("service.name", serviceName)
	sm := rm.ScopeMetrics().AppendEmpty()
	m := sm.Metrics().AppendEmpty()
	m.SetName("http.requests.total")
	gauge := m.SetEmptyGauge()

	now := time.Now().UTC()
	for i := 0; i < count; i++ {
		dp := gauge.DataPoints().AppendEmpty()
		dp.SetTimestamp(pcommon.NewTimestampFromTime(now.Add(time.Duration(i) * time.Second)))
		dp.SetDoubleValue(float64(i * 10))
		dp.Attributes().PutStr("http.method", "GET")
	}
	return req
}

func buildSampleLogs(serviceName string, count int) plogotlp.ExportRequest {
	req := plogotlp.NewExportRequest()
	ld := req.Logs()
	rl := ld.ResourceLogs().AppendEmpty()
	rl.Resource().Attributes().PutStr("service.name", serviceName)
	sl := rl.ScopeLogs().AppendEmpty()

	now := time.Now().UTC()
	for i := 0; i < count; i++ {
		lr := sl.LogRecords().AppendEmpty()
		lr.SetTimestamp(pcommon.NewTimestampFromTime(now.Add(time.Duration(i) * time.Millisecond)))
		lr.SetSeverityNumber(plog.SeverityNumberInfo)
		lr.SetSeverityText("INFO")
		lr.Body().SetStr(fmt.Sprintf("log message event #%d", i))
	}
	return req
}
