{
  pkgs,
  lib,
  config,
  inputs,
  ...
}:

{
  # Compose modular service environments
  # https://devenv.sh/composing-using-imports/
  imports = [
    ./docs/devenv.nix
    ./exporter/devenv.nix
    ./collector/devenv.nix
    ./dashboard/devenv.nix
  ];

  enterShell = ''
    echo "=== RTA Hermetic Dev Environment Loaded ==="
    go version
    duckdb -dark-mode --version
  '';
}
