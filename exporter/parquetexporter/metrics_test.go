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
	"go.opentelemetry.io/collector/pdata/pmetric"
)

func TestMetricsToRecordBatch(t *testing.T) {
	md := pmetric.NewMetrics()
	rm := md.ResourceMetrics().AppendEmpty()
	rm.Resource().Attributes().PutStr("service.name", "payment-service")

	sm := rm.ScopeMetrics().AppendEmpty()
	sm.Scope().SetName("github.com/rta/test")
	sm.Scope().SetVersion("1.0.0")

	// 1. Gauge metric
	gaugeMetric := sm.Metrics().AppendEmpty()
	gaugeMetric.SetName("system.cpu.load")
	gaugeMetric.SetDescription("CPU load average")
	gaugeMetric.SetUnit("1")
	gdp := gaugeMetric.SetEmptyGauge().DataPoints().AppendEmpty()
	now := time.Now()
	gdp.SetTimestamp(pcommon.NewTimestampFromTime(now))
	gdp.SetDoubleValue(2.75)
	gdp.Attributes().PutStr("core", "cpu0")

	// 2. Sum metric
	sumMetric := sm.Metrics().AppendEmpty()
	sumMetric.SetName("http.server.requests")
	sumMetric.SetUnit("1")
	sum := sumMetric.SetEmptySum()
	sum.SetIsMonotonic(true)
	sum.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)
	sdp := sum.DataPoints().AppendEmpty()
	sdp.SetTimestamp(pcommon.NewTimestampFromTime(now))
	sdp.SetIntValue(1250)
	sdp.Attributes().PutStr("status", "200")

	// 3. Histogram metric
	histoMetric := sm.Metrics().AppendEmpty()
	histoMetric.SetName("http.server.duration")
	histoMetric.SetUnit("ms")
	histo := histoMetric.SetEmptyHistogram()
	histo.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)
	hdp := histo.DataPoints().AppendEmpty()
	hdp.SetTimestamp(pcommon.NewTimestampFromTime(now))
	hdp.SetCount(100)
	hdp.SetSum(450.5)
	hdp.SetMin(1.2)
	hdp.SetMax(25.8)
	hdp.ExplicitBounds().FromRaw([]float64{5.0, 10.0, 25.0})
	hdp.BucketCounts().FromRaw([]uint64{20, 50, 30, 0})

	alloc := memory.NewGoAllocator()
	batch, err := MetricsToRecordBatch(alloc, md)
	require.NoError(t, err)
	require.NotNil(t, batch)
	defer batch.Release()

	assert.Equal(t, int64(3), batch.NumRows())
	assert.Equal(t, int64(22), batch.NumCols())

	// Check Gauge row (index 0)
	assert.Equal(t, "system.cpu.load", batch.Column(1).(*array.String).Value(0))
	assert.Equal(t, "GAUGE", batch.Column(4).(*array.String).Value(0))
	assert.Equal(t, 2.75, batch.Column(7).(*array.Float64).Value(0))
	assert.True(t, batch.Column(8).IsNull(0)) // value_int is null

	// Check Sum row (index 1)
	assert.Equal(t, "http.server.requests", batch.Column(1).(*array.String).Value(1))
	assert.Equal(t, "SUM", batch.Column(4).(*array.String).Value(1))
	assert.True(t, batch.Column(7).IsNull(1)) // value_double is null
	assert.Equal(t, int64(1250), batch.Column(8).(*array.Int64).Value(1))
	assert.True(t, batch.Column(12).(*array.Boolean).Value(1)) // is_monotonic is true

	// Check Histogram row (index 2)
	assert.Equal(t, "http.server.duration", batch.Column(1).(*array.String).Value(2))
	assert.Equal(t, "HISTOGRAM", batch.Column(4).(*array.String).Value(2))
	assert.Equal(t, uint64(100), batch.Column(14).(*array.Uint64).Value(2))
	assert.Equal(t, 450.5, batch.Column(15).(*array.Float64).Value(2))
	assert.Equal(t, 1.2, batch.Column(16).(*array.Float64).Value(2))
	assert.Equal(t, 25.8, batch.Column(17).(*array.Float64).Value(2))

	// Check explicit bounds JSON
	boundsJSON := batch.Column(19).(*array.String).Value(2)
	var bounds []float64
	require.NoError(t, json.Unmarshal([]byte(boundsJSON), &bounds))
	assert.Equal(t, []float64{5.0, 10.0, 25.0}, bounds)
}

func TestMetricsToRecordBatch_Empty(t *testing.T) {
	md := pmetric.NewMetrics()
	alloc := memory.NewGoAllocator()
	batch, err := MetricsToRecordBatch(alloc, md)
	require.NoError(t, err)
	require.NotNil(t, batch)
	defer batch.Release()

	assert.Equal(t, int64(0), batch.NumRows())
}

