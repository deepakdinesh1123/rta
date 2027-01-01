package query

import (
	"fmt"
	"strings"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
)

// BuildMetricsQuery generates SQL for time-series rollups or available metric catalog discovery.
func BuildMetricsQuery(req api.MetricsQueryRequest) (string, []any) {
	w := newWhere().
		timeRange("time_unix_nano", req.TimeRange).
		in("service_name", req.Services, false)

	whereStr, args := w.build()

	// Catalog discovery mode: if no metric_name specified, list unique available metrics
	if req.MetricName == nil || strings.TrimSpace(*req.MetricName) == "" {
		query := fmt.Sprintf(`
			SELECT
				metric_name,
				any_value(metric_type) AS metric_type,
				coalesce(max(nullif(metric_unit, '')), '') AS metric_unit
			FROM rta_lake.metrics
			WHERE %s
			GROUP BY metric_name
			ORDER BY metric_name ASC;
		`, whereStr)
		return query, args
	}

	// Time-series rollups for a specific metric
	stepSeconds := int64(60)
	if req.StepSeconds != nil && *req.StepSeconds > 0 {
		stepSeconds = int64(*req.StepSeconds)
	}

	// Prepend step arguments for time bucketing: ((time_unix_nano // 1000000000 // ?) * ? * 1000)::BIGINT
	rollupArgs := make([]any, 0, len(args)+3)
	rollupArgs = append(rollupArgs, stepSeconds, stepSeconds)
	rollupArgs = append(rollupArgs, args...)
	rollupArgs = append(rollupArgs, *req.MetricName)

	limit := clampLimit(req.Limit, 2000, 5000)

	const valExpr = "coalesce(value_double, cast(value_int AS DOUBLE), histogram_sum, 0.0)"

	// Two-stage (Time -> Space) aggregation matching SigNoz/Datadog/Prometheus semantics:
	//   Stage 1 (Time, per unique series per bucket):
	//     - Monotonic cumulative counters: sum of reset-aware positive deltas (increase per bucket)
	//     - Monotonic delta counters: sum of deltas in bucket
	//     - Gauges / Histograms / Non-monotonic UpDownCounters: min/max/avg per series per bucket
	//       (never multiplying by scrape frequency)
	//   Stage 2 (Space, across series per bucket & service_name):
	//     - Applies the requested spatial aggregation (sum/avg/min/max/count).
	aggName := ""
	if req.Aggregation != nil {
		aggName = strings.ToLower(strings.TrimSpace(string(*req.Aggregation)))
	}

	gaugeTimeAgg := "avg(val)"
	spaceAgg := "CASE WHEN bool_or(is_counter) THEN sum(series_val) ELSE avg(series_val) END"
	switch aggName {
	case "avg":
		gaugeTimeAgg = "avg(val)"
		spaceAgg = "avg(series_val)"
	case "sum":
		gaugeTimeAgg = "avg(val)"
		spaceAgg = "sum(series_val)"
	case "min":
		gaugeTimeAgg = "min(val)"
		spaceAgg = "min(series_val)"
	case "max":
		gaugeTimeAgg = "max(val)"
		spaceAgg = "max(series_val)"
	case "count":
		gaugeTimeAgg = "avg(val)"
		spaceAgg = "cast(sum(series_pts) AS DOUBLE)"
	}

	query := fmt.Sprintf(`
		WITH raw_points AS (
			SELECT
				((time_unix_nano // 1000000000 // ?) * ? * 1000)::BIGINT AS timestamp_ms,
				time_unix_nano,
				service_name,
				resource_attributes_json,
				metric_attributes_json,
				%s AS val,
				(upper(metric_type) IN ('SUM', 'COUNTER') AND coalesce(is_monotonic, false)) AS is_counter,
				(upper(metric_type) IN ('SUM', 'COUNTER')
					AND coalesce(is_monotonic, false)
					AND upper(coalesce(aggregation_temporality, 'CUMULATIVE')) != 'DELTA') AS is_cumulative_counter
			FROM rta_lake.metrics
			WHERE %s AND metric_name = ?
		),
		with_deltas AS (
			SELECT
				timestamp_ms,
				service_name,
				resource_attributes_json,
				metric_attributes_json,
				val,
				is_counter,
				is_cumulative_counter,
				CASE
					WHEN NOT is_cumulative_counter THEN val
					ELSE CASE
						WHEN lag(val) OVER (
							PARTITION BY service_name, resource_attributes_json, metric_attributes_json
							ORDER BY time_unix_nano
						) IS NULL THEN NULL
						WHEN val >= lag(val) OVER (
							PARTITION BY service_name, resource_attributes_json, metric_attributes_json
							ORDER BY time_unix_nano
						) THEN val - lag(val) OVER (
							PARTITION BY service_name, resource_attributes_json, metric_attributes_json
							ORDER BY time_unix_nano
						)
						ELSE val
					END
				END AS delta_val
			FROM raw_points
		),
		per_series AS (
			SELECT
				timestamp_ms,
				service_name,
				resource_attributes_json,
				metric_attributes_json,
				bool_or(is_counter) AS is_counter,
				CASE
					WHEN bool_or(is_cumulative_counter) THEN sum(delta_val)
					WHEN bool_or(is_counter) THEN sum(val)
					ELSE %s
				END AS series_val,
				count(*) AS series_pts
			FROM with_deltas
			GROUP BY 1, 2, 3, 4
		)
		SELECT
			timestamp_ms,
			service_name,
			round(%s, 6) AS value,
			sum(series_pts)::BIGINT AS point_count
		FROM per_series
		WHERE series_val IS NOT NULL
		GROUP BY 1, 2
		ORDER BY timestamp_ms ASC
		LIMIT %d;
	`, valExpr, whereStr, gaugeTimeAgg, spaceAgg, limit)

	return query, rollupArgs
}
