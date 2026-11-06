package handler

import (
	"net/http"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
)

// StorageHandler handles GET /api/v1/storage/{path} streaming byte-range requests.
type StorageHandler struct {
	svc *service.StorageProxyService
}

// NewStorageHandler initializes a new StorageHandler.
func NewStorageHandler(svc *service.StorageProxyService) *StorageHandler {
	return &StorageHandler{svc: svc}
}

// ServeObject serves GET /api/v1/storage/{path} with optional Range parameter.
func (h *StorageHandler) ServeObject(w http.ResponseWriter, r *http.Request, path string, params api.GetStorageObjectParams) {
	// If Range parameter was parsed by oapi-codegen, set it on header if not already present
	if params.Range != nil && *params.Range != "" && r.Header.Get("Range") == "" {
		r.Header.Set("Range", *params.Range)
	}

	h.svc.ServeObject(w, r, path)
}

