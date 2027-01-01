package query

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/ipc"
	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/config"
	_ "github.com/duckdb/duckdb-go/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResultCache(t *testing.T) {
	cache := NewResultCache(1024, 1*time.Second)

	key := GenerateKey("traces", "SELECT * FROM traces", "[]")
	data := []byte("arrow-stream-data")
	cache.Set(key, data, 10, "application/vnd.apache.arrow.stream")

	cached, found := cache.Get(key)
	require.True(t, found)
	assert.Equal(t, data, cached.Data)
	assert.Equal(t, int64(10), cached.RowCount)
	assert.Equal(t, "application/vnd.apache.arrow.stream", cached.ContentType)

	// Test non-existent key
	_, found = cache.Get("nonexistent")
	assert.False(t, found)
}

func TestAdmissionController_Validation(t *testing.T) {
	cfg := config.LoadConfig()
	cfg.Query.MaxQueryWindowDays = 14
	admission := NewAdmissionController(cfg, nil)

	// Missing / negative timestamps
	err := admission.ValidateTimeRange(0, 100)
	assert.ErrorIs(t, err, ErrInvalidTimeRange)

	// Inverted timestamps
	err = admission.ValidateTimeRange(200, 100)
	assert.ErrorIs(t, err, ErrInvalidTimeRange)

	// Exceeding 14 days
	now := time.Now().UnixNano()
	fifteenDaysLater := time.Now().Add(15 * 24 * time.Hour).UnixNano()
	err = admission.ValidateTimeRange(now, fifteenDaysLater)
	assert.ErrorIs(t, err, ErrTimeWindowTooBig)

	// Valid 1 hour range
	oneHourLater := time.Now().Add(1 * time.Hour).UnixNano()
	err = admission.ValidateTimeRange(now, oneHourLater)
	assert.NoError(t, err)
}

func TestAdmissionController_SlotBackpressure(t *testing.T) {
	cfg := config.LoadConfig()
	cfg.Query.Workers = 1
	cfg.Query.QueueCapacity = 1
	admission := NewAdmissionController(cfg, nil)

	ctx := context.Background()

	// Acquire worker 1
	release1, err := admission.AcquireSlot(ctx)
	require.NoError(t, err)
	defer release1()

	// Fill queue slot 1 asynchronously
	doneCh := make(chan struct{})
	go func() {
		release2, err := admission.AcquireSlot(ctx)
		if err == nil {
			release2()
		}
		close(doneCh)
	}()

	time.Sleep(20 * time.Millisecond)

	// Next acquire should fail with ErrTooManyRequests because queue capacity is 1
	_, err = admission.AcquireSlot(ctx)
	assert.ErrorIs(t, err, ErrTooManyRequests)
}

func TestSQLTemplates(t *testing.T) {
	now := time.Now().UnixNano()
	later := now + int64(time.Hour)

	// Traces query
	tReq := api.TracesQueryRequest{
		TimeRange: api.TimeRange{
			StartTimeUnixNano: now,
			EndTimeUnixNano:   later,
		},
	}
	tSQL, tArgs := BuildTracesQuery(tReq)
	assert.Contains(t, tSQL, "FROM rta_lake.traces")
	assert.NotEmpty(t, tArgs)

	// Metrics query
	mReq := api.MetricsQueryRequest{
		TimeRange: api.TimeRange{
			StartTimeUnixNano: now,
			EndTimeUnixNano:   later,
		},
	}
	mSQL, mArgs := BuildMetricsQuery(mReq)
	assert.Contains(t, mSQL, "FROM rta_lake.metrics")
	assert.NotEmpty(t, mArgs)

	// Logs query
	lReq := api.LogsQueryRequest{
		TimeRange: api.TimeRange{
			StartTimeUnixNano: now,
			EndTimeUnixNano:   later,
		},
	}
	lSQL, lArgs := BuildLogsQuery(lReq)
	assert.Contains(t, lSQL, "FROM rta_lake.logs")
	assert.NotEmpty(t, lArgs)
}

func TestBuildTracesQuery_DeduplicatesMultiServiceTrace(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec(`
		CREATE TABLE traces (
			trace_id VARCHAR,
			span_id VARCHAR,
			parent_span_id VARCHAR,
			service_name VARCHAR,
			span_name VARCHAR,
			start_time_unix_nano BIGINT,
			duration_nano BIGINT,
			status_code VARCHAR
		);
		INSERT INTO traces VALUES
			('t1', 's1', '',   'api-gateway',     'GET /checkout', 1000, 50000000, 'OK'),
			('t1', 's2', 's1', 'order-service',   'CreateOrder',   1100, 30000000, 'OK'),
			('t1', 's3', 's2', 'payment-service', 'ChargeCard',    1200, 10000000, 'ERROR');
	`)
	require.NoError(t, err)

	qSQL, args := BuildTracesQuery(api.TracesQueryRequest{
		TimeRange: api.TimeRange{
			StartTimeUnixNano: 500,
			EndTimeUnixNano:   2000,
		},
	})
	qSQL = strings.ReplaceAll(qSQL, "rta_lake.traces", "traces")

	rows, err := db.Query(qSQL, args...)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	var count int
	for rows.Next() {
		var traceID, rootSvc, rootSpan string
		var startNano, spanCount int64
		var durationMs float64
		var hasError bool
		require.NoError(t, rows.Scan(&traceID, &rootSvc, &rootSpan, &startNano, &durationMs, &spanCount, &hasError))
		assert.Equal(t, "t1", traceID)
		assert.Equal(t, "api-gateway", rootSvc)
		assert.Equal(t, "GET /checkout", rootSpan)
		assert.Equal(t, int64(3), spanCount)
		assert.True(t, hasError)
		count++
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, 1, count, "multi-service trace must produce exactly 1 summary row")
}

func TestBuildTracesQuery_LatencyHistogram(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec(`
		CREATE TABLE traces (
			start_time_unix_nano BIGINT,
			duration_nano BIGINT,
			status_code VARCHAR
		);
		INSERT INTO traces VALUES
			(1000, 2000000, 'OK'),
			(1100, 15000000, 'OK'),
			(1200, 15000000, 'ERROR'),
			(1300, 15000000000, 'ERROR');
	`)
	require.NoError(t, err)

	agg := api.Latency
	qSQL, args := BuildTracesQuery(api.TracesQueryRequest{
		AggregateBy: &agg,
		TimeRange: api.TimeRange{
			StartTimeUnixNano: 500,
			EndTimeUnixNano:   2000,
		},
	})
	qSQL = strings.ReplaceAll(qSQL, "rta_lake.traces", "traces")

	rows, err := db.Query(qSQL, args...)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	bucketCounts := map[int]int64{}
	bucketLabels := map[int]string{}
	for rows.Next() {
		var order int
		var label, status string
		var minMs, maxMs float64
		var count int64
		require.NoError(t, rows.Scan(&order, &label, &minMs, &maxMs, &status, &count))
		bucketCounts[order] += count
		bucketLabels[order] = label
	}
	require.NoError(t, rows.Err())

	assert.Len(t, bucketLabels, 12, "server must return all 12 buckets including empty ones")
	assert.Equal(t, int64(1), bucketCounts[1])  // < 5ms
	assert.Equal(t, int64(2), bucketCounts[3])  // 10-25ms (1 OK + 1 ERROR)
	assert.Equal(t, int64(1), bucketCounts[12]) // > 10s
	assert.Equal(t, int64(0), bucketCounts[5])  // empty bucket still present
}

func TestBuildTracesQuery_OverviewAggregations(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec(`
		CREATE TABLE traces (
			service_name VARCHAR,
			span_name VARCHAR,
			start_time_unix_nano BIGINT,
			duration_nano BIGINT,
			status_code VARCHAR
		);
		INSERT INTO traces VALUES
			('svc-a', 'GET /a', 60000000000, 10000000, 'OK'),
			('svc-a', 'GET /a', 61000000000, 30000000, 'ERROR'),
			('svc-b', 'POST /b', 62000000000, 50000000, 'OK');
	`)
	require.NoError(t, err)

	tr := api.TimeRange{StartTimeUnixNano: 50000000000, EndTimeUnixNano: 70000000000}

	// summary
	sumAgg := api.Summary
	qSQL, args := BuildTracesQuery(api.TracesQueryRequest{TimeRange: tr, AggregateBy: &sumAgg})
	row := db.QueryRow(strings.ReplaceAll(qSQL, "rta_lake.traces", "traces"), args...)
	var totalSpans, activeSvcs, errSpans int64
	var errPct, avgMs, p50, p95, p99, maxMs float64
	require.NoError(t, row.Scan(&totalSpans, &activeSvcs, &errSpans, &errPct, &avgMs, &p50, &p95, &p99, &maxMs))
	assert.Equal(t, int64(3), totalSpans)
	assert.Equal(t, int64(2), activeSvcs)
	assert.Equal(t, int64(1), errSpans)
	assert.InDelta(t, 50.0, maxMs, 1e-6)

	// services
	svcAgg := api.Services
	qSQL, args = BuildTracesQuery(api.TracesQueryRequest{TimeRange: tr, AggregateBy: &svcAgg})
	rows, err := db.Query(strings.ReplaceAll(qSQL, "rta_lake.traces", "traces"), args...)
	require.NoError(t, err)
	var svcNames []string
	for rows.Next() {
		var svc string
		require.NoError(t, rows.Scan(&svc, &totalSpans, &errSpans, &errPct, &avgMs, &p50, &p95, &p99, &maxMs))
		svcNames = append(svcNames, svc)
	}
	_ = rows.Close()
	assert.Equal(t, []string{"svc-a", "svc-b"}, svcNames)

	// throughput
	tpAgg := api.Throughput
	step := 60
	qSQL, args = BuildTracesQuery(api.TracesQueryRequest{TimeRange: tr, AggregateBy: &tpAgg, StepSeconds: &step})
	rows, err = db.Query(strings.ReplaceAll(qSQL, "rta_lake.traces", "traces"), args...)
	require.NoError(t, err)
	tpRows := 0
	for rows.Next() {
		var tsMs, spanCnt, errCnt int64
		var svc string
		require.NoError(t, rows.Scan(&tsMs, &svc, &spanCnt, &errCnt, &avgMs, &maxMs))
		assert.Equal(t, int64(60000), tsMs)
		tpRows++
	}
	_ = rows.Close()
	assert.Equal(t, 2, tpRows)

	// operations
	opAgg := api.Operations
	qSQL, args = BuildTracesQuery(api.TracesQueryRequest{TimeRange: tr, AggregateBy: &opAgg})
	rows, err = db.Query(strings.ReplaceAll(qSQL, "rta_lake.traces", "traces"), args...)
	require.NoError(t, err)
	var topSpan string
	require.True(t, rows.Next())
	var svc string
	var callCnt, errCnt int64
	require.NoError(t, rows.Scan(&topSpan, &svc, &callCnt, &avgMs, &p95, &maxMs, &errCnt))
	_ = rows.Close()
	assert.Equal(t, "POST /b", topSpan)
	assert.Equal(t, "svc-b", svc)
}

func TestBuildMetricsQuery_HonorsAggregation(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec(`
		CREATE TABLE metrics (
			metric_name VARCHAR,
			metric_type VARCHAR,
			time_unix_nano BIGINT,
			value_double DOUBLE,
			value_int BIGINT,
			histogram_sum DOUBLE,
			service_name VARCHAR,
			resource_attributes_json VARCHAR,
			metric_attributes_json VARCHAR,
			is_monotonic BOOLEAN,
			aggregation_temporality VARCHAR
		);
		-- Two distinct series (host=a, host=b) for a GAUGE metric in the same 60s bucket:
		-- host=a has scrapes [10, 30] (avg=20, min=10, max=30)
		-- host=b has scrape  [50]     (avg=50, min=50, max=50)
		INSERT INTO metrics VALUES
			('cpu.usage', 'GAUGE', 60000000000, 10.0, NULL, NULL, 'svc-a', '{"host":"a"}', '{}', false, 'Cumulative'),
			('cpu.usage', 'GAUGE', 61000000000, 30.0, NULL, NULL, 'svc-a', '{"host":"a"}', '{}', false, 'Cumulative'),
			('cpu.usage', 'GAUGE', 62000000000, 50.0, NULL, NULL, 'svc-a', '{"host":"b"}', '{}', false, 'Cumulative');
		-- Cumulative monotonic counter across 2 containers with a reset on container-b:
		-- container-a: 100 -> 150 -> 220 (delta = 50 + 70 = 120)
		-- container-b: 500 -> 20         (reset: delta = 20)
		INSERT INTO metrics VALUES
			('container.cpu.usage.total', 'SUM', 60000000000, 100.0, NULL, NULL, 'svc-a', '{"container":"a"}', '{}', true, 'Cumulative'),
			('container.cpu.usage.total', 'SUM', 70000000000, 150.0, NULL, NULL, 'svc-a', '{"container":"a"}', '{}', true, 'Cumulative'),
			('container.cpu.usage.total', 'SUM', 80000000000, 220.0, NULL, NULL, 'svc-a', '{"container":"a"}', '{}', true, 'Cumulative'),
			('container.cpu.usage.total', 'SUM', 60000000000, 500.0, NULL, NULL, 'svc-a', '{"container":"b"}', '{}', true, 'Cumulative'),
			('container.cpu.usage.total', 'SUM', 70000000000,  20.0, NULL, NULL, 'svc-a', '{"container":"b"}', '{}', true, 'Cumulative');
	`)
	require.NoError(t, err)

	metricName := "cpu.usage"
	step := 60
	cases := []struct {
		agg      api.MetricsQueryRequestAggregation
		expected float64
	}{
		{api.Avg, 35.0},  // avg(20, 50)
		{api.Sum, 70.0},  // sum(20, 50) — time-averaged per host first, then summed across hosts
		{api.Min, 10.0},
		{api.Max, 50.0},
		{api.Count, 3.0},
	}

	for _, tc := range cases {
		agg := tc.agg
		qSQL, args := BuildMetricsQuery(api.MetricsQueryRequest{
			MetricName:  &metricName,
			Aggregation: &agg,
			StepSeconds: &step,
			TimeRange: api.TimeRange{
				StartTimeUnixNano: 50000000000,
				EndTimeUnixNano:   90000000000,
			},
		})
		qSQL = strings.ReplaceAll(qSQL, "rta_lake.metrics", "metrics")

		rows, err := db.Query(qSQL, args...)
		require.NoError(t, err)
		require.True(t, rows.Next())
		var tsMs, ptCount int64
		var svc string
		var val float64
		require.NoError(t, rows.Scan(&tsMs, &svc, &val, &ptCount))
		_ = rows.Close()

		assert.InDelta(t, tc.expected, val, 1e-6, "aggregation %s mismatch", tc.agg)
		assert.Equal(t, int64(3), ptCount)
	}

	// Verify cumulative monotonic counter computes reset-aware delta increase (120 + 20 = 140)
	counterName := "container.cpu.usage.total"
	sumAgg := api.Sum
	qSQL, args := BuildMetricsQuery(api.MetricsQueryRequest{
		MetricName:  &counterName,
		Aggregation: &sumAgg,
		StepSeconds: &step,
		TimeRange: api.TimeRange{
			StartTimeUnixNano: 50000000000,
			EndTimeUnixNano:   90000000000,
		},
	})
	qSQL = strings.ReplaceAll(qSQL, "rta_lake.metrics", "metrics")
	rows, err := db.Query(qSQL, args...)
	require.NoError(t, err)
	require.True(t, rows.Next())
	var tsMs, ptCount int64
	var svc string
	var val float64
	require.NoError(t, rows.Scan(&tsMs, &svc, &val, &ptCount))
	_ = rows.Close()
	assert.InDelta(t, 140.0, val, 1e-6, "cumulative counter increase mismatch")
	assert.Equal(t, int64(5), ptCount)
}

func TestSerializer_DecimalAndResultLimit(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	rows, err := db.Query("SELECT 12.34::DECIMAL(10,2) AS dec_val, 42::UINTEGER AS uint_val")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	s := NewSerializer(1024 * 1024)
	data, rowCount, err := s.RowsToArrowIPC(rows)
	require.NoError(t, err)
	assert.Equal(t, int64(1), rowCount)

	rdr, err := ipc.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	defer rdr.Release()
	require.True(t, rdr.Next())
	rec := rdr.RecordBatch()
	assert.InDelta(t, 12.34, rec.Column(0).(*array.Float64).Value(0), 1e-6)
	assert.Equal(t, int64(42), rec.Column(1).(*array.Int64).Value(0))

	// Verify ErrResultTooLarge is returned when maxResultBytes is exceeded
	rows2, err := db.Query("SELECT repeat('x', 200) AS big_str")
	require.NoError(t, err)
	defer func() { _ = rows2.Close() }()
	small := NewSerializer(64)
	_, _, err = small.RowsToArrowIPC(rows2)
	assert.ErrorIs(t, err, ErrResultTooLarge)

	// Verify RowsToJSON enforces maxResultBytes for large string values
	rowsJSONBig, err := db.Query("SELECT repeat('x', 200) AS big_str")
	require.NoError(t, err)
	defer func() { _ = rowsJSONBig.Close() }()
	_, _, err = small.RowsToJSON(rowsJSONBig)
	assert.ErrorIs(t, err, ErrResultTooLarge)

	// Verify RowsToJSON sanitizes NaN and +/-Inf floats to null instead of failing json.Marshal
	rows3, err := db.Query("SELECT 'NaN'::DOUBLE AS nan_val, 'Inf'::DOUBLE AS inf_val, '-Inf'::DOUBLE AS neg_inf_val, 3.5::DOUBLE AS ok_val")
	require.NoError(t, err)
	defer func() { _ = rows3.Close() }()
	jsonBytes, jsonCount, err := s.RowsToJSON(rows3)
	require.NoError(t, err)
	assert.Equal(t, int64(1), jsonCount)
	assert.JSONEq(t, `[{"nan_val":null,"inf_val":null,"neg_inf_val":null,"ok_val":3.5}]`, string(jsonBytes))
}

func TestScopeCustomSQLToTimeRange(t *testing.T) {
	in := `SELECT 'rta_lake.traces' AS literal, service_name FROM rta_lake.traces t -- rta_lake.logs
		JOIN rta_lake.main.logs l ON t.trace_id = l.trace_id`
	scoped := ScopeCustomSQLToTimeRange(in, 100, 200)
	assert.Contains(t, scoped, `'rta_lake.traces' AS literal`)
	assert.Contains(t, scoped, `-- rta_lake.logs`)
	assert.Contains(t, scoped, `(SELECT * FROM rta_lake.traces WHERE start_time_unix_nano >= 100 AND start_time_unix_nano <= 200) t`)
	assert.Contains(t, scoped, `(SELECT * FROM rta_lake.logs WHERE timestamp_unix_nano >= 100 AND timestamp_unix_nano <= 200) l`)
}

func TestEncodeArgsKey_NoCollision(t *testing.T) {
	k1 := encodeArgsKey([]any{"a b", "c"}, "arrow")
	k2 := encodeArgsKey([]any{"a", "b c"}, "arrow")
	assert.NotEqual(t, k1, k2)
}
