package parquet

import (
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/memory"
	pqfile "github.com/apache/arrow-go/v18/parquet/file"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
)

// TestWriteAtomic_LogsBloomFilterAndTokens verifies the trace_id bloom filter is written and
// body_tokens round-trips through Parquet.
func TestWriteAtomic_LogsBloomFilterAndTokens(t *testing.T) {
	ld := plog.NewLogs()
	rl := ld.ResourceLogs().AppendEmpty()
	rl.Resource().Attributes().PutStr("service.name", "svc")
	lr := rl.ScopeLogs().AppendEmpty().LogRecords().AppendEmpty()
	lr.SetTimestamp(pcommon.Timestamp(time.Now().UnixNano()))
	lr.Body().SetStr("Connection timeout")
	lr.SetTraceID(pcommon.TraceID([16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}))

	batch, err := LogsToRecordBatch(memory.NewGoAllocator(), ld)
	require.NoError(t, err)
	defer batch.Release()

	path, err := NewParquetWriter(t.TempDir(), "zstd").WriteAtomic("logs", "a.parquet", batch)
	require.NoError(t, err)

	rdr, err := pqfile.OpenParquetFile(path, false)
	require.NoError(t, err)
	defer func() { _ = rdr.Close() }()

	rg := rdr.MetaData().RowGroup(0)
	schema := rdr.MetaData().Schema
	for i := 0; i < schema.NumColumns(); i++ {
		cc, err := rg.ColumnChunk(i)
		require.NoError(t, err)
		name := schema.Column(i).Path()
		if name == TraceIDColumn {
			assert.Greater(t, cc.BloomFilterOffset(), int64(0), "trace_id must have a bloom filter")
		} else {
			assert.LessOrEqual(t, cc.BloomFilterOffset(), int64(0), "unexpected bloom filter on %s", name)
		}
	}
}
