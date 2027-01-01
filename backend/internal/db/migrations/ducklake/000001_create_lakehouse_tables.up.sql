-- Up migration for DuckLake lakehouse tables
CREATE TABLE IF NOT EXISTS rta_lake.traces (
    schema_version INTEGER,
    trace_id VARCHAR,
    span_id VARCHAR,
    parent_span_id VARCHAR,
    service_name VARCHAR,
    span_name VARCHAR,
    start_time_unix_nano BIGINT,
    end_time_unix_nano BIGINT,
    duration_nano BIGINT,
    span_kind VARCHAR,
    status_code VARCHAR,
    status_message VARCHAR,
    resource_attributes_json VARCHAR,
    span_attributes_json VARCHAR,
    events_json VARCHAR,
    links_json VARCHAR,
    scope_name VARCHAR,
    scope_version VARCHAR
);
ALTER TABLE rta_lake.traces SET PARTITIONED BY (service_name);

CREATE TABLE IF NOT EXISTS rta_lake.metrics (
    schema_version INTEGER,
    metric_name VARCHAR,
    metric_description VARCHAR,
    metric_unit VARCHAR,
    metric_type VARCHAR,
    time_unix_nano BIGINT,
    start_time_unix_nano BIGINT,
    value_double DOUBLE,
    value_int BIGINT,
    service_name VARCHAR,
    resource_attributes_json VARCHAR,
    metric_attributes_json VARCHAR,
    is_monotonic BOOLEAN,
    aggregation_temporality VARCHAR,
    histogram_count UBIGINT,
    histogram_sum DOUBLE,
    histogram_min DOUBLE,
    histogram_max DOUBLE,
    histogram_bucket_counts_json VARCHAR,
    histogram_explicit_bounds_json VARCHAR,
    scope_name VARCHAR,
    scope_version VARCHAR
);
ALTER TABLE rta_lake.metrics SET PARTITIONED BY (service_name);

CREATE TABLE IF NOT EXISTS rta_lake.logs (
    schema_version INTEGER,
    timestamp_unix_nano BIGINT,
    observed_timestamp_unix_nano BIGINT,
    severity_number INTEGER,
    severity_text VARCHAR,
    body_string VARCHAR,
    body_json VARCHAR,
    service_name VARCHAR,
    trace_id VARCHAR,
    span_id VARCHAR,
    trace_flags UINTEGER,
    resource_attributes_json VARCHAR,
    log_attributes_json VARCHAR,
    scope_name VARCHAR,
    scope_version VARCHAR,
    scope_attributes_json VARCHAR,
    body_tokens VARCHAR[]
);
ALTER TABLE rta_lake.logs ADD COLUMN IF NOT EXISTS body_tokens VARCHAR[];
ALTER TABLE rta_lake.logs SET PARTITIONED BY (service_name);
