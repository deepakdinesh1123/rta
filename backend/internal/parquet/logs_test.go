package parquet

import (
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
)

func TestLogsToRecordBatch_Empty(t *testing.T) {
	alloc := memory.NewGoAllocator()
	ld := plog.NewLogs()

	batch, err := LogsToRecordBatch(alloc, ld)
	require.NoError(t, err)
	defer batch.Release()

	assert.Equal(t, int64(0), batch.NumRows())
	assert.Equal(t, int64(17), batch.NumCols())
}

func TestLogsToRecordBatch_ValidLogs(t *testing.T) {
	alloc := memory.NewGoAllocator()
	ld := plog.NewLogs()

	rl := ld.ResourceLogs().AppendEmpty()
	rl.Resource().Attributes().PutStr("service.name", "auth-service")
	rl.Resource().Attributes().PutStr("deployment.environment", "production")

	sl := rl.ScopeLogs().AppendEmpty()
	sl.Scope().SetName("auth-logger")
	sl.Scope().SetVersion("v1.2.0")

	now := time.Now()
	nowNano := pcommon.Timestamp(now.UnixNano())

	// 1. Text body log
	lr1 := sl.LogRecords().AppendEmpty()
	lr1.SetTimestamp(nowNano)
	lr1.SetObservedTimestamp(nowNano)
	lr1.SetSeverityNumber(plog.SeverityNumberInfo)
	lr1.SetSeverityText("INFO")
	lr1.Body().SetStr("User successfully authenticated")
	lr1.Attributes().PutStr("user.id", "usr_12345")
	lr1.Attributes().PutInt("http.status_code", 200)

	traceID := pcommon.TraceID([16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	spanID := pcommon.SpanID([8]byte{1, 2, 3, 4, 5, 6, 7, 8})
	lr1.SetTraceID(traceID)
	lr1.SetSpanID(spanID)

	// 2. Structured JSON body log
	lr2 := sl.LogRecords().AppendEmpty()
	lr2.SetTimestamp(nowNano + 1000)
	lr2.SetObservedTimestamp(nowNano + 1000)
	lr2.SetSeverityNumber(plog.SeverityNumberError)
	m := lr2.Body().SetEmptyMap()
	m.PutStr("error_code", "ERR_INVALID_PASSWORD")
	m.PutStr("message", "Authentication failed: invalid password")
	m.PutInt("attempt", 3)
	lr2.Attributes().PutStr("client.ip", "192.168.1.100")

	batch, err := LogsToRecordBatch(alloc, ld)
	require.NoError(t, err)
	defer batch.Release()

	assert.Equal(t, int64(2), batch.NumRows())
	assert.Equal(t, int64(17), batch.NumCols())

	// Validate columns
	schema := batch.Schema()
	assert.Equal(t, "schema_version", schema.Field(0).Name)
	assert.Equal(t, "timestamp_unix_nano", schema.Field(1).Name)
	assert.Equal(t, "severity_number", schema.Field(3).Name)
	assert.Equal(t, "severity_text", schema.Field(4).Name)
	assert.Equal(t, "body_string", schema.Field(5).Name)
	assert.Equal(t, "body_json", schema.Field(6).Name)
	assert.Equal(t, "service_name", schema.Field(7).Name)
	assert.Equal(t, "trace_id", schema.Field(8).Name)
	assert.Equal(t, "span_id", schema.Field(9).Name)
}


func TestTokenizeBody(t *testing.T) {
	got := TokenizeBody("Connection TIMEOUT to db-01: timeout after 30s (a)")
	assert.Equal(t, []string{"connection", "timeout", "to", "db", "01", "after", "30s"}, got)
	assert.Nil(t, TokenizeBody(""))
}
