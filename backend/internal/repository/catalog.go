package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ServiceRecord represents persistent catalog metadata for a registered service table row.
type ServiceRecord struct {
	Name        string    `json:"name"`
	HasTraces   bool      `json:"has_traces"`
	HasMetrics  bool      `json:"has_metrics"`
	HasLogs     bool      `json:"has_logs"`
	Signals     []string  `json:"signals"`
	FirstSeenAt time.Time `json:"first_seen_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

// CatalogRepository defines the repository contract for the services catalog database table.
type CatalogRepository interface {
	RecordService(ctx context.Context, name string, signal string, timestamp time.Time) error
	RecordServices(ctx context.Context, names []string, signal string, timestamp time.Time) error
	ListServices(ctx context.Context) ([]string, error)
	ListServicesDetailed(ctx context.Context) ([]ServiceRecord, error)
}

// NewCatalogRepository instantiates a CatalogRepository implementation based on the database driver.
func NewCatalogRepository(db *sql.DB, driverName string) (CatalogRepository, error) {
	driver := strings.ToLower(strings.TrimSpace(driverName))
	switch driver {
	case "sqlite", "sqlite3":
		return NewSQLiteCatalogRepository(db), nil
	case "postgres", "postgresql":
		return NewPostgresCatalogRepository(db), nil
	default:
		return nil, fmt.Errorf("unsupported database driver %q (expected 'sqlite' or 'postgres')", driverName)
	}
}
