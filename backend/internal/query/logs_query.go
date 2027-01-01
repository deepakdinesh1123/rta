package query

import (
	"fmt"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
)

// BuildLogsQuery generates SQL for searching, filtering, severity aggregation, and tailing logs.
func BuildLogsQuery(req api.LogsQueryRequest) (string, []any) {
	w := newWhere().
		timeRange("timestamp_unix_nano", req.TimeRange).
		in("service_name", req.Services, false).
		in("severity_text", req.Severity, true).
		ilikeAny([]string{"body_string", "log_attributes_json"}, req.SearchQuery).
		eq("trace_id", req.TraceId)

	whereStr, args := w.build()

	// Severity distribution aggregation mode
	if req.AggregateBy != nil && string(*req.AggregateBy) == "severity" {
		query := fmt.Sprintf(`
			SELECT 
				severity_text,
				count(*) AS count
			FROM rta_lake.logs
			WHERE %s
			GROUP BY severity_text
			ORDER BY count DESC;
		`, whereStr)
		return query, args
	}

	// Standard log records mode
	limit := clampLimit(req.Limit, 250, 2000)
	query := fmt.Sprintf(`
		SELECT
			timestamp_unix_nano,
			strftime(to_timestamp(timestamp_unix_nano / 1000000000.0), '%%Y-%%m-%%d %%H:%%M:%%S') AS formatted_time,
			severity_number,
			severity_text,
			service_name,
			body_string,
			body_json,
			trace_id,
			span_id,
			log_attributes_json,
			resource_attributes_json,
			scope_name,
			scope_version
		FROM rta_lake.logs
		WHERE %s
		ORDER BY timestamp_unix_nano DESC
		LIMIT %d;
	`, whereStr, limit)

	return query, args
}
