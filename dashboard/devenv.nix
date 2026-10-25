{ pkgs, ... }:

{
  packages = with pkgs; [
    nodejs_22
    pnpm
  ];

  tasks = {
    "dashboard:install" = {
      description = "Install dashboard frontend dependencies using pnpm";
      exec = "cd dashboard && pnpm install";
    };
    "dashboard:dev" = {
      description = "Start dashboard Vite development server";
      exec = "cd dashboard && pnpm run dev";
    };
    "dashboard:build" = {
      description = "Build static production bundle for the dashboard";
      exec = "cd dashboard && pnpm run build";
    };
    "dashboard:typecheck" = {
      description = "Run TypeScript type check on dashboard";
      exec = "cd dashboard && pnpm run typecheck";
    };
    "playwright:open" = {
      description = "Open dashboard page using playwright-cli";
      exec = "cd dashboard && pnpm exec playwright-cli open http://localhost:3000";
    };
    "playwright:screenshot" = {
      description = "Take screenshot of current page using playwright-cli";
      exec = "cd dashboard && pnpm exec playwright-cli screenshot";
    };
    "playwright:close" = {
      description = "Close active playwright-cli browser session";
      exec = "cd dashboard && pnpm exec playwright-cli close";
    };
    "playwright:capture" = {
      description = "One-shot automated capture of dashboard page and elements";
      exec = "cd dashboard && pnpm exec playwright-cli open http://localhost:3000 && pnpm exec playwright-cli screenshot && pnpm exec playwright-cli close";
    };
  };
}

