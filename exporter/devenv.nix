{ pkgs, ... }:

{
  languages.go.enable = true;

  packages = with pkgs; [
    golangci-lint
    gopls
  ];

  env = {
    CGO_ENABLED = "0";
  };

  tasks = {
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
  };
}

