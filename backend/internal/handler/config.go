package handler

import (
	"encoding/json"
	"net/http"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
)

// DefaultConfig returns the static configuration payload for frontend bootstrap.
func DefaultConfig() api.ConfigResponse {
	env := "production"
	ver := "1.0.0"
	return api.ConfigResponse{
		Environment:   &env,
		Version:       &ver,
		DefaultPreset: "all",
		Presets: []api.PresetItem{
			{
				Id:              "15m",
				Label:           "15m",
				DurationSeconds: 15 * 60,
				BucketInterval:  "INTERVAL '1 minute'",
			},
			{
				Id:              "1h",
				Label:           "1h",
				DurationSeconds: 60 * 60,
				BucketInterval:  "INTERVAL '1 minute'",
			},
			{
				Id:              "2h",
				Label:           "2h",
				DurationSeconds: 2 * 60 * 60,
				BucketInterval:  "INTERVAL '2 minute'",
			},
			{
				Id:              "6h",
				Label:           "6h",
				DurationSeconds: 6 * 60 * 60,
				BucketInterval:  "INTERVAL '5 minute'",
			},
			{
				Id:              "24h",
				Label:           "24h",
				DurationSeconds: 24 * 60 * 60,
				BucketInterval:  "INTERVAL '15 minute'",
			},
			{
				Id:              "7d",
				Label:           "7d",
				DurationSeconds: 7 * 24 * 60 * 60,
				BucketInterval:  "INTERVAL '1 hour'",
			},
			{
				Id:              "14d",
				Label:           "14d",
				DurationSeconds: 14 * 24 * 60 * 60,
				BucketInterval:  "INTERVAL '2 hour'",
			},
			{
				Id:              "all",
				Label:           "All",
				DurationSeconds: 30 * 24 * 60 * 60,
				BucketInterval:  "INTERVAL '5 minute'",
			},
		},
	}
}

// ConfigHandler serves GET /api/v1/config.
type ConfigHandler struct{}

// NewConfigHandler creates a new ConfigHandler.
func NewConfigHandler() *ConfigHandler {
	return &ConfigHandler{}
}

// ServeHTTP handles GET /api/v1/config.
func (h *ConfigHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	resp := DefaultConfig()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
