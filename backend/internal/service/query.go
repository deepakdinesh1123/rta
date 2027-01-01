package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/query"
	"go.uber.org/zap"
)

// QueryService defines domain operations for running pre-baked and custom analytical queries.
type QueryService interface {
	QueryTraces(ctx context.Context, req api.TracesQueryRequest, acceptHeader string) ([]byte, string, int64, bool, error)
	QueryMetrics(ctx context.Context, req api.MetricsQueryRequest, acceptHeader string) ([]byte, string, int64, bool, error)
	QueryLogs(ctx context.Context, req api.LogsQueryRequest, acceptHeader string) ([]byte, string, int64, bool, error)
	ExecuteCustomQuery(ctx context.Context, req api.CustomQueryRequest, acceptHeader string) ([]byte, string, int64, bool, error)
}

type queryService struct {
	executor *query.Executor
	logger   *zap.Logger
}

var _ QueryService = (*queryService)(nil)

// NewQueryService creates a QueryService instance.
func NewQueryService(executor *query.Executor, logger *zap.Logger) QueryService {
	return &queryService{
		executor: executor,
		logger:   logger,
	}
}

// QueryTraces handles standard traces queries with partition scoping.
func (s *queryService) QueryTraces(ctx context.Context, req api.TracesQueryRequest, acceptHeader string) ([]byte, string, int64, bool, error) {
	// Layer 1: Time range validation
	if err := s.executor.Admission().ValidateTimeRange(req.TimeRange.StartTimeUnixNano, req.TimeRange.EndTimeUnixNano); err != nil {
		return nil, "", 0, false, err
	}

	var services []string
	if req.Services != nil {
		services = *req.Services
	}
	scanCheck := func(qCtx context.Context) error {
		_, err := s.executor.Admission().CheckScanLimit(qCtx, "traces", services, req.TimeRange.StartTimeUnixNano, req.TimeRange.EndTimeUnixNano)
		return err
	}

	sqlQuery, args := query.BuildTracesQuery(req)
	return s.executor.ExecuteWithScanCheck(ctx, "/api/v1/traces", sqlQuery, args, acceptHeader, scanCheck)
}

// QueryMetrics handles standard metrics queries with partition scoping.
func (s *queryService) QueryMetrics(ctx context.Context, req api.MetricsQueryRequest, acceptHeader string) ([]byte, string, int64, bool, error) {
	// Layer 1: Time range validation
	if err := s.executor.Admission().ValidateTimeRange(req.TimeRange.StartTimeUnixNano, req.TimeRange.EndTimeUnixNano); err != nil {
		return nil, "", 0, false, err
	}

	var services []string
	if req.Services != nil {
		services = *req.Services
	}
	scanCheck := func(qCtx context.Context) error {
		_, err := s.executor.Admission().CheckScanLimit(qCtx, "metrics", services, req.TimeRange.StartTimeUnixNano, req.TimeRange.EndTimeUnixNano)
		return err
	}

	sqlQuery, args := query.BuildMetricsQuery(req)
	return s.executor.ExecuteWithScanCheck(ctx, "/api/v1/metrics", sqlQuery, args, acceptHeader, scanCheck)
}

// QueryLogs handles standard logs queries with partition scoping.
func (s *queryService) QueryLogs(ctx context.Context, req api.LogsQueryRequest, acceptHeader string) ([]byte, string, int64, bool, error) {
	// Layer 1: Time range validation
	if err := s.executor.Admission().ValidateTimeRange(req.TimeRange.StartTimeUnixNano, req.TimeRange.EndTimeUnixNano); err != nil {
		return nil, "", 0, false, err
	}

	var services []string
	if req.Services != nil {
		services = *req.Services
	}
	scanCheck := func(qCtx context.Context) error {
		_, err := s.executor.Admission().CheckScanLimit(qCtx, "logs", services, req.TimeRange.StartTimeUnixNano, req.TimeRange.EndTimeUnixNano)
		return err
	}

	sqlQuery, args := query.BuildLogsQuery(req)
	return s.executor.ExecuteWithScanCheck(ctx, "/api/v1/logs", sqlQuery, args, acceptHeader, scanCheck)
}

// ExecuteCustomQuery handles custom SQL queries with AST validation and partition scoping.
func (s *queryService) ExecuteCustomQuery(ctx context.Context, req api.CustomQueryRequest, acceptHeader string) ([]byte, string, int64, bool, error) {
	// Layer 1: Time range validation
	if err := s.executor.Admission().ValidateTimeRange(req.TimeRange.StartTimeUnixNano, req.TimeRange.EndTimeUnixNano); err != nil {
		return nil, "", 0, false, err
	}

	// Layer 2: AST validation (single read-only SELECT over allowed DuckLake tables)
	signals, err := s.executor.ValidateAndExtractSignals(ctx, req.Sql)
	if err != nil {
		return nil, "", 0, false, err
	}

	// Layer 3: Partition scan estimation for AST-referenced signals
	scanCheck := func(qCtx context.Context) error {
		for _, sig := range signals {
			if _, err := s.executor.Admission().CheckScanLimit(qCtx, sig, nil, req.TimeRange.StartTimeUnixNano, req.TimeRange.EndTimeUnixNano); err != nil {
				return err
			}
		}
		return nil
	}

	// Enforce mandatory time range scoping on all referenced DuckLake telemetry tables
	scopedSQL := query.ScopeCustomSQLToTimeRange(
		strings.TrimRight(strings.TrimSpace(req.Sql), ";"),
		req.TimeRange.StartTimeUnixNano,
		req.TimeRange.EndTimeUnixNano,
	)

	// Always enforce a bounded row limit (default 1000, max 10000)
	limit := 1000
	if req.Limit != nil && *req.Limit > 0 {
		limit = *req.Limit
		if limit > 10000 {
			limit = 10000
		}
	}
	execSQL := fmt.Sprintf("SELECT * FROM (%s\n) AS _rta_custom_q LIMIT %d", scopedSQL, limit)

	return s.executor.ExecuteWithScanCheck(ctx, "/api/v1/query", execSQL, nil, acceptHeader, scanCheck)
}
