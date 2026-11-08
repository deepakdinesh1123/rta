package handler

import (
	"net/http"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
)

var _ api.ServerInterface = (*Server)(nil)

// Server implements the generated api.ServerInterface.
type Server struct {
	HealthHandler   *HealthHandler
	ServicesHandler *ServicesHandler
	ConfigHandler   *ConfigHandler
	ManifestHandler *ManifestHandler
	StorageHandler  *StorageHandler
	OTLPHandler     *OTLPHandler
}

// NewServer creates a new Server implementing api.ServerInterface.
func NewServer(
	health *HealthHandler,
	services *ServicesHandler,
	manifest *ManifestHandler,
	storage *StorageHandler,
	otlp *OTLPHandler,
) *Server {
	return &Server{
		HealthHandler:   health,
		ServicesHandler: services,
		ConfigHandler:   NewConfigHandler(),
		ManifestHandler: manifest,
		StorageHandler:  storage,
		OTLPHandler:     otlp,
	}
}

// GetHealth handles GET /api/v1/health.
func (s *Server) GetHealth(w http.ResponseWriter, r *http.Request) {
	s.HealthHandler.ServeHealth(w, r)
}

// GetReadiness handles GET /api/v1/ready.
func (s *Server) GetReadiness(w http.ResponseWriter, r *http.Request) {
	s.HealthHandler.ServeReady(w, r)
}

// GetServices handles GET /api/v1/services.
func (s *Server) GetServices(w http.ResponseWriter, r *http.Request) {
	s.ServicesHandler.ServeHTTP(w, r)
}

// GetConfig handles GET /api/v1/config.
func (s *Server) GetConfig(w http.ResponseWriter, r *http.Request) {
	s.ConfigHandler.ServeHTTP(w, r)
}

// GetQueryManifest handles POST /api/v1/query/manifest.
func (s *Server) GetQueryManifest(w http.ResponseWriter, r *http.Request) {
	s.ManifestHandler.ServeHTTP(w, r)
}

// GetStorageObject handles GET /api/v1/storage/{path}.
func (s *Server) GetStorageObject(w http.ResponseWriter, r *http.Request, path string, params api.GetStorageObjectParams) {
	s.StorageHandler.ServeObject(w, r, path, params)
}

// IngestTraces handles POST /v1/traces.
func (s *Server) IngestTraces(w http.ResponseWriter, r *http.Request) {
	s.OTLPHandler.ServeTraces(w, r)
}

// IngestMetrics handles POST /v1/metrics.
func (s *Server) IngestMetrics(w http.ResponseWriter, r *http.Request) {
	s.OTLPHandler.ServeMetrics(w, r)
}

// IngestLogs handles POST /v1/logs.
func (s *Server) IngestLogs(w http.ResponseWriter, r *http.Request) {
	s.OTLPHandler.ServeLogs(w, r)
}

