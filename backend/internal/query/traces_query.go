package query

import (
	"fmt"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
)

// BuildTracesQuery generates SQL for trace searching, latency aggregation, or waterfall tree retrieval.
func BuildTracesQuery(req api.TracesQueryRequest) (string, []any) {
	w := newWhere().
		timeRange("start_time_unix_nano", req.TimeRange).
		eq("trace_id", req.TraceId).
		in("service_name", req.Services, false).
		ilikeAny([]string{"span_name", "trace_id", "service_name"}, req.SearchQuery).
		gte("duration_nano", req.MinDurationNano).
		lte("duration_nano", req.MaxDurationNano)

	if req.StatusCode != nil && *req.StatusCode != "" {
		switch *req.StatusCode {
		case "ERROR":
			w.add("status_code = 'ERROR'")
		case "OK":
			w.add("status_code != 'ERROR'")
		default:
			w.add("status_code = ?", string(*req.StatusCode))
		}
	}

	whereStr, args := w.build()

	// Aggregation modes
	if req.AggregateBy != nil {
		switch *req.AggregateBy {
		case api.Latency:
			query := fmt.Sprintf(`
				WITH buckets(bucket_order, bucket_label, min_ms, max_ms) AS (
					VALUES
						(1,  '< 5ms',      0.0,      5.0),
						(2,  '5-10ms',     5.0,     10.0),
						(3,  '10-25ms',   10.0,     25.0),
						(4,  '25-50ms',   25.0,     50.0),
						(5,  '50-100ms',  50.0,    100.0),
						(6,  '100-250ms', 100.0,   250.0),
						(7,  '250-500ms', 250.0,   500.0),
						(8,  '500ms-1s',  500.0,  1000.0),
						(9,  '1-2.5s',   1000.0,  2500.0),
						(10, '2.5-5s',   2500.0,  5000.0),
						(11, '5-10s',    5000.0, 10000.0),
						(12, '> 10s',   10000.0, 999999.0)
				),
				counts AS (
					SELECT
						b.bucket_order,
						t.status_code,
						count(*) AS count
					FROM rta_lake.traces t
					JOIN buckets b
						ON (b.bucket_order = 1 OR t.duration_nano >= b.min_ms * 1000000)
						AND (b.bucket_order = 12 OR t.duration_nano < b.max_ms * 1000000)
					WHERE %s
					GROUP BY b.bucket_order, t.status_code
				)
				SELECT
					b.bucket_order,
					b.bucket_label,
					b.min_ms,
					b.max_ms,
					COALESCE(c.status_code, 'UNSET') AS status_code,
					COALESCE(c.count, 0) AS count
				FROM buckets b
				LEFT JOIN counts c ON c.bucket_order = b.bucket_order
				ORDER BY b.bucket_order ASC, status_code ASC;
			`, whereStr)
			return query, args

		case api.Summary:
			query := fmt.Sprintf(`
				SELECT
					count(*) AS total_spans,
					count(DISTINCT service_name) AS active_services,
					count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_spans,
					round(count(CASE WHEN status_code = 'ERROR' THEN 1 END) * 100.0 / nullif(count(*), 0), 2) AS error_rate_pct,
					round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms,
					round(quantile_cont(duration_nano, 0.50) / 1000000.0, 2) AS p50_ms,
					round(quantile_cont(duration_nano, 0.95) / 1000000.0, 2) AS p95_ms,
					round(quantile_cont(duration_nano, 0.99) / 1000000.0, 2) AS p99_ms,
					round(max(duration_nano) / 1000000.0, 2) AS max_duration_ms
				FROM rta_lake.traces
				WHERE %s;
			`, whereStr)
			return query, args

		case api.Services:
			query := fmt.Sprintf(`
				SELECT
					service_name,
					count(*) AS total_spans,
					count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_spans,
					round(count(CASE WHEN status_code = 'ERROR' THEN 1 END) * 100.0 / nullif(count(*), 0), 2) AS error_rate_pct,
					round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms,
					round(quantile_cont(duration_nano, 0.50) / 1000000.0, 2) AS p50_ms,
					round(quantile_cont(duration_nano, 0.95) / 1000000.0, 2) AS p95_ms,
					round(quantile_cont(duration_nano, 0.99) / 1000000.0, 2) AS p99_ms,
					round(max(duration_nano) / 1000000.0, 2) AS max_duration_ms
				FROM rta_lake.traces
				WHERE %s
				GROUP BY service_name
				ORDER BY total_spans DESC;
			`, whereStr)
			return query, args

		case api.Throughput:
			stepSec := int64(300)
			if req.StepSeconds != nil && *req.StepSeconds > 0 {
				stepSec = int64(*req.StepSeconds)
			}
			stepNano := stepSec * 1_000_000_000
			limit := clampLimit(req.Limit, 300, 1000)
			query := fmt.Sprintf(`
				SELECT
					((start_time_unix_nano // %d) * %d) // 1000000 AS timestamp_ms,
					service_name,
					count(*) AS span_count,
					count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_count,
					round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms,
					round(max(duration_nano) / 1000000.0, 2) AS max_duration_ms
				FROM rta_lake.traces
				WHERE %s
				GROUP BY 1, 2
				ORDER BY 1 ASC
				LIMIT %d;
			`, stepNano, stepNano, whereStr, limit)
			return query, args

		case api.Operations:
			limit := clampLimit(req.Limit, 15, 1000)
			query := fmt.Sprintf(`
				SELECT
					span_name,
					service_name,
					count(*) AS call_count,
					round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms,
					round(quantile_cont(duration_nano, 0.95) / 1000000.0, 2) AS p95_duration_ms,
					round(max(duration_nano) / 1000000.0, 2) AS max_duration_ms,
					count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_count
				FROM rta_lake.traces
				WHERE %s
				GROUP BY span_name, service_name
				ORDER BY max_duration_ms DESC, call_count DESC
				LIMIT %d;
			`, whereStr, limit)
			return query, args
		}
	}

	// Trace waterfall mode (specific trace_id specified)
	if req.TraceId != nil && *req.TraceId != "" {
		limit := clampLimit(req.Limit, 5000, 10000)
		query := fmt.Sprintf(`
			SELECT 
				schema_version,
				trace_id,
				span_id,
				parent_span_id,
				service_name,
				span_name,
				start_time_unix_nano,
				end_time_unix_nano,
				duration_nano,
				(duration_nano / 1000000.0) AS duration_ms,
				span_kind,
				status_code,
				status_message,
				resource_attributes_json,
				span_attributes_json,
				events_json,
				links_json,
				scope_name,
				scope_version
			FROM rta_lake.traces
			WHERE %s
			ORDER BY start_time_unix_nano ASC
			LIMIT %d;
		`, whereStr, limit)
		return query, args
	}

	// Standard trace summary search mode (1 row per trace_id)
	limit := clampLimit(req.Limit, 100, 1000)
	query := fmt.Sprintf(`
		SELECT 
			trace_id,
			arg_min(service_name, (CASE WHEN parent_span_id IS NULL OR parent_span_id = '' THEN 0 ELSE 1 END, start_time_unix_nano)) AS root_service,
			arg_min(span_name, (CASE WHEN parent_span_id IS NULL OR parent_span_id = '' THEN 0 ELSE 1 END, start_time_unix_nano)) AS root_span_name,
			min(start_time_unix_nano) AS start_time_nano,
			round(max(duration_nano) / 1000000.0, 3) AS duration_ms,
			count(*) AS span_count,
			bool_or(status_code = 'ERROR') AS has_error
		FROM rta_lake.traces
		WHERE %s
		GROUP BY trace_id
		ORDER BY duration_ms DESC, start_time_nano DESC
		LIMIT %d;
	`, whereStr, limit)

	return query, args
}
