package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
)

// HealthHandler handles /api/v1/health and /api/v1/ready endpoints.
type HealthHandler struct {
	startTime     time.Time
	healthService service.HealthService
	version       string
}

// NewHealthHandler initializes a new HealthHandler.
func NewHealthHandler(healthService service.HealthService, version string) *HealthHandler {
	if version == "" {
		version = "0.0.1"
	}
	return &HealthHandler{
		startTime:     time.Now(),
		healthService: healthService,
		version:       version,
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

	status := h.healthService.CheckDependencies(ctx)

	apiStatus := api.Ready
	httpStatus := http.StatusOK
	if !status.IsReady {
		apiStatus = api.NotReady
		httpStatus = http.StatusServiceUnavailable
	}

	resp := api.ReadyResponse{
		Status: apiStatus,
		Checks: status.Checks,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(resp)
}
