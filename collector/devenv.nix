{ pkgs, ... }:

{
  packages = with pkgs; [
    opentelemetry-collector-builder
    duckdb
    seaweedfs
  ];

  tasks = {
    "telemetry:generate" = {
      description = "Generate 14 days of realistic traces, metrics, and logs with incident";
      exec = "cd cmd/telemetrygen && go run .";
    };
    "collector:build" = {
      description = "Build the custom rta-collector distribution via OCB";
      exec = "GOWORK=off ocb --config collector/builder-config.yaml";
    };
    "verify:traces" = {
      description = "Inspect and validate trace Parquet files using DuckDB";
      exec = ''
        duckdb -dark-mode -c "SELECT service_name, count(*) AS total_spans FROM read_parquet('output/traces/*.parquet') GROUP BY service_name;"
      '';
    };
    "verify:metrics" = {
      description = "Inspect and validate metric Parquet files using DuckDB";
      exec = ''
        duckdb -dark-mode -c "SELECT service_name, metric_name, count(*) AS total_points FROM read_parquet('output/metrics/*.parquet') GROUP BY service_name, metric_name;"
      '';
    };
    "verify:logs" = {
      description = "Inspect and validate log Parquet files using DuckDB";
      exec = ''
        duckdb -dark-mode -c "SELECT service_name, severity_text, count(*) AS total_logs FROM read_parquet('output/logs/*.parquet') GROUP BY service_name, severity_text;"
      '';
    };
    "verify:all" = {
      description = "Validate traces, metrics, and logs Parquet files with DuckDB";
      after = [ "verify:traces" "verify:metrics" "verify:logs" ];
    };
    "verify:s3:traces" = {
      description = "Query and validate trace Parquet files stored in S3 (SeaweedFS) via DuckDB";
      exec = ''
        duckdb -dark-mode -c "
          INSTALL httpfs; LOAD httpfs;
          SET s3_endpoint='127.0.0.1:8333';
          SET s3_use_ssl=false;
          SET s3_url_style='path';
          SELECT service_name, count(*) AS total_spans 
          FROM read_parquet('s3://rta-telemetry/traces/**/*.parquet') 
          GROUP BY service_name;
        "
      '';
    };
    "verify:s3:metrics" = {
      description = "Query and validate metric Parquet files stored in S3 (SeaweedFS) via DuckDB";
      exec = ''
        duckdb -dark-mode -c "
          INSTALL httpfs; LOAD httpfs;
          SET s3_endpoint='127.0.0.1:8333';
          SET s3_use_ssl=false;
          SET s3_url_style='path';
          SELECT service_name, metric_name, count(*) AS total_points 
          FROM read_parquet('s3://rta-telemetry/metrics/**/*.parquet') 
          GROUP BY service_name, metric_name;
        "
      '';
    };
    "verify:s3:logs" = {
      description = "Query and validate log Parquet files stored in S3 (SeaweedFS) via DuckDB";
      exec = ''
        duckdb -dark-mode -c "
          INSTALL httpfs; LOAD httpfs;
          SET s3_endpoint='127.0.0.1:8333';
          SET s3_use_ssl=false;
          SET s3_url_style='path';
          SELECT service_name, severity_text, count(*) AS total_logs 
          FROM read_parquet('s3://rta-telemetry/logs/**/*.parquet') 
          GROUP BY service_name, severity_text;
        "
      '';
    };
  };

  env = {
    CGO_ENABLED = "0";
    AWS_ENDPOINT_URL = "http://127.0.0.1:8333";
    AWS_REGION = "us-east-1";
  };
}
