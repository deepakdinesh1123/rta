package service

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	rtaS3 "github.com/deepakdinesh1123/rta/backend/internal/s3"
)

// DependencyStatus holds the result of probing all core system dependencies.
type DependencyStatus struct {
	Checks  map[string]bool
	IsReady bool
	Errors  []error
}

// HealthService defines operations for checking core system dependencies.
type HealthService interface {
	CheckDependencies(ctx context.Context) DependencyStatus
}

type healthService struct {
	sqlDB     *sql.DB
	s3Client  *rtaS3.Client
	spoolDir  string
	outputDir string
}

var _ HealthService = (*healthService)(nil)

// NewHealthService creates a new HealthService.
func NewHealthService(sqlDB *sql.DB, s3Client *rtaS3.Client, spoolDir, outputDir string) HealthService {
	return &healthService{
		sqlDB:     sqlDB,
		s3Client:  s3Client,
		spoolDir:  spoolDir,
		outputDir: outputDir,
	}
}

// CheckDependencies verifies all external dependencies: database, S3 storage, spool disk, and output staging disk.
func (s *healthService) CheckDependencies(ctx context.Context) DependencyStatus {
	checks := make(map[string]bool)
	var errs []error
	isReady := true

	// 1. Check database connectivity
	if s.sqlDB == nil {
		checks["database"] = false
		isReady = false
		errs = append(errs, fmt.Errorf("database client is not configured"))
	} else if err := s.sqlDB.PingContext(ctx); err != nil {
		checks["database"] = false
		isReady = false
		errs = append(errs, fmt.Errorf("database connectivity check failed: %w", err))
	} else {
		checks["database"] = true
	}

	// 2. Check S3 object store
	if s.s3Client == nil {
		checks["s3_storage"] = false
		isReady = false
		errs = append(errs, fmt.Errorf("s3 client is not configured"))
	} else if err := s.s3Client.CheckReadiness(ctx); err != nil {
		checks["s3_storage"] = false
		isReady = false
		errs = append(errs, fmt.Errorf("s3 storage readiness check failed: %w", err))
	} else {
		checks["s3_storage"] = true
	}

	// 3. Check local spool directory writeability
	if s.spoolDir == "" {
		checks["spool_disk"] = false
		isReady = false
		errs = append(errs, fmt.Errorf("spool directory is not configured"))
	} else if err := checkDirectoryWriteable(s.spoolDir); err != nil {
		checks["spool_disk"] = false
		isReady = false
		errs = append(errs, fmt.Errorf("spool disk check failed for %s: %w", s.spoolDir, err))
	} else {
		checks["spool_disk"] = true
	}

	// 4. Check local output directory writeability
	if s.outputDir == "" {
		checks["output_disk"] = false
		isReady = false
		errs = append(errs, fmt.Errorf("output directory is not configured"))
	} else if err := checkDirectoryWriteable(s.outputDir); err != nil {
		checks["output_disk"] = false
		isReady = false
		errs = append(errs, fmt.Errorf("output disk check failed for %s: %w", s.outputDir, err))
	} else {
		checks["output_disk"] = true
	}

	return DependencyStatus{
		Checks:  checks,
		IsReady: isReady,
		Errors:  errs,
	}
}

func checkDirectoryWriteable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".readiness_probe_*")
	if err != nil {
		return err
	}
	name := f.Name()
	_, writeErr := f.WriteString("ok")
	closeErr := f.Close()
	_ = os.Remove(name)
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}
