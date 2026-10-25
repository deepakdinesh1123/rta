{ pkgs, ... }:

{
  packages = with pkgs; [
    python3Packages.mkdocs-material
  ];

  tasks = {
    "docs:build" = {
      description = "Build documentation with MkDocs in strict mode";
      exec = "mkdocs build --strict";
    };
    "docs:serve" = {
      description = "Serve documentation locally with live reloading";
      exec = "mkdocs serve -a 127.0.0.1:8000";
    };
  };
}

