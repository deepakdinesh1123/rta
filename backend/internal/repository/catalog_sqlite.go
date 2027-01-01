package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/db"
	_ "modernc.org/sqlite"
)

type sqliteCatalogRepository struct {
	db *sql.DB
}

var _ CatalogRepository = (*sqliteCatalogRepository)(nil)

// NewSQLiteCatalogRepository creates a new CatalogRepository backed by SQLite.
func NewSQLiteCatalogRepository(sqlDB *sql.DB) CatalogRepository {
	return &sqliteCatalogRepository{db: sqlDB}
}

func (s *sqliteCatalogRepository) RecordService(ctx context.Context, name string, signal string, timestamp time.Time) error {
	return s.RecordServices(ctx, []string{name}, signal, timestamp)
}

func (s *sqliteCatalogRepository) RecordServices(ctx context.Context, names []string, signal string, timestamp time.Time) error {
	if len(names) == 0 {
		return nil
	}

	hasTraces := 0
	hasMetrics := 0
	hasLogs := 0
	switch strings.ToLower(signal) {
	case "traces":
		hasTraces = 1
	case "metrics":
		hasMetrics = 1
	case "logs":
		hasLogs = 1
	}

	tsUnix := timestamp.UnixNano()
	if tsUnix == 0 {
		tsUnix = time.Now().UTC().UnixNano()
	}

	return db.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO services (name, has_traces, has_metrics, has_logs, first_seen_at, last_seen_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(name) DO UPDATE SET
				has_traces = CASE WHEN excluded.has_traces = 1 THEN 1 ELSE services.has_traces END,
				has_metrics = CASE WHEN excluded.has_metrics = 1 THEN 1 ELSE services.has_metrics END,
				has_logs = CASE WHEN excluded.has_logs = 1 THEN 1 ELSE services.has_logs END,
				last_seen_at = excluded.last_seen_at;
		`)
		if err != nil {
			return fmt.Errorf("failed to prepare sqlite insert: %w", err)
		}
		defer func() { _ = stmt.Close() }()

		for _, raw := range names {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				continue
			}

			if _, err := stmt.ExecContext(ctx, trimmed, hasTraces, hasMetrics, hasLogs, tsUnix, tsUnix); err != nil {
				return fmt.Errorf("failed to execute sqlite service insert for %s: %w", trimmed, err)
			}
		}
		return nil
	})
}

func (s *sqliteCatalogRepository) ListServices(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name FROM services ORDER BY name ASC")
	if err != nil {
		return nil, fmt.Errorf("failed to query sqlite services: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var services []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("failed to scan service name: %w", err)
		}
		services = append(services, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return services, nil
}

func (s *sqliteCatalogRepository) ListServicesDetailed(ctx context.Context) ([]ServiceRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT name, has_traces, has_metrics, has_logs, first_seen_at, last_seen_at
		FROM services
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query sqlite services detailed: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var records []ServiceRecord
	for rows.Next() {
		var (
			name        string
			hasTraces   int
			hasMetrics  int
			hasLogs     int
			firstSeenNs int64
			lastSeenNs  int64
		)
		if err := rows.Scan(&name, &hasTraces, &hasMetrics, &hasLogs, &firstSeenNs, &lastSeenNs); err != nil {
			return nil, fmt.Errorf("failed to scan detailed service: %w", err)
		}

		signals := make([]string, 0, 3)
		if hasTraces == 1 {
			signals = append(signals, "traces")
		}
		if hasMetrics == 1 {
			signals = append(signals, "metrics")
		}
		if hasLogs == 1 {
			signals = append(signals, "logs")
		}

		records = append(records, ServiceRecord{
			Name:        name,
			HasTraces:   hasTraces == 1,
			HasMetrics:  hasMetrics == 1,
			HasLogs:     hasLogs == 1,
			Signals:     signals,
			FirstSeenAt: time.Unix(0, firstSeenNs).UTC(),
			LastSeenAt:  time.Unix(0, lastSeenNs).UTC(),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}
