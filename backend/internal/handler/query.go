package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/query"
	"github.com/deepakdinesh1123/rta/backend/internal/service"
	"go.uber.org/zap"
)

const maxQueryBodyBytes int64 = 1 << 20 // 1 MiB

// QueryHandler handles server query endpoints.
type QueryHandler struct {
	queryService service.QueryService
	logger       *zap.Logger
}

// NewQueryHandler creates a new QueryHandler.
func NewQueryHandler(queryService service.QueryService, logger *zap.Logger) *QueryHandler {
	return &QueryHandler{
		queryService: queryService,
		logger:       logger,
	}
}

// ServeTraces handles POST /api/v1/traces.
func (h *QueryHandler) ServeTraces(w http.ResponseWriter, r *http.Request) {
	var req api.TracesQueryRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}

	accept := r.Header.Get("Accept")
	data, contentType, rowCount, isHit, err := h.queryService.QueryTraces(r.Context(), req, accept)
	if err != nil {
		h.handleError(w, err)
		return
	}

	h.writeResponse(w, data, contentType, rowCount, isHit)
}

// ServeMetrics handles POST /api/v1/metrics.
func (h *QueryHandler) ServeMetrics(w http.ResponseWriter, r *http.Request) {
	var req api.MetricsQueryRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}

	accept := r.Header.Get("Accept")
	data, contentType, rowCount, isHit, err := h.queryService.QueryMetrics(r.Context(), req, accept)
	if err != nil {
		h.handleError(w, err)
		return
	}

	h.writeResponse(w, data, contentType, rowCount, isHit)
}

// ServeLogs handles POST /api/v1/logs.
func (h *QueryHandler) ServeLogs(w http.ResponseWriter, r *http.Request) {
	var req api.LogsQueryRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}

	accept := r.Header.Get("Accept")
	data, contentType, rowCount, isHit, err := h.queryService.QueryLogs(r.Context(), req, accept)
	if err != nil {
		h.handleError(w, err)
		return
	}

	h.writeResponse(w, data, contentType, rowCount, isHit)
}

// ServeCustomQuery handles POST /api/v1/query.
func (h *QueryHandler) ServeCustomQuery(w http.ResponseWriter, r *http.Request) {
	var req api.CustomQueryRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}

	accept := r.Header.Get("Accept")
	data, contentType, rowCount, isHit, err := h.queryService.ExecuteCustomQuery(r.Context(), req, accept)
	if err != nil {
		h.handleError(w, err)
		return
	}

	h.writeResponse(w, data, contentType, rowCount, isHit)
}

func (h *QueryHandler) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer func() { _ = r.Body.Close() }()
	r.Body = http.MaxBytesReader(w, r.Body, maxQueryBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			h.writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds maximum allowed size")
			return false
		}
		h.writeError(w, http.StatusBadRequest, "bad_request", "malformed request payload")
		return false
	}
	return true
}

func (h *QueryHandler) writeResponse(w http.ResponseWriter, data []byte, contentType string, rowCount int64, isHit bool) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-RTA-Row-Count", strconv.FormatInt(rowCount, 10))
	if isHit {
		w.Header().Set("X-RTA-Cache", "hit")
	} else {
		w.Header().Set("X-RTA-Cache", "miss")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *QueryHandler) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, query.ErrInvalidTimeRange) || errors.Is(err, query.ErrTimeWindowTooBig) || errors.Is(err, query.ErrInvalidSQL):
		h.writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	case errors.Is(err, query.ErrScanTooLarge) || errors.Is(err, query.ErrResultTooLarge):
		h.writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", err.Error())
	case errors.Is(err, query.ErrTooManyRequests):
		w.Header().Set("Retry-After", "5")
		h.writeError(w, http.StatusTooManyRequests, "too_many_requests", err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		h.writeError(w, http.StatusGatewayTimeout, "timeout", "query execution timed out")
	default:
		h.logger.Error("query handler execution error", zap.Error(err))
		h.writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func (h *QueryHandler) writeError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(api.ErrorResponse{
		Error:   code,
		Message: msg,
	})
}
