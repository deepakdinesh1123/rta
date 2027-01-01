package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/db"
	"github.com/deepakdinesh1123/rta/backend/internal/handler"
	"github.com/deepakdinesh1123/rta/backend/internal/query"
	"github.com/deepakdinesh1123/rta/backend/internal/repository"
	"github.com/deepakdinesh1123/rta/backend/internal/router"
	rtaS3 "github.com/deepakdinesh1123/rta/backend/internal/s3"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
	"go.uber.org/zap"
)

// App manages the application dependencies, lifecycle, and HTTP server.
type App struct {
	cfg      *config.Config
	logger   *zap.Logger
	sqlDB    *sql.DB
	s3Client *rtaS3.Client
	Services *Services
	server   *http.Server
}

// Services aggregates all initialized domain, query, and ingestion services.
type Services struct {
	Catalog       *service.CatalogService
	Ingest        *service.IngestService
	Query         service.QueryService
	Health        service.HealthService
	lakehouse     repository.LakehouseRepository
	queryExecutor repository.QueryExecutorRepository
}

// Close closes any underlying repository resources held by Services.
func (s *Services) Close() error {
	var execErr, lakeErr error
	if s.queryExecutor != nil {
		execErr = s.queryExecutor.Close()
	}
	if s.lakehouse != nil {
		lakeErr = s.lakehouse.Close()
	}
	return errors.Join(execErr, lakeErr)
}

// New initializes the entire RTA backend application with all database, storage, and domain services.
func New(ctx context.Context, cfg *config.Config, logger *zap.Logger) (_ *App, err error) {
	// 1. Initialize Database Layer
	sqlDB, err := db.Open(cfg.DB.Driver, cfg.DB.DSN)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", err)
	}
	defer func() {
		if err != nil {
			_ = sqlDB.Close()
		}
	}()

	// 2. Initialize S3 Client
	s3Client := rtaS3.NewClient(cfg)

	// 3. Initialize Services and their respective repositories
	services, err := NewServices(cfg, sqlDB, s3Client, logger)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = services.Close()
		}
	}()

	// 4. Perform Unified Dependency Health Checks (Database, S3, Spool, Output)
	checkCtx, checkCancel := context.WithTimeout(ctx, 5*time.Second)
	defer checkCancel()

	healthStatus := services.Health.CheckDependencies(checkCtx)
	if !healthStatus.IsReady {
		return nil, fmt.Errorf("startup dependency health checks failed: %v", healthStatus.Errors)
	}
	logger.Info("All startup dependency health checks passed",
		zap.Any("checks", healthStatus.Checks),
	)

	// 5. Build Router and HTTP Server
	serverAddr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	srv := &http.Server{
		Addr:              serverAddr,
		Handler:           BuildRouter(cfg, services, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
	}

	return &App{
		cfg:      cfg,
		logger:   logger,
		sqlDB:    sqlDB,
		s3Client: s3Client,
		Services: services,
		server:   srv,
	}, nil
}

// NewServices initializes each domain service alongside its required repository.
func NewServices(
	cfg *config.Config,
	sqlDB *sql.DB,
	s3Client *rtaS3.Client,
	logger *zap.Logger,
) (_ *Services, err error) {
	// 1. CatalogRepository: initialized specifically for CatalogService
	catalogRepo, err := repository.NewCatalogRepository(sqlDB, cfg.DB.Driver)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize catalog repository: %w", err)
	}
	catalogService := service.NewCatalogService(catalogRepo)

	// 2. LakehouseRepository: initialized for Ingest and Query Admission
	lakehouseRepo, err := repository.NewDuckLakeRepository(cfg, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize lakehouse repository: %w", err)
	}
	defer func() {
		if err != nil {
			_ = lakehouseRepo.Close()
		}
	}()

	// 3. QueryExecutorRepository: initialized specifically for QueryService
	queryExecutorRepo, err := repository.NewQueryExecutorRepository(cfg, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize query executor repository: %w", err)
	}
	defer func() {
		if err != nil {
			_ = queryExecutorRepo.Close()
		}
	}()

	// 4. Ingest Service
	ingestService, err := service.NewIngestService(cfg, catalogService, lakehouseRepo, logger)
	if err != nil {
		return nil, err
	}

	// 5. Query and Health Services (AdmissionController uses read-only queryExecutorRepo to stay isolated from ingest)
	admission := query.NewAdmissionController(cfg, queryExecutorRepo)
	executor := query.NewExecutor(cfg, queryExecutorRepo, admission, logger)
	queryService := service.NewQueryService(executor, logger)
	healthService := service.NewHealthService(sqlDB, s3Client, cfg.SpoolDir, cfg.OutputDir)

	return &Services{
		Catalog:       catalogService,
		Ingest:        ingestService,
		Query:         queryService,
		Health:        healthService,
		lakehouse:     lakehouseRepo,
		queryExecutor: queryExecutorRepo,
	}, nil
}

// BuildRouter constructs the HTTP handler routing all API endpoints to their handlers.
func BuildRouter(
	cfg *config.Config,
	services *Services,
	logger *zap.Logger,
) http.Handler {
	apiServer := handler.NewServer(
		handler.NewHealthHandler(services.Health, "1.0.0"),
		handler.NewServicesHandler(services.Catalog),
		handler.NewOTLPHandler(services.Ingest),
		handler.NewQueryHandler(services.Query, logger),
	)
	var allowedOrigins []string
	if cfg != nil {
		apiServer.ConfigHandler = handler.NewConfigHandler(cfg.Env)
		allowedOrigins = cfg.CORSAllowedOrigins
	}
	return router.NewRouter(apiServer, allowedOrigins...)
}

// Router returns the http.Handler configured for the application.
func (a *App) Router() http.Handler {
	return a.server.Handler
}

// Close closes services, database, and lakehouse connections.
func (a *App) Close() error {
	var svcErr, dbErr error
	if a.Services != nil {
		svcErr = a.Services.Close()
	}
	if a.sqlDB != nil {
		dbErr = a.sqlDB.Close()
	}
	return errors.Join(svcErr, dbErr)
}

// Start begins listening on the configured HTTP port.
func (a *App) Start() error {
	a.logger.Info("RTA Backend listening and ready for traffic", zap.String("addr", a.server.Addr))
	if err := a.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("http server failed: %w", err)
	}
	return nil
}

// Shutdown gracefully shuts down the server and closes database and ducklake connections.
func (a *App) Shutdown(ctx context.Context) error {
	a.logger.Info("Shutting down RTA Backend Service gracefully...")
	if err := a.server.Shutdown(ctx); err != nil {
		a.logger.Error("Graceful server shutdown failed", zap.Error(err))
	}
	if a.Services != nil {
		_ = a.Services.Close()
	}
	if a.sqlDB != nil {
		_ = a.sqlDB.Close()
	}
	a.logger.Info("RTA Backend shutdown complete.")
	return nil
}
