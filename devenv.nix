{
  pkgs,
  lib,
  config,
  inputs,
  ...
}:

{
  # Language support
  languages.go.enable = true;

  # Essential packages for development, validation, and benchmarking
  packages = with pkgs; [
    git
    duckdb
    seaweedfs
    golangci-lint
    gopls
    opentelemetry-collector-builder
    python3Packages.mkdocs-material
  ];

  # Tasks: reproducible development workflows and validation pipelines
  # https://devenv.sh/tasks/
  tasks = {
    "docs:build" = {
      description = "Build documentation with MkDocs in strict mode";
      exec = "mkdocs build --strict";
    };
    "docs:serve" = {
      description = "Serve documentation locally with live reloading";
      exec = "mkdocs serve -a 127.0.0.1:8000";
    };
    "collector:build" = {
      description = "Build the custom rta-collector distribution via OCB";
      exec = "ocb --config collector/builder-config.yaml";
    };
    "test:unit" = {
      description = "Run Go unit and race detection tests";
      exec = "go test -v -race ./exporter/parquetexporter/...";
    };
    "code:lint" = {
      description = "Run golangci-lint static analysis";
      exec = "cd exporter/parquetexporter && golangci-lint run ./...";
    };
    "check:all" = {
      description = "Run both linter and unit tests";
      after = [ "code:lint" "test:unit" ];
    };
    "telemetry:traces" = {
      description = "Generate 10,000 synthetic traces via telemetrygen";
      exec = "go run github.com/open-telemetry/opentelemetry-collector-contrib/cmd/telemetrygen@v0.119.0 traces --otlp-endpoint localhost:4317 --otlp-insecure --traces 10000";
    };
    "telemetry:metrics" = {
      description = "Generate 5,000 synthetic metrics via telemetrygen";
      exec = "go run github.com/open-telemetry/opentelemetry-collector-contrib/cmd/telemetrygen@v0.119.0 metrics --otlp-endpoint localhost:4317 --otlp-insecure --metrics 5000";
    };
    "telemetry:all" = {
      description = "Generate both synthetic traces and metrics";
      after = [ "telemetry:traces" "telemetry:metrics" ];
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
    "verify:all" = {
      description = "Validate both traces and metrics Parquet files with DuckDB";
      after = [ "verify:traces" "verify:metrics" ];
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
  };

  # Background processes managed by devenv up
  processes = {
    docs.exec = "mkdocs serve -a 127.0.0.1:8000";
    seaweedfs.exec = "weed server -s3 -dir=/tmp/weed_data -s3.port=8333";
  };

  env = {
    CGO_ENABLED = "0";
    AWS_ENDPOINT_URL = "http://127.0.0.1:8333";
    AWS_ACCESS_KEY_ID = "any";
    AWS_SECRET_ACCESS_KEY = "any";
    AWS_REGION = "us-east-1";
  };

  enterShell = ''
    echo "=== RTA Dev Environment Loaded ==="
    go version
    duckdb -dark-mode --version
  '';
}
