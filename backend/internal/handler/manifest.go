package handler

import (
	"encoding/json"
	"net/http"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
)

// ManifestHandler handles POST /api/v1/query/manifest.
type ManifestHandler struct {
	svc *service.ManifestService
}

// NewManifestHandler initializes a new ManifestHandler.
func NewManifestHandler(svc *service.ManifestService) *ManifestHandler {
	return &ManifestHandler{svc: svc}
}

// ServeHTTP serves POST /api/v1/query/manifest.
func (h *ManifestHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req api.ManifestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "invalid manifest request payload: " + err.Error(),
		})
		return
	}

	resp, err := h.svc.ResolveManifest(r.Context(), req)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "failed to resolve manifest: " + err.Error(),
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

