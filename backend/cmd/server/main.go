package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/db"
	"github.com/deepakdinesh1123/rta/backend/internal/handler"
	"github.com/deepakdinesh1123/rta/backend/internal/router"
	rtaS3 "github.com/deepakdinesh1123/rta/backend/internal/s3"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
	"go.uber.org/zap"
)

func main() {
	// Initialize structured logger
	logger, err := zap.NewDevelopment()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize zap logger: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = logger.Sync() }()

	// Load configuration
	cfg := config.LoadConfig()
	logger.Info("Starting RTA Backend Service",
		zap.String("host", cfg.Host),
		zap.Int("port", cfg.Port),
		zap.String("db_driver", cfg.DB.Driver),
		zap.String("db_dsn", cfg.DB.DSN),
		zap.String("s3_endpoint", cfg.S3.Endpoint),
		zap.String("s3_bucket", cfg.S3.Bucket),
		zap.Int("footer_cache_size", cfg.FooterCacheSize),
	)

	// Ensure local spool and output directories exist
	if err := os.MkdirAll(cfg.SpoolDir, 0o755); err != nil {
		logger.Fatal("Failed to create spool directory", zap.String("dir", cfg.SpoolDir), zap.Error(err))
	}
	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		logger.Fatal("Failed to create output directory", zap.String("dir", cfg.OutputDir), zap.Error(err))
	}

	// Initialize Database Layer (SQLite or Postgres based on config)
	database, err := db.Open(cfg.DB.Driver, cfg.DB.DSN)
	if err != nil {
		logger.Fatal("Failed to initialize database",
			zap.String("driver", cfg.DB.Driver),
			zap.String("dsn", cfg.DB.DSN),
			zap.Error(err),
		)
	}
	defer func() { _ = database.Close() }()

	// Verify database connectivity on startup; shutdown if unreachable
	dbPingCtx, dbPingCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dbPingCancel()
	if err := database.Ping(dbPingCtx); err != nil {
		logger.Fatal("Database connectivity check failed on startup, shutting down",
			zap.String("driver", cfg.DB.Driver),
			zap.Error(err),
		)
	}
	logger.Info("Database connectivity verified and migrations applied",
		zap.String("driver", database.Driver()),
	)

	// Initialize S3 Client
	s3Client := rtaS3.NewClient(cfg)

	// Initialize Footer Cache
	footerCache, err := service.NewFooterCache(cfg.FooterCacheSize)
	if err != nil {
		logger.Fatal("Failed to initialize footer cache", zap.Error(err))
	}

	// Initialize Services
	servicesService := service.NewServicesService(database)
	manifestService := service.NewManifestService(s3Client, logger)
	storageProxyService := service.NewStorageProxyService(s3Client, footerCache, logger)
	ingestService, err := service.NewIngestService(cfg, servicesService, logger)
	if err != nil {
		logger.Fatal("Failed to initialize ingest service", zap.Error(err))
	}

	// Initialize Handlers
	healthHandler := handler.NewHealthHandler(s3Client, cfg.SpoolDir, "1.0.0")
	servicesHandler := handler.NewServicesHandler(servicesService)
	manifestHandler := handler.NewManifestHandler(manifestService)
	storageHandler := handler.NewStorageHandler(storageProxyService)
	otlpHandler := handler.NewOTLPHandler(ingestService)

	// Build OpenAPI 3.1 ServerInterface implementation
	apiServer := handler.NewServer(
		healthHandler,
		servicesHandler,
		manifestHandler,
		storageHandler,
		otlpHandler,
	)

	// Build Chi Router
	httpRouter := router.NewRouter(apiServer)

	serverAddr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	srv := &http.Server{
		Addr:         serverAddr,
		Handler:      httpRouter,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	}

	// Start server in background goroutine
	go func() {
		logger.Info("RTA Backend listening and ready for traffic", zap.String("addr", serverAddr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("HTTP server failed", zap.Error(err))
		}
	}()

	// Wait for termination signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down RTA Backend Service gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("Graceful server shutdown failed", zap.Error(err))
	}
	logger.Info("RTA Backend shutdown complete.")
}

