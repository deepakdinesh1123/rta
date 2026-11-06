package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/db"
	"github.com/deepakdinesh1123/rta/backend/internal/handler"
	"github.com/deepakdinesh1123/rta/backend/internal/router"
	rtaS3 "github.com/deepakdinesh1123/rta/backend/internal/s3"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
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
	tempDir := t.TempDir()
	spoolDir := filepath.Join(tempDir, "spool")
	outputDir := filepath.Join(tempDir, "output")
	dbPath := filepath.Join(tempDir, "catalog.db")

	cfg := &config.Config{
		Host:            "127.0.0.1",
		Port:            0,
		SpoolDir:        spoolDir,
		OutputDir:       outputDir,
		Compression:     "snappy",
		FooterCacheSize: 50,
	}
	cfg.S3.Endpoint = "http://127.0.0.1:8333"
	cfg.S3.Bucket = "rta-telemetry"
	cfg.S3.Region = "us-east-1"
	cfg.S3.ForcePathStyle = true
	cfg.S3.AccessKeyID = "any"
	cfg.S3.SecretAccessKey = "any"
	cfg.DB.Driver = "sqlite"
	cfg.DB.DSN = dbPath

	require.NoError(t, os.MkdirAll(spoolDir, 0o755))
	require.NoError(t, os.MkdirAll(outputDir, 0o755))

	// 1. Initialize DB and apply migrations
	database, err := db.Open(cfg.DB.Driver, cfg.DB.DSN)
	require.NoError(t, err)
	defer func() { _ = database.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, database.Ping(ctx))

	logger := zap.NewNop()
	s3Client := rtaS3.NewClient(cfg)
	footerCache, err := service.NewFooterCache(cfg.FooterCacheSize)
	require.NoError(t, err)

	servicesSvc := service.NewServicesService(database)
	manifestSvc := service.NewManifestService(s3Client, logger)
	storageSvc := service.NewStorageProxyService(s3Client, footerCache, logger)
	ingestSvc, err := service.NewIngestService(cfg, servicesSvc, logger)
	require.NoError(t, err)

	healthH := handler.NewHealthHandler(s3Client, cfg.SpoolDir, "1.0.0")
	servicesH := handler.NewServicesHandler(servicesSvc)
	manifestH := handler.NewManifestHandler(manifestSvc)
	storageH := handler.NewStorageHandler(storageSvc)
	otlpH := handler.NewOTLPHandler(ingestSvc)

	server := handler.NewServer(healthH, servicesH, manifestH, storageH, otlpH)
	httpHandler := router.NewRouter(server)

	// Start real network listener
	ts := httptest.NewServer(httpHandler)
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

	// 7. Verify Parquet files were created locally
	traceFiles, err := filepath.Glob(filepath.Join(outputDir, "traces", "*.parquet"))
	require.NoError(t, err)
	require.Len(t, traceFiles, 1, "expected 1 traces parquet file")

	metricFiles, err := filepath.Glob(filepath.Join(outputDir, "metrics", "*.parquet"))
	require.NoError(t, err)
	require.Len(t, metricFiles, 1, "expected 1 metrics parquet file")

	logFiles, err := filepath.Glob(filepath.Join(outputDir, "logs", "*.parquet"))
	require.NoError(t, err)
	require.Len(t, logFiles, 1, "expected 1 logs parquet file")

	// 8. Validate Parquet metadata and row counts
	rdr, err := file.OpenParquetFile(traceFiles[0], false)
	require.NoError(t, err)
	assert.Equal(t, int64(5), rdr.MetaData().NumRows)
	_ = rdr.Close()

	// 9. Validate Query Manifest API (POST /api/v1/query/manifest)
	manifestPayload := map[string]interface{}{
		"signals":     []string{"traces", "metrics", "logs"},
		"time_preset": "all",
	}
	payloadBytes, _ := json.Marshal(manifestPayload)
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/query/manifest", bytes.NewReader(payloadBytes))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var manifestResp api.ManifestResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&manifestResp))
	_ = resp.Body.Close()
	assert.NotNil(t, manifestResp.QueryWindow)

	// 10. Validate Storage Proxy with Byte Range Requests & In-Memory Footer Caching
	targetParquet := traceFiles[0]
	fileBytes, err := os.ReadFile(targetParquet)
	require.NoError(t, err)
	require.Greater(t, len(fileBytes), 16)

	relKey := fmt.Sprintf("traces/%s", filepath.Base(targetParquet))

	// Pre-seed cache to test storage proxy byte range response
	footerCache.Set(relKey, "bytes=0-15", fileBytes[0:16])

	// Byte range request
	req, err = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/storage/"+relKey, nil)
	require.NoError(t, err)
	req.Header.Set("Range", "bytes=0-15")
	resp, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusPartialContent, resp.StatusCode)
	assert.Equal(t, "application/vnd.apache.parquet", resp.Header.Get("Content-Type"))
	assert.Equal(t, "HIT", resp.Header.Get("X-Cache"))

	readBytes, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, 16, len(readBytes))
	assert.Equal(t, []byte("PAR1"), readBytes[0:4], "first 4 bytes must be Parquet magic bytes PAR1")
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
