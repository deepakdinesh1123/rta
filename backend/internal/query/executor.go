package query

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/repository"
	"go.uber.org/zap"
)

// Executor manages query admission, caching, execution, and serialization.
type Executor struct {
	cfg          *config.Config
	executorRepo repository.QueryExecutorRepository
	admission    *AdmissionController
	cache        *ResultCache
	serializer   *Serializer
	logger       *zap.Logger
}

// NewExecutor creates a new query Executor.
func NewExecutor(
	cfg *config.Config,
	executorRepo repository.QueryExecutorRepository,
	admission *AdmissionController,
	logger *zap.Logger,
) *Executor {
	return &Executor{
		cfg:          cfg,
		executorRepo: executorRepo,
		admission:    admission,
		cache:        NewResultCache(cfg.Query.CacheBytes, cfg.Query.CacheTTL),
		serializer:   NewSerializer(cfg.Query.MaxResultBytes),
		logger:       logger,
	}
}

// Admission returns the admission controller.
func (e *Executor) Admission() *AdmissionController {
	return e.admission
}

// ValidateCustomSQL validates that a user-supplied SQL query is a single read-only SELECT
// referencing only allowed DuckLake telemetry tables and safe functions.
func (e *Executor) ValidateCustomSQL(ctx context.Context, rawSQL string) error {
	_, err := e.ValidateAndExtractSignals(ctx, rawSQL)
	return err
}

// ValidateAndExtractSignals validates rawSQL under admission control and query timeout,
// returning the deduplicated telemetry signals referenced by the query AST.
func (e *Executor) ValidateAndExtractSignals(ctx context.Context, rawSQL string) ([]string, error) {
	releaseSlot, err := e.admission.AcquireSlot(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseSlot()

	timeout := e.cfg.Query.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	valCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	return ValidateAndExtractSignals(valCtx, e.executorRepo.SerializeSQL, rawSQL)
}

func encodeArgsKey(args []any, formatKey string) string {
	if len(args) == 0 {
		return "[]|" + formatKey
	}
	if b, err := json.Marshal(args); err == nil {
		return string(b) + "|" + formatKey
	}
	return fmt.Sprintf("%#v|%s", args, formatKey)
}

// Execute runs an analytical query through admission control, caching, and serialization.
func (e *Executor) Execute(
	ctx context.Context,
	endpoint string,
	querySQL string,
	args []any,
	acceptHeader string,
) ([]byte, string, int64, bool, error) {
	return e.ExecuteWithScanCheck(ctx, endpoint, querySQL, args, acceptHeader, nil)
}

// ExecuteWithScanCheck runs an analytical query, checking the result cache first so cache hits
// avoid metadata scan estimation, then running scanCheck (if non-nil) before DuckDB execution.
func (e *Executor) ExecuteWithScanCheck(
	ctx context.Context,
	endpoint string,
	querySQL string,
	args []any,
	acceptHeader string,
	scanCheck func(context.Context) error,
) ([]byte, string, int64, bool, error) {
	// Normalize Accept header to canonical response format to prevent cache fragmentation
	isJSON := strings.Contains(acceptHeader, "application/json")
	formatKey := "arrow"
	if isJSON {
		formatKey = "json"
	}

	// 1. Result Cache lookup
	cacheKey := GenerateKey(endpoint, querySQL, encodeArgsKey(args, formatKey))
	if cached, hit := e.cache.Get(cacheKey); hit {
		return cached.Data, cached.ContentType, cached.RowCount, true, nil
	}

	// 2. Admission Control (Worker Pool & Queue Backpressure)
	releaseSlot, err := e.admission.AcquireSlot(ctx)
	if err != nil {
		return nil, "", 0, false, err
	}
	defer releaseSlot()

	// 3. Execution Timeout Sandboxing
	timeout := e.cfg.Query.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 4. Optional Partition Scan Limit Check (after cache miss, inside timeout/admission)
	if scanCheck != nil {
		if err := scanCheck(queryCtx); err != nil {
			return nil, "", 0, false, err
		}
	}

	// 5. Query Execution on DuckDB
	e.logger.Debug("Executing DuckDB query",
		zap.String("endpoint", endpoint),
		zap.String("sql", querySQL),
		zap.Any("args", args),
	)
	rows, err := e.executorRepo.Query(queryCtx, querySQL, args...)
	if err != nil {
		return nil, "", 0, false, fmt.Errorf("duckdb query execution failed: %w", err)
	}
	defer func() { _ = rows.Close() }()

	// 5. Result Serialization (Arrow IPC stream default, JSON fallback)
	var data []byte
	var rowCount int64
	var contentType string

	if isJSON {
		contentType = "application/json"
		data, rowCount, err = e.serializer.RowsToJSON(rows)
	} else {
		contentType = "application/vnd.apache.arrow.stream"
		data, rowCount, err = e.serializer.RowsToArrowIPC(rows)
	}

	if err != nil {
		return nil, "", 0, false, err
	}

	// 6. Populate Cache
	e.cache.Set(cacheKey, data, rowCount, contentType)

	return data, contentType, rowCount, false, nil
}
