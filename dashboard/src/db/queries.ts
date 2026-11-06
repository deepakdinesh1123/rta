import { DEFAULT_BACKEND_URL } from '../config';

export type TimeRangePreset = '15m' | '1h' | '2h' | '6h' | '24h' | '7d' | '14d' | 'all' | 'custom';

export interface TimeRangeFilter {
  preset: TimeRangePreset;
  customStart?: string | null; // e.g. "2026-10-21T12:00"
  customEnd?: string | null;   // e.g. "2026-10-21T16:00"
}

export interface QueryFilters {
  service?: string;
  timeWindowSeconds?: number;
  statusCode?: string;
  search?: string;
  minDurationMs?: number;
  maxDurationMs?: number;
  limit?: number;
}

export type ParquetSource = string | string[];

/**
 * Builds DuckDB read_parquet SQL expression from proxy URL(s).
 */
export function toReadParquetSql(source: ParquetSource, defaultSignal = 'traces'): string {
  if (Array.isArray(source)) {
    if (source.length === 0) {
      // Stub fallback if empty array is passed
      return `read_parquet('${DEFAULT_BACKEND_URL}/api/v1/storage/${defaultSignal}/*.parquet')`;
    }
    if (source.length === 1) {
      return `read_parquet('${source[0]}')`;
    }
    return `read_parquet(${JSON.stringify(source)})`;
  }
  return `read_parquet('${source}')`;
}

export function buildTimeWhereClause(
  timeFilter?: TimeRangeFilter,
  columnName = 'start_time_unix_nano'
): string | null {
  if (!timeFilter || timeFilter.preset === 'all') {
    return null;
  }

  if (timeFilter.preset === 'custom') {
    const parts: string[] = [];
    if (timeFilter.customStart) {
      parts.push(`to_timestamp(${columnName} / 1000000000.0) >= '${timeFilter.customStart.replace('T', ' ')}'::timestamp`);
    }
    if (timeFilter.customEnd) {
      parts.push(`to_timestamp(${columnName} / 1000000000.0) <= '${timeFilter.customEnd.replace('T', ' ')}'::timestamp`);
    }
    return parts.length > 0 ? parts.join(' AND ') : null;
  }

  const intervalMap: Record<string, string> = {
    '15m': '15 minute',
    '1h': '1 hour',
    '2h': '2 hour',
    '6h': '6 hour',
    '24h': '24 hour',
    '7d': '7 day',
    '14d': '14 day',
  };

  const interval = intervalMap[timeFilter.preset];
  if (!interval) return null;

  return `to_timestamp(${columnName} / 1000000000.0) >= now()::TIMESTAMP - INTERVAL '${interval}'`;
}

export const queries = {
  // System overview high-level stats
  fetchSystemStats: (timeFilter?: TimeRangeFilter, source: ParquetSource = []) => {
    const timeClause = buildTimeWhereClause(timeFilter, 'start_time_unix_nano');
    const whereStr = timeClause ? `WHERE ${timeClause}` : '';
    return `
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
      FROM ${toReadParquetSql(source, 'traces')}
      ${whereStr};
    `;
  },

  // APM RED Metrics per service (Rate, Errors, Duration)
  fetchServicesRED: (timeFilter?: TimeRangeFilter, source: ParquetSource = []) => {
    const timeClause = buildTimeWhereClause(timeFilter, 'start_time_unix_nano');
    const whereStr = timeClause ? `WHERE ${timeClause}` : '';
    return `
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
      FROM ${toReadParquetSql(source, 'traces')}
      ${whereStr}
      GROUP BY service_name
      ORDER BY total_spans DESC;
    `;
  },

  // Throughput and error rate time bucketed for dashboard charts
  fetchThroughputTimeline: (service = 'ALL', timeFilter?: TimeRangeFilter, source: ParquetSource = []) => {
    const whereClauses: string[] = [];
    if (service && service !== 'ALL') {
      whereClauses.push(`service_name = '${service}'`);
    }
    const timeClause = buildTimeWhereClause(timeFilter, 'start_time_unix_nano');
    if (timeClause) {
      whereClauses.push(timeClause);
    }
    const whereStr = whereClauses.length > 0 ? `WHERE ${whereClauses.join(' AND ')}` : '';

    let bucketInterval = "INTERVAL '1 hour'";
    if (timeFilter?.preset === '15m' || timeFilter?.preset === '1h' || timeFilter?.preset === '2h') {
      bucketInterval = "INTERVAL '1 minute'";
    } else if (timeFilter?.preset === '6h' || timeFilter?.preset === '24h') {
      bucketInterval = "INTERVAL '15 minute'";
    }

    return `
      SELECT 
        time_bucket(${bucketInterval}, to_timestamp(start_time_unix_nano / 1000000000.0)) AS time_window,
        service_name,
        count(*) AS span_count,
        count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_count,
        round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms,
        round(max(duration_nano) / 1000000.0, 2) AS max_duration_ms
      FROM ${toReadParquetSql(source, 'traces')}
      ${whereStr}
      GROUP BY 1, 2
      ORDER BY 1 ASC
      LIMIT 300;
    `;
  },

  // Top operations ranking
  fetchTopOperations: (service = 'ALL', timeFilter?: TimeRangeFilter, source: ParquetSource = []) => {
    const whereClauses: string[] = [];
    if (service && service !== 'ALL') {
      whereClauses.push(`service_name = '${service}'`);
    }
    const timeClause = buildTimeWhereClause(timeFilter, 'start_time_unix_nano');
    if (timeClause) {
      whereClauses.push(timeClause);
    }
    const whereStr = whereClauses.length > 0 ? `WHERE ${whereClauses.join(' AND ')}` : '';

    return `
      SELECT 
        span_name,
        service_name,
        count(*) AS call_count,
        round(avg(duration_nano) / 1000000.0, 2) AS avg_duration_ms,
        round(quantile_cont(duration_nano, 0.95) / 1000000.0, 2) AS p95_duration_ms,
        round(max(duration_nano) / 1000000.0, 2) AS max_duration_ms,
        count(CASE WHEN status_code = 'ERROR' THEN 1 END) AS error_count
      FROM ${toReadParquetSql(source, 'traces')}
      ${whereStr}
      GROUP BY span_name, service_name
      ORDER BY max_duration_ms DESC, call_count DESC
      LIMIT 15;
    `;
  },

  // Fetch summary trace list with rich filters
  fetchTraceSummaries: (filters: QueryFilters = {}, timeFilter?: TimeRangeFilter, source: ParquetSource = []) => {
    const whereClauses = ["1=1"];

    if (filters.service && filters.service !== 'ALL') {
      whereClauses.push(`service_name = '${filters.service}'`);
    }

    if (filters.statusCode && filters.statusCode !== 'ALL') {
      if (filters.statusCode === 'ERROR') {
        whereClauses.push(`status_code = 'ERROR'`);
      } else if (filters.statusCode === 'OK') {
        whereClauses.push(`status_code != 'ERROR'`);
      }
    }

    if (filters.search && filters.search.trim()) {
      const q = filters.search.trim().replace(/'/g, "''");
      whereClauses.push(`(span_name ILIKE '%${q}%' OR trace_id ILIKE '%${q}%' OR service_name ILIKE '%${q}%')`);
    }

    if (filters.minDurationMs !== undefined && filters.minDurationMs > 0) {
      whereClauses.push(`(duration_nano / 1000000.0) >= ${filters.minDurationMs}`);
    }

    if (filters.maxDurationMs !== undefined && filters.maxDurationMs > 0) {
      whereClauses.push(`(duration_nano / 1000000.0) <= ${filters.maxDurationMs}`);
    }

    const timeClause = buildTimeWhereClause(timeFilter, 'start_time_unix_nano');
    if (timeClause) {
      whereClauses.push(timeClause);
    }

    const whereStr = whereClauses.join(' AND ');
    const limit = filters.limit || 100;

    return `
      SELECT 
        trace_id,
        service_name AS root_service,
        span_name AS root_span_name,
        min(start_time_unix_nano) AS start_time_nano,
        max(duration_nano) / 1000000.0 AS duration_ms,
        count(*) AS span_count,
        bool_or(status_code = 'ERROR') AS has_error
      FROM ${toReadParquetSql(source, 'traces')}
      WHERE ${whereStr}
      GROUP BY trace_id, service_name, span_name
      ORDER BY duration_ms DESC, start_time_nano DESC
      LIMIT ${limit};
    `;
  },

  // Fetch all spans for a specific trace waterfall
  fetchTraceSpans: (traceId: string, source: ParquetSource = []) => `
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
    FROM ${toReadParquetSql(source, 'traces')}
    WHERE trace_id = '${traceId}'
    ORDER BY start_time_unix_nano ASC;
  `,

  // Fetch duration distribution for histogram with discrete logarithmic APM buckets
  fetchLatencyDistribution: (service = 'ALL', timeFilter?: TimeRangeFilter, source: ParquetSource = []) => {
    const whereClauses: string[] = [];
    if (service && service !== 'ALL') {
      whereClauses.push(`service_name = '${service}'`);
    }
    const timeClause = buildTimeWhereClause(timeFilter, 'start_time_unix_nano');
    if (timeClause) {
      whereClauses.push(timeClause);
    }
    const whereStr = whereClauses.length > 0 ? `WHERE ${whereClauses.join(' AND ')}` : '';

    return `
      SELECT 
        CASE 
          WHEN duration_nano / 1000000.0 < 5 THEN 1
          WHEN duration_nano / 1000000.0 < 10 THEN 2
          WHEN duration_nano / 1000000.0 < 25 THEN 3
          WHEN duration_nano / 1000000.0 < 50 THEN 4
          WHEN duration_nano / 1000000.0 < 100 THEN 5
          WHEN duration_nano / 1000000.0 < 250 THEN 6
          WHEN duration_nano / 1000000.0 < 500 THEN 7
          WHEN duration_nano / 1000000.0 < 1000 THEN 8
          WHEN duration_nano / 1000000.0 < 2500 THEN 9
          WHEN duration_nano / 1000000.0 < 5000 THEN 10
          WHEN duration_nano / 1000000.0 < 10000 THEN 11
          ELSE 12
        END AS bucket_order,
        CASE 
          WHEN duration_nano / 1000000.0 < 5 THEN '< 5ms'
          WHEN duration_nano / 1000000.0 < 10 THEN '5-10ms'
          WHEN duration_nano / 1000000.0 < 25 THEN '10-25ms'
          WHEN duration_nano / 1000000.0 < 50 THEN '25-50ms'
          WHEN duration_nano / 1000000.0 < 100 THEN '50-100ms'
          WHEN duration_nano / 1000000.0 < 250 THEN '100-250ms'
          WHEN duration_nano / 1000000.0 < 500 THEN '250-500ms'
          WHEN duration_nano / 1000000.0 < 1000 THEN '500m-1s'
          WHEN duration_nano / 1000000.0 < 2500 THEN '1-2.5s'
          WHEN duration_nano / 1000000.0 < 5000 THEN '2.5-5s'
          WHEN duration_nano / 1000000.0 < 10000 THEN '5-10s'
          ELSE '> 10s'
        END AS bucket_label,
        CASE 
          WHEN duration_nano / 1000000.0 < 5 THEN 0.0
          WHEN duration_nano / 1000000.0 < 10 THEN 5.0
          WHEN duration_nano / 1000000.0 < 25 THEN 10.0
          WHEN duration_nano / 1000000.0 < 50 THEN 25.0
          WHEN duration_nano / 1000000.0 < 100 THEN 50.0
          WHEN duration_nano / 1000000.0 < 250 THEN 100.0
          WHEN duration_nano / 1000000.0 < 500 THEN 250.0
          WHEN duration_nano / 1000000.0 < 1000 THEN 500.0
          WHEN duration_nano / 1000000.0 < 2500 THEN 1000.0
          WHEN duration_nano / 1000000.0 < 5000 THEN 2500.0
          WHEN duration_nano / 1000000.0 < 10000 THEN 5000.0
          ELSE 10000.0
        END AS min_ms,
        CASE 
          WHEN duration_nano / 1000000.0 < 5 THEN 5.0
          WHEN duration_nano / 1000000.0 < 10 THEN 10.0
          WHEN duration_nano / 1000000.0 < 25 THEN 25.0
          WHEN duration_nano / 1000000.0 < 50 THEN 50.0
          WHEN duration_nano / 1000000.0 < 100 THEN 100.0
          WHEN duration_nano / 1000000.0 < 250 THEN 250.0
          WHEN duration_nano / 1000000.0 < 500 THEN 500.0
          WHEN duration_nano / 1000000.0 < 1000 THEN 1000.0
          WHEN duration_nano / 1000000.0 < 2500 THEN 2500.0
          WHEN duration_nano / 1000000.0 < 5000 THEN 5000.0
          WHEN duration_nano / 1000000.0 < 10000 THEN 10000.0
          ELSE 999999.0
        END AS max_ms,
        status_code,
        count(*) AS count
      FROM ${toReadParquetSql(source, 'traces')}
      ${whereStr}
      GROUP BY 1, 2, 3, 4, 5
      ORDER BY bucket_order ASC, status_code ASC;
    `;
  },

  // Fetch all available metric names
  fetchMetricNames: (service = 'ALL', timeFilter?: TimeRangeFilter, source: ParquetSource = []) => {
    const whereClauses: string[] = [];
    if (service && service !== 'ALL') {
      whereClauses.push(`service_name = '${service}'`);
    }
    const timeClause = buildTimeWhereClause(timeFilter, 'time_unix_nano');
    if (timeClause) {
      whereClauses.push(timeClause);
    }
    const whereStr = whereClauses.length > 0 ? `WHERE ${whereClauses.join(' AND ')}` : '';

    return `
      SELECT DISTINCT 
        metric_name,
        metric_type,
        metric_unit
      FROM ${toReadParquetSql(source, 'metrics')}
      ${whereStr}
      ORDER BY metric_name ASC;
    `;
  },

  // Fetch time-series data for a metric
  fetchMetricSeries: (metricName: string, service = 'ALL', timeFilter?: TimeRangeFilter, source: ParquetSource = []) => {
    const whereClauses = [`metric_name = '${metricName}'`];
    if (service && service !== 'ALL') {
      whereClauses.push(`service_name = '${service}'`);
    }
    const timeClause = buildTimeWhereClause(timeFilter, 'time_unix_nano');
    if (timeClause) {
      whereClauses.push(timeClause);
    }
    const whereStr = whereClauses.join(' AND ');

    let bucketInterval = "INTERVAL '1 hour'";
    if (timeFilter?.preset === '15m' || timeFilter?.preset === '1h' || timeFilter?.preset === '2h') {
      bucketInterval = "INTERVAL '1 minute'";
    } else if (timeFilter?.preset === '6h' || timeFilter?.preset === '24h') {
      bucketInterval = "INTERVAL '15 minute'";
    }

    return `
      SELECT 
        epoch(time_bucket(${bucketInterval}, to_timestamp(time_unix_nano / 1000000000.0))) * 1000 AS timestamp_ms,
        service_name,
        round(avg(coalesce(value_double, cast(value_int AS DOUBLE), histogram_sum, 0.0)), 2) AS value
      FROM ${toReadParquetSql(source, 'metrics')}
      WHERE ${whereStr}
      GROUP BY 1, 2
      ORDER BY timestamp_ms ASC
      LIMIT 1000;
    `;
  },

  // Fetch log records with multi-dimensional filtering
  fetchLogSummaries: (
    filters: { service?: string; severity?: string; search?: string; traceId?: string; limit?: number } = {},
    timeFilter?: TimeRangeFilter,
    source: ParquetSource = []
  ) => {
    const whereClauses = ["1=1"];

    if (filters.service && filters.service !== 'ALL') {
      whereClauses.push(`service_name = '${filters.service}'`);
    }

    if (filters.severity && filters.severity !== 'ALL') {
      whereClauses.push(`severity_text = '${filters.severity}'`);
    }

    if (filters.traceId && filters.traceId.trim()) {
      whereClauses.push(`trace_id = '${filters.traceId.trim()}'`);
    }

    if (filters.search && filters.search.trim()) {
      const q = filters.search.trim().replace(/'/g, "''");
      whereClauses.push(`(body_string ILIKE '%${q}%' OR service_name ILIKE '%${q}%' OR trace_id ILIKE '%${q}%')`);
    }

    const timeClause = buildTimeWhereClause(timeFilter, 'timestamp_unix_nano');
    if (timeClause) {
      whereClauses.push(timeClause);
    }

    const limit = filters.limit || 200;

    return `
      SELECT 
        timestamp_unix_nano,
        strftime(to_timestamp(timestamp_unix_nano / 1000000000.0)::TIMESTAMP, '%Y-%m-%d %H:%M:%S') AS formatted_time,
        severity_number,
        severity_text,
        service_name,
        body_string,
        body_json,
        trace_id,
        span_id,
        log_attributes_json,
        resource_attributes_json
      FROM ${toReadParquetSql(source, 'logs')}
      WHERE ${whereClauses.join(' AND ')}
      ORDER BY timestamp_unix_nano DESC
      LIMIT ${limit};
    `;
  },

  // Fetch severity breakdown counts for logs
  fetchLogSeverityDistribution: (
    service = 'ALL',
    timeFilter?: TimeRangeFilter,
    source: ParquetSource = []
  ) => {
    const whereClauses: string[] = [];
    if (service && service !== 'ALL') {
      whereClauses.push(`service_name = '${service}'`);
    }
    const timeClause = buildTimeWhereClause(timeFilter, 'timestamp_unix_nano');
    if (timeClause) {
      whereClauses.push(timeClause);
    }
    const whereStr = whereClauses.length > 0 ? `WHERE ${whereClauses.join(' AND ')}` : '';

    return `
      SELECT 
        severity_text,
        count(*) AS count
      FROM ${toReadParquetSql(source, 'logs')}
      ${whereStr}
      GROUP BY severity_text
      ORDER BY count DESC;
    `;
  },
};
