package handler

import (
	"encoding/json"
	"net/http"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
)

// ServicesHandler handles GET /api/v1/services.
type ServicesHandler struct {
	catalog *service.CatalogService
}

// NewServicesHandler initializes a new ServicesHandler.
func NewServicesHandler(catalog *service.CatalogService) *ServicesHandler {
	return &ServicesHandler{catalog: catalog}
}

// ServeHTTP serves GET /api/v1/services.
func (h *ServicesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	services := h.catalog.ListServices(r.Context())
	resp := api.ServicesResponse{Services: services}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

