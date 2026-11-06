package db

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ServiceRecord represents metadata for a registered service.
type ServiceRecord struct {
	Name        string    `json:"name"`
	HasTraces   bool      `json:"has_traces"`
	HasMetrics  bool      `json:"has_metrics"`
	HasLogs     bool      `json:"has_logs"`
	Signals     []string  `json:"signals"`
	FirstSeenAt time.Time `json:"first_seen_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

// DB defines the raw SQL storage operations for RTA telemetry catalog without any ORM.
type DB interface {
	Close() error
	Driver() string
	Ping(ctx context.Context) error
	RecordService(ctx context.Context, name string, signal string, timestamp time.Time) error
	RecordServices(ctx context.Context, names []string, signal string, timestamp time.Time) error
	ListServices(ctx context.Context) ([]string, error)
	ListServicesDetailed(ctx context.Context) ([]ServiceRecord, error)
}

// Open initializes and runs migrations on the configured database driver (sqlite or postgres).
func Open(driverName, dsn string) (DB, error) {
	driver := strings.ToLower(strings.TrimSpace(driverName))
	switch driver {
	case "sqlite", "sqlite3":
		return newSQLiteDB(dsn)
	case "postgres", "postgresql":
		return newPostgresDB(dsn)
	default:
		return nil, fmt.Errorf("unsupported database driver %q (expected 'sqlite' or 'postgres')", driverName)
	}
}

