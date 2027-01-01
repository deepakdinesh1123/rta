package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
)

func TestConfigHandler_ServeHTTP(t *testing.T) {
	h := NewConfigHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var resp api.ConfigResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.DefaultPreset != "1h" {
		t.Errorf("expected default preset '1h', got %q", resp.DefaultPreset)
	}

	if resp.Environment == nil || *resp.Environment != "production" {
		t.Errorf("expected environment 'production'")
	}

	if len(resp.Presets) == 0 {
		t.Fatalf("expected non-empty presets list")
	}

	found1h := false
	for _, p := range resp.Presets {
		if p.Id == "1h" {
			found1h = true
			if p.DurationSeconds != 3600 {
				t.Errorf("expected 1h duration to be 3600, got %d", p.DurationSeconds)
			}
			if p.BucketInterval == "" {
				t.Errorf("expected bucket interval for 1h to be non-empty")
			}
		}
	}

	if !found1h {
		t.Errorf("expected preset '1h' to be present")
	}

	if len(resp.MetricsConfig.SeriesColors) == 0 {
		t.Errorf("expected non-empty metrics_config.series_colors")
	}
	if len(resp.MetricsConfig.UnitScales) == 0 {
		t.Errorf("expected non-empty metrics_config.unit_scales")
	}
}
