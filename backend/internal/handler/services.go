package handler

import (
	"encoding/json"
	"net/http"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
)

// ServicesHandler handles GET /api/v1/services.
type ServicesHandler struct {
	svc *service.ServicesService
}

// NewServicesHandler initializes a new ServicesHandler.
func NewServicesHandler(svc *service.ServicesService) *ServicesHandler {
	return &ServicesHandler{svc: svc}
}

// ServeHTTP serves GET /api/v1/services.
func (h *ServicesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	services := h.svc.ListServices(r.Context())
	resp := api.ServicesResponse{Services: services}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

