package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type sqliteDB struct {
	db *sql.DB
}

func newSQLiteDB(dsn string) (*sqliteDB, error) {
	if dsn == "" {
		dsn = "data/rta.db"
	}

	// Create directory if DSN is a local file path
	if !strings.HasPrefix(dsn, "file:") && dsn != ":memory:" && !strings.Contains(dsn, "mode=memory") {
		dir := filepath.Dir(dsn)
		if dir != "." && dir != "/" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("failed to create sqlite directory %s: %w", dir, err)
			}
		}
	}

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite database: %w", err)
	}

	// Optimize SQLite concurrency
	if _, err := sqlDB.Exec(`
		PRAGMA journal_mode = WAL;
		PRAGMA synchronous = NORMAL;
		PRAGMA busy_timeout = 5000;
	`); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to configure sqlite pragmas: %w", err)
	}

	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	// Run migrations
	if err := RunMigrations(sqlDB, "sqlite"); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to run sqlite migrations: %w", err)
	}

	return &sqliteDB{db: sqlDB}, nil
}

func (s *sqliteDB) Close() error {
	return s.db.Close()
}

func (s *sqliteDB) Driver() string {
	return "sqlite"
}

func (s *sqliteDB) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *sqliteDB) RecordService(ctx context.Context, name string, signal string, timestamp time.Time) error {
	return s.RecordServices(ctx, []string{name}, signal, timestamp)
}

func (s *sqliteDB) RecordServices(ctx context.Context, names []string, signal string, timestamp time.Time) error {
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

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin sqlite tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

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

	seen := make(map[string]struct{})
	for _, raw := range names {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed == "unknown_service" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}

		if _, err := stmt.ExecContext(ctx, trimmed, hasTraces, hasMetrics, hasLogs, tsUnix, tsUnix); err != nil {
			return fmt.Errorf("failed to execute sqlite service insert for %s: %w", trimmed, err)
		}
	}

	return tx.Commit()
}

func (s *sqliteDB) ListServices(ctx context.Context) ([]string, error) {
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

func (s *sqliteDB) ListServicesDetailed(ctx context.Context) ([]ServiceRecord, error) {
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

