package parquetexporter

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/exporter/exportertest"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"
)

func createTestConfig(t *testing.T) *Config {
	return &Config{
		SpoolDirectory:      t.TempDir(),
		OutputDirectory:     t.TempDir(),
		MaxSegmentSizeBytes: 1024 * 1024,
		MaxSegmentDuration:  5 * time.Second,
		MaxSegmentSpans:     1000,
		Compression:         "snappy",
	}
}

func generateTestTraces(numSpans int) ptrace.Traces {
	td := ptrace.NewTraces()
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("service.name", "test-service")
	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName("test-scope")

	for i := 0; i < numSpans; i++ {
		span := ss.Spans().AppendEmpty()
		span.SetName("test-span")
		span.SetKind(ptrace.SpanKindServer)
		span.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Now()))
		span.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Now().Add(10 * time.Millisecond)))
		span.Attributes().PutInt("span.index", int64(i))
	}
	return td
}

func generateTestMetrics(numPoints int) pmetric.Metrics {
	md := pmetric.NewMetrics()
	rm := md.ResourceMetrics().AppendEmpty()
	rm.Resource().Attributes().PutStr("service.name", "test-service")
	sm := rm.ScopeMetrics().AppendEmpty()
	sm.Scope().SetName("test-scope")

	metric := sm.Metrics().AppendEmpty()
	metric.SetName("http_requests_total")
	metric.SetDescription("Total count of HTTP requests")
	metric.SetUnit("1")
	sum := metric.SetEmptySum()
	sum.SetIsMonotonic(true)
	sum.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)

	for i := 0; i < numPoints; i++ {
		dp := sum.DataPoints().AppendEmpty()
		dp.SetTimestamp(pcommon.NewTimestampFromTime(time.Now()))
		dp.SetIntValue(int64(i * 10))
		dp.Attributes().PutStr("method", "GET")
	}
	return md
}

func generateTestLogs(numLogs int) plog.Logs {
	ld := plog.NewLogs()
	rl := ld.ResourceLogs().AppendEmpty()
	rl.Resource().Attributes().PutStr("service.name", "test-service")
	sl := rl.ScopeLogs().AppendEmpty()
	sl.Scope().SetName("test-scope")

	for i := 0; i < numLogs; i++ {
		lr := sl.LogRecords().AppendEmpty()
		lr.SetTimestamp(pcommon.NewTimestampFromTime(time.Now()))
		lr.SetSeverityNumber(plog.SeverityNumberInfo)
		lr.SetSeverityText("INFO")
		lr.Body().SetStr("Test log message")
		lr.Attributes().PutInt("log.index", int64(i))
	}
	return ld
}

func TestParquetExporter_Traces(t *testing.T) {
	cfg := createTestConfig(t)
	set := exportertest.NewNopSettings(componentType)
	set.Logger = zap.NewNop()

	exp := newParquetExporter(cfg, set)

	ctx := context.Background()
	require.NoError(t, exp.Start(ctx, nil))

	// Test empty traces batch
	emptyTraces := ptrace.NewTraces()
	require.NoError(t, exp.ConsumeTraces(ctx, emptyTraces))
	assert.Equal(t, int64(0), exp.spanCount)

	// Test non-empty traces batch
	traces := generateTestTraces(25)
	require.NoError(t, exp.ConsumeTraces(ctx, traces))
	assert.Equal(t, int64(25), exp.spanCount)

	// Consume more traces
	moreTraces := generateTestTraces(15)
	require.NoError(t, exp.ConsumeTraces(ctx, moreTraces))
	assert.Equal(t, int64(40), exp.spanCount)

	require.NoError(t, exp.Shutdown(ctx))
}

func TestParquetExporter_Metrics(t *testing.T) {
	cfg := createTestConfig(t)
	set := exportertest.NewNopSettings(componentType)
	set.Logger = zap.NewNop()

	exp := newParquetExporter(cfg, set)

	ctx := context.Background()
	require.NoError(t, exp.Start(ctx, nil))

	// Test empty metrics batch
	emptyMetrics := pmetric.NewMetrics()
	require.NoError(t, exp.ConsumeMetrics(ctx, emptyMetrics))
	assert.Equal(t, int64(0), exp.metricCount)

	// Test non-empty metrics batch
	metrics := generateTestMetrics(30)
	require.NoError(t, exp.ConsumeMetrics(ctx, metrics))
	assert.Equal(t, int64(30), exp.metricCount)

	// Consume more metrics
	moreMetrics := generateTestMetrics(20)
	require.NoError(t, exp.ConsumeMetrics(ctx, moreMetrics))
	assert.Equal(t, int64(50), exp.metricCount)

	require.NoError(t, exp.Shutdown(ctx))
}

func TestParquetExporter_Logs(t *testing.T) {
	cfg := createTestConfig(t)
	set := exportertest.NewNopSettings(componentType)
	set.Logger = zap.NewNop()

	exp := newParquetExporter(cfg, set)

	ctx := context.Background()
	require.NoError(t, exp.Start(ctx, nil))

	// Test empty logs batch
	emptyLogs := plog.NewLogs()
	require.NoError(t, exp.ConsumeLogs(ctx, emptyLogs))
	assert.Equal(t, int64(0), exp.logCount)

	// Test non-empty logs batch
	logs := generateTestLogs(20)
	require.NoError(t, exp.ConsumeLogs(ctx, logs))
	assert.Equal(t, int64(20), exp.logCount)

	// Consume more logs
	moreLogs := generateTestLogs(15)
	require.NoError(t, exp.ConsumeLogs(ctx, moreLogs))
	assert.Equal(t, int64(35), exp.logCount)

	require.NoError(t, exp.Shutdown(ctx))
}
