{ pkgs, ... }:

{
  languages.go.enable = true;

  packages = with pkgs; [
    golangci-lint
    gopls
    oapi-codegen
    duckdb
    seaweedfs
  ];

  env = {
    CGO_ENABLED = "1";
  };

  tasks = {
    "api:generate" = {
      description = "Generate Go Chi server and models from api/openapi.yaml using oapi-codegen";
      exec = "mkdir -p backend/internal/api && oapi-codegen -package api -generate types,chi-server,spec -o backend/internal/api/api.gen.go api/openapi.yaml";
    };

    "backend:build" = {
      description = "Compile the RTA Backend Service binary";
      exec = "cd backend && go build -v -o ../dist/rta-backend ./cmd/server";
    };

    "backend:run" = {
      description = "Run the compiled RTA Backend Service";
      exec = "./dist/rta-backend";
    };

    "test:unit" = {
      description = "Run Go unit and race detection tests";
      exec = "cd backend && go test -v -race ./internal/...";
    };

    "test:integration" = {
      description = "Run Go end-to-end integration tests";
      exec = "cd backend && go test -v -race ./test/integration/...";
    };

    "code:lint" = {
      description = "Run golangci-lint static analysis";
      exec = "cd backend && golangci-lint run ./...";
    };

    "check:all" = {
      description = "Run linter, unit tests, and integration tests";
      after = [ "code:lint" "test:unit" "test:integration" ];
    };

    "telemetry:generate" = {
      description = "Generate realistic traces, metrics, and logs";
      exec = "cd cmd/telemetrygen && go run .";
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
          FROM read_parquet('s3://rta-telemetry/**/traces/**/*.parquet') 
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
          SELECT service_name, count(*) AS total_points 
          FROM read_parquet('s3://rta-telemetry/**/metrics/**/*.parquet') 
          GROUP BY service_name;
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
          SELECT service_name, count(*) AS total_logs 
          FROM read_parquet('s3://rta-telemetry/**/logs/**/*.parquet') 
          GROUP BY service_name;
        "
      '';
    };
  };
}

