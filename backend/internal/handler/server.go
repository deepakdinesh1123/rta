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
	OTLPHandler     *OTLPHandler
	QueryHandler    *QueryHandler
}

// NewServer creates a new Server implementing api.ServerInterface.
func NewServer(
	health *HealthHandler,
	services *ServicesHandler,
	otlp *OTLPHandler,
	query *QueryHandler,
) *Server {
	return &Server{
		HealthHandler:   health,
		ServicesHandler: services,
		ConfigHandler:   NewConfigHandler(),
		OTLPHandler:     otlp,
		QueryHandler:    query,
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

// QueryTraces handles POST /api/v1/traces.
func (s *Server) QueryTraces(w http.ResponseWriter, r *http.Request) {
	s.QueryHandler.ServeTraces(w, r)
}

// QueryMetrics handles POST /api/v1/metrics.
func (s *Server) QueryMetrics(w http.ResponseWriter, r *http.Request) {
	s.QueryHandler.ServeMetrics(w, r)
}

// QueryLogs handles POST /api/v1/logs.
func (s *Server) QueryLogs(w http.ResponseWriter, r *http.Request) {
	s.QueryHandler.ServeLogs(w, r)
}

// ExecuteCustomQuery handles POST /api/v1/query.
func (s *Server) ExecuteCustomQuery(w http.ResponseWriter, r *http.Request) {
	s.QueryHandler.ServeCustomQuery(w, r)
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

