package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/app"
	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/repository"
	"go.uber.org/zap"
)

func main() {
	installExtensions := flag.Bool("install-extensions", false, "Pre-install required DuckDB extensions and exit")
	flag.Parse()

	if *installExtensions {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := repository.InstallDuckDBExtensions(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "failed to pre-install DuckDB extensions: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("DuckDB extensions pre-installed successfully.")
		return
	}

	// 1. Load Configuration
	cfg := config.LoadConfig()

	// 2. Structured Logger (toggled via ENV: development/dev vs production)
	var (
		logger *zap.Logger
		err    error
	)
	envLower := strings.ToLower(strings.TrimSpace(cfg.Env))
	if envLower == "dev" {
		logger, err = zap.NewDevelopment()
	} else {
		logger, err = zap.NewProduction()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize zap logger: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = logger.Sync() }()

	logger.Info("Starting RTA Backend Service",
		zap.String("env", cfg.Env),
		zap.String("host", cfg.Host),
		zap.Int("port", cfg.Port),
		zap.String("db_driver", cfg.DB.Driver),
		zap.String("db_dsn", cfg.DB.RedactedDSN()),
		zap.String("s3_endpoint", cfg.S3.Endpoint),
		zap.String("s3_bucket", cfg.S3.Bucket),
	)

	// 3. Signal-aware root context for startup and graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 4. Initialize Application with all database, storage, and domain services
	application, err := app.New(ctx, cfg, logger)
	if err != nil {
		logger.Fatal("Application initialization failed", zap.Error(err))
	}

	// 5. Start HTTP Server in background goroutine
	go func() {
		if err := application.Start(); err != nil {
			logger.Fatal("HTTP server failed", zap.Error(err))
		}
	}()

	// 6. Wait for Termination Signal
	<-ctx.Done()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := application.Shutdown(shutdownCtx); err != nil {
		logger.Error("Shutdown encountered error", zap.Error(err))
	}
}
