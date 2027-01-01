package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/db"
	_ "github.com/lib/pq"
)

type postgresCatalogRepository struct {
	db *sql.DB
}

var _ CatalogRepository = (*postgresCatalogRepository)(nil)

// NewPostgresCatalogRepository creates a new CatalogRepository backed by PostgreSQL.
func NewPostgresCatalogRepository(sqlDB *sql.DB) CatalogRepository {
	return &postgresCatalogRepository{db: sqlDB}
}

func (p *postgresCatalogRepository) RecordService(ctx context.Context, name string, signal string, timestamp time.Time) error {
	return p.RecordServices(ctx, []string{name}, signal, timestamp)
}

func (p *postgresCatalogRepository) RecordServices(ctx context.Context, names []string, signal string, timestamp time.Time) error {
	if len(names) == 0 {
		return nil
	}

	hasTraces := false
	hasMetrics := false
	hasLogs := false
	switch strings.ToLower(signal) {
	case "traces":
		hasTraces = true
	case "metrics":
		hasMetrics = true
	case "logs":
		hasLogs = true
	}

	if timestamp.IsZero() {
		timestamp = time.Now().UTC()
	}

	return db.WithTx(ctx, p.db, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO services (name, has_traces, has_metrics, has_logs, first_seen_at, last_seen_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT(name) DO UPDATE SET
				has_traces = CASE WHEN EXCLUDED.has_traces = TRUE THEN TRUE ELSE services.has_traces END,
				has_metrics = CASE WHEN EXCLUDED.has_metrics = TRUE THEN TRUE ELSE services.has_metrics END,
				has_logs = CASE WHEN EXCLUDED.has_logs = TRUE THEN TRUE ELSE services.has_logs END,
				last_seen_at = EXCLUDED.last_seen_at;
		`)
		if err != nil {
			return fmt.Errorf("failed to prepare postgres insert: %w", err)
		}
		defer func() { _ = stmt.Close() }()

		for _, raw := range names {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				continue
			}

			if _, err := stmt.ExecContext(ctx, trimmed, hasTraces, hasMetrics, hasLogs, timestamp, timestamp); err != nil {
				return fmt.Errorf("failed to execute postgres service insert for %s: %w", trimmed, err)
			}
		}
		return nil
	})
}

func (p *postgresCatalogRepository) ListServices(ctx context.Context) ([]string, error) {
	rows, err := p.db.QueryContext(ctx, "SELECT name FROM services ORDER BY name ASC")
	if err != nil {
		return nil, fmt.Errorf("failed to query postgres services: %w", err)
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

func (p *postgresCatalogRepository) ListServicesDetailed(ctx context.Context) ([]ServiceRecord, error) {
	rows, err := p.db.QueryContext(ctx, `
		SELECT name, has_traces, has_metrics, has_logs, first_seen_at, last_seen_at
		FROM services
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query postgres services detailed: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var records []ServiceRecord
	for rows.Next() {
		var (
			name        string
			hasTraces   bool
			hasMetrics  bool
			hasLogs     bool
			firstSeenAt time.Time
			lastSeenAt  time.Time
		)
		if err := rows.Scan(&name, &hasTraces, &hasMetrics, &hasLogs, &firstSeenAt, &lastSeenAt); err != nil {
			return nil, fmt.Errorf("failed to scan detailed postgres service: %w", err)
		}

		signals := make([]string, 0, 3)
		if hasTraces {
			signals = append(signals, "traces")
		}
		if hasMetrics {
			signals = append(signals, "metrics")
		}
		if hasLogs {
			signals = append(signals, "logs")
		}

		records = append(records, ServiceRecord{
			Name:        name,
			HasTraces:   hasTraces,
			HasMetrics:  hasMetrics,
			HasLogs:     hasLogs,
			Signals:     signals,
			FirstSeenAt: firstSeenAt,
			LastSeenAt:  lastSeenAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}
