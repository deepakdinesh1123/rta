export interface TraceSpanRow {
  schema_version: number;
  trace_id: string;
  span_id: string;
  parent_span_id: string | null;
  service_name: string;
  span_name: string;
  start_time_unix_nano: bigint | number;
  end_time_unix_nano: bigint | number;
  duration_nano: bigint | number;
  span_kind: 'SERVER' | 'CLIENT' | 'PRODUCER' | 'CONSUMER' | 'INTERNAL' | 'UNSPECIFIED';
  status_code: 'OK' | 'ERROR' | 'UNSET';
  status_message: string | null;
  resource_attributes_json: string;
  span_attributes_json: string;
  events_json: string | null;
  links_json: string | null;
  scope_name: string | null;
  scope_version: string | null;
}

export interface MetricPointRow {
  schema_version: number;
  metric_name: string;
  metric_description: string | null;
  metric_unit: string | null;
  metric_type: 'GAUGE' | 'SUM' | 'HISTOGRAM' | 'EXP_HISTOGRAM' | 'SUMMARY';
  time_unix_nano: bigint | number;
  start_time_unix_nano: bigint | number | null;
  value_double: number | null;
  value_int: bigint | number | null;
  service_name: string;
  resource_attributes_json: string;
  metric_attributes_json: string;
  is_monotonic: boolean | null;
  aggregation_temporality: string | null;
  histogram_count: bigint | number | null;
  histogram_sum: number | null;
  histogram_min: number | null;
  histogram_max: number | null;
  histogram_bucket_counts_json: string | null;
  histogram_explicit_bounds_json: string | null;
  scope_name: string | null;
  scope_version: string | null;
}

export interface TraceSummary {
  trace_id: string;
  root_service: string;
  root_span_name: string;
  start_time_nano: number;
  duration_ms: number;
  span_count: number;
  has_error: boolean;
}

export interface SpanDetailNode {
  span: TraceSpanRow;
  depth: number;
  children: SpanDetailNode[];
}

export interface LogRecordRow {
  timestamp_unix_nano: bigint | number;
  formatted_time: string;
  severity_number: number;
  severity_text: string;
  service_name: string;
  body_string: string;
  body_json: string | null;
  trace_id: string | null;
  span_id: string | null;
  log_attributes_json: string;
  resource_attributes_json: string;
}


