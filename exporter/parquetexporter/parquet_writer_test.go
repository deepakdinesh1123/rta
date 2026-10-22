package parquetexporter

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
)

func TestParquetWriter_WriteAtomic_Traces(t *testing.T) {
	tempDir := t.TempDir()
	pw := NewParquetWriter(tempDir, "snappy")

	td := ptrace.NewTraces()
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("service.name", "auth-service")
	ss := rs.ScopeSpans().AppendEmpty()

	span := ss.Spans().AppendEmpty()
	span.SetTraceID(pcommon.TraceID([16]byte{1, 2, 3, 4}))
	span.SetSpanID(pcommon.SpanID([8]byte{5, 6, 7, 8}))
	span.SetName("Authenticate")
	span.SetKind(ptrace.SpanKindServer)
	span.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Now()))
	span.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Now().Add(10 * time.Millisecond)))

	alloc := memory.NewGoAllocator()
	batch, err := TracesToRecordBatch(alloc, td)
	require.NoError(t, err)
	defer batch.Release()

	filename := "test-traces.parquet"
	finalPath, err := pw.WriteAtomic("traces", filename, batch)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(tempDir, "traces", filename), finalPath)

	// Verify file exists
	_, err = os.Stat(finalPath)
	require.NoError(t, err)

	// Verify staging file was cleaned up / renamed
	stagingPath := filepath.Join(tempDir, "traces", ".staging", filename+".tmp.parquet")
	_, err = os.Stat(stagingPath)
	assert.True(t, os.IsNotExist(err))

	// Verify Parquet file contents and metadata
	rdr, err := file.OpenParquetFile(finalPath, false)
	require.NoError(t, err)
	defer func() { _ = rdr.Close() }()

	metadata := rdr.MetaData()
	assert.Equal(t, int64(1), metadata.NumRows)

	// Check footer custom metadata
	kv := metadata.KeyValueMetadata()
	require.NotNil(t, kv)

	metaMap := make(map[string]string)
	for i := 0; i < kv.Len(); i++ {
		metaMap[kv.Keys()[i]] = kv.Values()[i]
	}
	assert.Equal(t, "1", metaMap["rta.schema_version"])
	assert.Equal(t, "traces", metaMap["rta.signal_type"])
	assert.Equal(t, "1", metaMap["rta.row_count"])
}

func TestParquetWriter_WriteAtomic_Zstd(t *testing.T) {
	tempDir := t.TempDir()
	pw := NewParquetWriter(tempDir, "zstd")

	td := ptrace.NewTraces()
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("service.name", "zstd-service")
	ss := rs.ScopeSpans().AppendEmpty()
	span := ss.Spans().AppendEmpty()
	span.SetName("ZstdTest")
	span.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Now()))
	span.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Now().Add(5 * time.Millisecond)))

	alloc := memory.NewGoAllocator()
	batch, err := TracesToRecordBatch(alloc, td)
	require.NoError(t, err)
	defer batch.Release()

	finalPath, err := pw.WriteAtomic("traces", "zstd-test.parquet", batch)
	require.NoError(t, err)

	rdr, err := file.OpenParquetFile(finalPath, false)
	require.NoError(t, err)
	defer func() { _ = rdr.Close() }()

	assert.Equal(t, int64(1), rdr.MetaData().NumRows)
}

func TestParquetWriter_WriteAtomic_EmptyBatch(t *testing.T) {
	tempDir := t.TempDir()
	pw := NewParquetWriter(tempDir, "snappy")

	td := ptrace.NewTraces()
	alloc := memory.NewGoAllocator()
	batch, err := TracesToRecordBatch(alloc, td)
	require.NoError(t, err)
	defer batch.Release()

	path, err := pw.WriteAtomic("traces", "empty.parquet", batch)
	require.NoError(t, err)
	assert.Empty(t, path)
}
