package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/deepakdinesh1123/rta/backend/internal/service"
)

// OTLPHandler handles OTLP HTTP ingestion requests.
type OTLPHandler struct {
	svc *service.IngestService
}

// NewOTLPHandler initializes a new OTLPHandler.
func NewOTLPHandler(svc *service.IngestService) *OTLPHandler {
	return &OTLPHandler{svc: svc}
}

// ServeTraces handles POST /v1/traces.
func (h *OTLPHandler) ServeTraces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	contentType := r.Header.Get("Content-Type")
	contentEncoding := r.Header.Get("Content-Encoding")

	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeError(w, contentType, "Failed to read request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer func() { _ = r.Body.Close() }()

	respBytes, err := h.svc.IngestTraces(r.Context(), contentType, contentEncoding, body)
	if err != nil {
		h.writeError(w, contentType, err.Error(), http.StatusBadRequest)
		return
	}

	h.writeSuccess(w, contentType, respBytes)
}

// ServeMetrics handles POST /v1/metrics.
func (h *OTLPHandler) ServeMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	contentType := r.Header.Get("Content-Type")
	contentEncoding := r.Header.Get("Content-Encoding")

	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeError(w, contentType, "Failed to read request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer func() { _ = r.Body.Close() }()

	respBytes, err := h.svc.IngestMetrics(r.Context(), contentType, contentEncoding, body)
	if err != nil {
		h.writeError(w, contentType, err.Error(), http.StatusBadRequest)
		return
	}

	h.writeSuccess(w, contentType, respBytes)
}

// ServeLogs handles POST /v1/logs.
func (h *OTLPHandler) ServeLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	contentType := r.Header.Get("Content-Type")
	contentEncoding := r.Header.Get("Content-Encoding")

	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeError(w, contentType, "Failed to read request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer func() { _ = r.Body.Close() }()

	respBytes, err := h.svc.IngestLogs(r.Context(), contentType, contentEncoding, body)
	if err != nil {
		h.writeError(w, contentType, err.Error(), http.StatusBadRequest)
		return
	}

	h.writeSuccess(w, contentType, respBytes)
}

func (h *OTLPHandler) writeSuccess(w http.ResponseWriter, contentType string, data []byte) {
	if strings.Contains(contentType, "protobuf") || strings.Contains(contentType, "x-protobuf") {
		w.Header().Set("Content-Type", "application/x-protobuf")
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *OTLPHandler) writeError(w http.ResponseWriter, contentType, errMsg string, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"code":    statusCode,
		"message": errMsg,
	})
}

