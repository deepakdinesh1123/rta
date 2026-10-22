package parquetexporter

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name        string
		cfg         *Config
		expectedErr string
	}{
		{
			name: "valid configuration",
			cfg: &Config{
				SpoolDirectory:      "/tmp/spool",
				OutputDirectory:     "/tmp/output",
				MaxSegmentSizeBytes: 32 * 1024 * 1024,
				MaxSegmentDuration:  10 * time.Second,
				MaxSegmentSpans:     10000,
				Compression:         "snappy",
			},
			expectedErr: "",
		},
		{
			name: "valid configuration with zstd and valid storage",
			cfg: &Config{
				SpoolDirectory:      "/tmp/spool",
				OutputDirectory:     "/tmp/output",
				MaxSegmentSizeBytes: 1024,
				MaxSegmentDuration:  1 * time.Second,
				MaxSegmentSpans:     10,
				Compression:         "zstd",
				Storage: StorageConfig{
					Enabled:  true,
					Endpoint: "http://127.0.0.1:8333",
					Bucket:   "telemetry",
				},
			},
			expectedErr: "",
		},
		{
			name: "missing spool directory",
			cfg: &Config{
				SpoolDirectory:      "",
				OutputDirectory:     "/tmp/output",
				MaxSegmentSizeBytes: 32 * 1024 * 1024,
				MaxSegmentDuration:  10 * time.Second,
				Compression:         "snappy",
			},
			expectedErr: "spool_directory cannot be empty",
		},
		{
			name: "missing output directory",
			cfg: &Config{
				SpoolDirectory:      "/tmp/spool",
				OutputDirectory:     "",
				MaxSegmentSizeBytes: 32 * 1024 * 1024,
				MaxSegmentDuration:  10 * time.Second,
				Compression:         "snappy",
			},
			expectedErr: "output_directory cannot be empty",
		},
		{
			name: "invalid max_segment_size_bytes",
			cfg: &Config{
				SpoolDirectory:      "/tmp/spool",
				OutputDirectory:     "/tmp/output",
				MaxSegmentSizeBytes: 0,
				MaxSegmentDuration:  10 * time.Second,
				Compression:         "snappy",
			},
			expectedErr: "max_segment_size_bytes must be > 0",
		},
		{
			name: "invalid max_segment_duration",
			cfg: &Config{
				SpoolDirectory:      "/tmp/spool",
				OutputDirectory:     "/tmp/output",
				MaxSegmentSizeBytes: 1024,
				MaxSegmentDuration:  500 * time.Millisecond,
				Compression:         "snappy",
			},
			expectedErr: "max_segment_duration must be at least 1s",
		},
		{
			name: "unsupported compression",
			cfg: &Config{
				SpoolDirectory:      "/tmp/spool",
				OutputDirectory:     "/tmp/output",
				MaxSegmentSizeBytes: 1024,
				MaxSegmentDuration:  5 * time.Second,
				Compression:         "gzip",
			},
			expectedErr: "compression must be 'snappy', 'zstd', or 'none'",
		},
		{
			name: "storage enabled but missing endpoint",
			cfg: &Config{
				SpoolDirectory:      "/tmp/spool",
				OutputDirectory:     "/tmp/output",
				MaxSegmentSizeBytes: 1024,
				MaxSegmentDuration:  5 * time.Second,
				Compression:         "snappy",
				Storage: StorageConfig{
					Enabled:  true,
					Endpoint: "",
					Bucket:   "telemetry",
				},
			},
			expectedErr: "storage.endpoint cannot be empty when storage is enabled",
		},
		{
			name: "storage enabled but missing bucket",
			cfg: &Config{
				SpoolDirectory:      "/tmp/spool",
				OutputDirectory:     "/tmp/output",
				MaxSegmentSizeBytes: 1024,
				MaxSegmentDuration:  5 * time.Second,
				Compression:         "snappy",
				Storage: StorageConfig{
					Enabled:  true,
					Endpoint: "http://127.0.0.1:8333",
					Bucket:   "",
				},
			},
			expectedErr: "storage.bucket cannot be empty when storage is enabled",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.expectedErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErr)
			}
		})
	}
}
