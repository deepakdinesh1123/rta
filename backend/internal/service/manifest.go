package service

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	rtaS3 "github.com/deepakdinesh1123/rta/backend/internal/s3"
	"go.uber.org/zap"
)

// ManifestService resolves partitioned Parquet files and builds proxy URLs.
type ManifestService struct {
	s3Client *rtaS3.Client
	logger   *zap.Logger
}

// NewManifestService initializes a new ManifestService.
func NewManifestService(s3Client *rtaS3.Client, logger *zap.Logger) *ManifestService {
	return &ManifestService{
		s3Client: s3Client,
		logger:   logger,
	}
}

// ResolveManifest prunes partitions and resolves matching Parquet files.
func (m *ManifestService) ResolveManifest(ctx context.Context, req api.ManifestRequest) (*api.ManifestResponse, error) {
	presetStr := ""
	if req.TimePreset != nil {
		presetStr = string(*req.TimePreset)
	}
	from, to := resolveTimeWindow(req.StartTime, req.EndTime, presetStr)

	maxFiles := 100
	if req.MaxFiles != nil && *req.MaxFiles > 0 {
		maxFiles = *req.MaxFiles
	}
	if maxFiles > 1000 {
		maxFiles = 1000
	}

	signals := req.Signals
	if len(signals) == 0 {
		signals = []api.ManifestRequestSignals{api.ManifestRequestSignalsTraces}
	}

	var allFiles []api.ParquetFileMeta
	var totalBytes int64
	seenKeys := make(map[string]struct{})

	for _, sig := range signals {
		signalStr := strings.ToLower(strings.TrimSpace(string(sig)))
		if signalStr != "traces" && signalStr != "metrics" && signalStr != "logs" {
			continue
		}

		// List root signal prefix (e.g. traces/)
		prefix := signalStr + "/"
		resp, err := m.s3Client.ListObjectsV2(ctx, prefix, 1000)
		if err != nil {
			m.logger.Warn("Failed to list S3 prefix", zap.String("prefix", prefix), zap.Error(err))
			continue
		}

		for _, obj := range resp.Contents {
			key := *obj.Key
			if !strings.HasSuffix(key, ".parquet") {
				continue
			}
			if _, exists := seenKeys[key]; exists {
				continue
			}

			lastModified := time.Now().UTC()
			if obj.LastModified != nil {
				lastModified = *obj.LastModified
			}

			// Time filter: if file was modified outside of [from, to + buffer], filter out unless preset is 'all'
			if presetStr != "all" {
				if lastModified.Before(from.Add(-1*time.Hour)) || lastModified.After(to.Add(1*time.Hour)) {
					continue
				}
			}

			// Service filter if applicable
			if req.Services != nil && len(*req.Services) > 0 && !matchesServiceFilter(key, *req.Services) {
				continue
			}

			size := int64(0)
			if obj.Size != nil {
				size = *obj.Size
			}

			seenKeys[key] = struct{}{}
			minTime := lastModified.Add(-1 * time.Hour)
			maxTime := lastModified

			allFiles = append(allFiles, api.ParquetFileMeta{
				FileId:    filepath.Base(key),
				Key:       key,
				ProxyUrl:  "/api/v1/storage/" + key,
				SizeBytes: size,
				Signal:    api.ParquetFileMetaSignal(signalStr),
				MinTime:   &minTime,
				MaxTime:   &maxTime,
			})
			totalBytes += size
		}
	}

	// Sort files by key / time ascending
	sort.Slice(allFiles, func(i, j int) bool {
		return allFiles[i].Key < allFiles[j].Key
	})

	// Enforce max files cap
	if len(allFiles) > maxFiles {
		allFiles = allFiles[:maxFiles]
		totalBytes = 0
		for _, f := range allFiles {
			totalBytes += f.SizeBytes
		}
	}

	res := &api.ManifestResponse{
		Files:      allFiles,
		TotalFiles: len(allFiles),
		TotalBytes: totalBytes,
		QueryWindow: &struct {
			EndTime   *time.Time `json:"end_time,omitempty"`
			StartTime *time.Time `json:"start_time,omitempty"`
		}{
			StartTime: &from,
			EndTime:   &to,
		},
	}

	return res, nil
}

func resolveTimeWindow(start, end *time.Time, preset string) (time.Time, time.Time) {
	now := time.Now().UTC()
	if start != nil && end != nil {
		return start.UTC(), end.UTC()
	}

	var duration time.Duration
	switch strings.ToLower(preset) {
	case "15m":
		duration = 15 * time.Minute
	case "1h":
		duration = 1 * time.Hour
	case "2h":
		duration = 2 * time.Hour
	case "6h":
		duration = 6 * time.Hour
	case "24h":
		duration = 24 * time.Hour
	case "7d":
		duration = 7 * 24 * time.Hour
	case "14d":
		duration = 14 * 24 * time.Hour
	case "all":
		duration = 365 * 24 * time.Hour
	default:
		duration = 1 * time.Hour
	}

	return now.Add(-duration), now
}

func matchesServiceFilter(key string, services []string) bool {
	for _, s := range services {
		if strings.Contains(key, s) {
			return true
		}
	}
	return true
}

