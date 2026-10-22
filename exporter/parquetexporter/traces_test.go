package parquetexporter

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
)

func TestTracesToRecordBatch(t *testing.T) {
	td := ptrace.NewTraces()
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("service.name", "order-service")
	rs.Resource().Attributes().PutStr("deployment.environment", "production")

	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().SetName("go.opentelemetry.io/test")
	ss.Scope().SetVersion("v1.2.3")

	span := ss.Spans().AppendEmpty()
	span.SetTraceID(pcommon.TraceID([16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}))
	span.SetSpanID(pcommon.SpanID([8]byte{1, 2, 3, 4, 5, 6, 7, 8}))
	span.SetParentSpanID(pcommon.SpanID([8]byte{8, 7, 6, 5, 4, 3, 2, 1}))
	span.SetName("CreateOrder")
	span.SetKind(ptrace.SpanKindServer)

	start := time.Unix(1700000000, 123456789)
	end := start.Add(150 * time.Millisecond)
	span.SetStartTimestamp(pcommon.NewTimestampFromTime(start))
	span.SetEndTimestamp(pcommon.NewTimestampFromTime(end))

	span.Status().SetCode(ptrace.StatusCodeOk)
	span.Status().SetMessage("order created successfully")

	span.Attributes().PutStr("http.method", "POST")
	span.Attributes().PutInt("http.status_code", 201)

	// Event
	ev := span.Events().AppendEmpty()
	ev.SetName("db_query")
	ev.SetTimestamp(pcommon.NewTimestampFromTime(start.Add(50 * time.Millisecond)))
	ev.Attributes().PutStr("db.statement", "SELECT * FROM inventory")

	// Link
	link := span.Links().AppendEmpty()
	link.SetTraceID(pcommon.TraceID([16]byte{9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9}))
	link.SetSpanID(pcommon.SpanID([8]byte{8, 8, 8, 8, 8, 8, 8, 8}))
	link.Attributes().PutStr("link.role", "parent_transaction")

	alloc := memory.NewGoAllocator()
	batch, err := TracesToRecordBatch(alloc, td)
	require.NoError(t, err)
	require.NotNil(t, batch)
	defer batch.Release()

	assert.Equal(t, int64(1), batch.NumRows())
	assert.Equal(t, int64(18), batch.NumCols())

	// Validate columns
	assert.Equal(t, "schema_version", batch.ColumnName(0))
	assert.Equal(t, "trace_id", batch.ColumnName(1))
	assert.Equal(t, "span_id", batch.ColumnName(2))
	assert.Equal(t, "parent_span_id", batch.ColumnName(3))
	assert.Equal(t, "service_name", batch.ColumnName(4))
	assert.Equal(t, "span_name", batch.ColumnName(5))
	assert.Equal(t, "duration_nano", batch.ColumnName(8))
	assert.Equal(t, "span_kind", batch.ColumnName(9))
	assert.Equal(t, "status_code", batch.ColumnName(10))

	// Verify duration
	expectedDuration := end.UnixNano() - start.UnixNano()
	assert.Equal(t, expectedDuration, batch.Column(8).(*array.Int64).Value(0))

	// Verify service name
	assert.Equal(t, "order-service", batch.Column(4).(*array.String).Value(0))
	assert.Equal(t, "SERVER", batch.Column(9).(*array.String).Value(0))
	assert.Equal(t, "OK", batch.Column(10).(*array.String).Value(0))

	// Verify JSON attributes
	spanAttrJSON := batch.Column(13).(*array.String).Value(0)
	var attrs map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(spanAttrJSON), &attrs))
	assert.Equal(t, "POST", attrs["http.method"])
}

func TestTracesToRecordBatch_Empty(t *testing.T) {
	td := ptrace.NewTraces()
	alloc := memory.NewGoAllocator()
	batch, err := TracesToRecordBatch(alloc, td)
	require.NoError(t, err)
	require.NotNil(t, batch)
	defer batch.Release()

	assert.Equal(t, int64(0), batch.NumRows())
}
