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
	currencyPrefix := "$"
	durationMultipliers := map[string]float64{
		"ns": 1,
		"us": 1e3,
		"µs": 1e3,
		"ms": 1e6,
		"s":  1e9,
	}

	return api.ConfigResponse{
		Environment:   &env,
		Version:       &ver,
		DefaultPreset: "1h",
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
		},
		MetricsConfig: api.MetricsDisplayConfig{
			SeriesColors: []string{
				"#3b82f6",
				"#10b981",
				"#f59e0b",
				"#06b6d4",
				"#ef4444",
				"#a855f7",
				"#ec4899",
				"#84cc16",
			},
			UnitScales: []api.UnitScaleConfig{
				{
					Kind:  "bytes",
					Units: []string{"by", "b", "byte", "bytes"},
					Steps: []api.UnitScaleStep{
						{Divisor: 1, Suffix: " B"},
						{Divisor: 1024, Suffix: " KB"},
						{Divisor: 1024 * 1024, Suffix: " MB"},
						{Divisor: 1024 * 1024 * 1024, Suffix: " GB"},
						{Divisor: 1024 * 1024 * 1024 * 1024, Suffix: " TB"},
						{Divisor: 1024 * 1024 * 1024 * 1024 * 1024, Suffix: " PB"},
					},
				},
				{
					Kind:            "duration",
					Units:           []string{"ns", "us", "µs", "ms", "s"},
					UnitMultipliers: &durationMultipliers,
					Steps: []api.UnitScaleStep{
						{Divisor: 1, Suffix: " ns"},
						{Divisor: 1e3, Suffix: " µs"},
						{Divisor: 1e6, Suffix: " ms"},
						{Divisor: 1e9, Suffix: " s"},
						{Divisor: 60 * 1e9, Suffix: " m"},
						{Divisor: 3600 * 1e9, Suffix: " h"},
					},
				},
				{
					Kind:   "currency",
					Units:  []string{"usd", "$"},
					Prefix: &currencyPrefix,
					Steps: []api.UnitScaleStep{
						{Divisor: 1, Suffix: ""},
					},
				},
				{
					Kind:  "number",
					Units: []string{},
					Steps: []api.UnitScaleStep{
						{Divisor: 1, Suffix: ""},
						{Divisor: 1e3, Suffix: "K"},
						{Divisor: 1e6, Suffix: "M"},
						{Divisor: 1e9, Suffix: "G"},
						{Divisor: 1e12, Suffix: "T"},
					},
				},
			},
		},
	}
}

// ConfigHandler serves GET /api/v1/config.
type ConfigHandler struct {
	env string
}

// NewConfigHandler creates a new ConfigHandler.
func NewConfigHandler(env ...string) *ConfigHandler {
	e := "production"
	if len(env) > 0 && env[0] != "" {
		e = env[0]
	}
	return &ConfigHandler{env: e}
}

// ServeHTTP handles GET /api/v1/config.
func (h *ConfigHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	resp := DefaultConfig()
	if h.env != "" {
		env := h.env
		resp.Environment = &env
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
