package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	rtaS3 "github.com/deepakdinesh1123/rta/backend/internal/s3"
)

// HealthHandler handles /api/v1/health and /api/v1/ready endpoints.
type HealthHandler struct {
	startTime time.Time
	s3Client  *rtaS3.Client
	spoolDir  string
	version   string
}

// NewHealthHandler initializes a new HealthHandler.
func NewHealthHandler(s3Client *rtaS3.Client, spoolDir string, version string) *HealthHandler {
	if version == "" {
		version = "1.0.0"
	}
	return &HealthHandler{
		startTime: time.Now(),
		s3Client:  s3Client,
		spoolDir:  spoolDir,
		version:   version,
	}
}

// ServeHealth handles GET /api/v1/health.
func (h *HealthHandler) ServeHealth(w http.ResponseWriter, r *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	goroutines := runtime.NumGoroutine()
	allocMb := float32(m.Alloc) / (1024 * 1024)

	resp := api.HealthResponse{
		Status:        "healthy",
		Version:       h.version,
		UptimeSeconds: int(time.Since(h.startTime).Seconds()),
		Goroutines:    &goroutines,
		MemoryAllocMb: &allocMb,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

// ServeReady handles GET /api/v1/ready.
func (h *HealthHandler) ServeReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	checks := make(map[string]bool)
	isReady := true

	// 1. Check S3 object store
	if err := h.s3Client.CheckReadiness(ctx); err != nil {
		checks["s3_storage"] = false
		isReady = false
	} else {
		checks["s3_storage"] = true
	}

	// 2. Check local spool directory writeability
	if err := checkSpoolDir(h.spoolDir); err != nil {
		checks["spool_disk"] = false
		isReady = false
	} else {
		checks["spool_disk"] = true
	}

	status := api.Ready
	httpStatus := http.StatusOK
	if !isReady {
		status = api.NotReady
		httpStatus = http.StatusServiceUnavailable
	}

	resp := api.ReadyResponse{
		Status: status,
		Checks: checks,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(resp)
}

func checkSpoolDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	testFile := filepath.Join(dir, ".readiness_probe")
	if err := os.WriteFile(testFile, []byte("ok"), 0o600); err != nil {
		return err
	}
	_ = os.Remove(testFile)
	return nil
}

