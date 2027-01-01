package query

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/config"
)

// ScanEstimator estimates total bytes to scan for a given signal and filter window.
// Satisfied by both QueryExecutorRepository (preferred, lock-free) and LakehouseRepository.
type ScanEstimator interface {
	EstimateScanBytes(ctx context.Context, signal string, services []string, startNano, endNano int64) (int64, error)
}

var (
	ErrInvalidTimeRange = errors.New("invalid time range")
	ErrTimeWindowTooBig = errors.New("time window exceeds maximum limit")
	ErrScanTooLarge     = errors.New("estimated scan size exceeds limit")
	ErrTooManyRequests  = errors.New("query worker pool and admission queue are full")
)

// AdmissionController manages Partition Scoping and concurrency admission.
type AdmissionController struct {
	cfg           *config.Config
	scanEstimator ScanEstimator
	workers       chan struct{}
	queued        atomic.Int32
	maxQueue      int32
}

// NewAdmissionController creates an AdmissionController.
func NewAdmissionController(cfg *config.Config, scanEstimator ScanEstimator) *AdmissionController {
	workers := cfg.Query.Workers
	if workers <= 0 {
		workers = 4
	}
	queueCap := cfg.Query.QueueCapacity
	if queueCap <= 0 {
		queueCap = 32
	}

	return &AdmissionController{
		cfg:           cfg,
		scanEstimator: scanEstimator,
		workers:       make(chan struct{}, workers),
		maxQueue:      int32(queueCap),
	}
}

// ValidateTimeRange enforces Layer 1 Partition Scoping.
func (a *AdmissionController) ValidateTimeRange(startNano, endNano int64) error {
	if startNano <= 0 || endNano <= 0 {
		return fmt.Errorf("%w: start_time_unix_nano and end_time_unix_nano are mandatory", ErrInvalidTimeRange)
	}
	if startNano >= endNano {
		return fmt.Errorf("%w: start_time_unix_nano must be before end_time_unix_nano", ErrInvalidTimeRange)
	}

	maxDays := a.cfg.Query.MaxQueryWindowDays
	if maxDays <= 0 {
		maxDays = 14
	}
	maxDuration := time.Duration(maxDays) * 24 * time.Hour
	requestedDuration := time.Duration(endNano - startNano)
	// Allow 1s rounding tolerance for JS float64 nanosecond timestamps on max-window presets (e.g. 14d).
	if requestedDuration > maxDuration+time.Second {
		return fmt.Errorf("%w: requested time window %v exceeds maximum limit of %v (%d days)",
			ErrTimeWindowTooBig, requestedDuration, maxDuration, maxDays)
	}

	return nil
}

// CheckScanLimit enforces Layer 2 Partition Scoping via catalog metadata scan estimation.
func (a *AdmissionController) CheckScanLimit(ctx context.Context, signal string, services []string, startNano, endNano int64) (int64, error) {
	if a.scanEstimator == nil {
		return 0, nil
	}

	estimatedBytes, err := a.scanEstimator.EstimateScanBytes(ctx, signal, services, startNano, endNano)
	if err != nil {
		return 0, fmt.Errorf("failed to estimate scan bytes: %w", err)
	}

	maxScan := a.cfg.Query.MaxScanBytes
	if maxScan <= 0 {
		maxScan = 2 * 1024 * 1024 * 1024 // 2GB default
	}
	if estimatedBytes > maxScan {
		return estimatedBytes, fmt.Errorf("%w: estimated to scan %.2f MB, exceeding the %.2f MB limit. Narrow your time window or filter by service",
			ErrScanTooLarge, float64(estimatedBytes)/(1024*1024), float64(maxScan)/(1024*1024))
	}

	return estimatedBytes, nil
}

// AcquireSlot acquires a worker execution slot or returns ErrTooManyRequests under backpressure.
func (a *AdmissionController) AcquireSlot(ctx context.Context) (func(), error) {
	// Try immediate acquire without queueing
	select {
	case a.workers <- struct{}{}:
		return func() { <-a.workers }, nil
	default:
	}

	// Check admission queue capacity
	current := a.queued.Add(1)
	if current > a.maxQueue {
		a.queued.Add(-1)
		return nil, ErrTooManyRequests
	}
	defer a.queued.Add(-1)

	// Wait for slot with context cancellation
	select {
	case a.workers <- struct{}{}:
		return func() { <-a.workers }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
