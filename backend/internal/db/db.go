package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Open initializes, connects, migrates, and returns a *sql.DB connection pool.
func Open(driverName, dsn string) (_ *sql.DB, err error) {
	driver := strings.ToLower(strings.TrimSpace(driverName))
	switch driver {
	case "sqlite", "sqlite3":
		if dsn == "" {
			dsn = "data/rta.db"
		}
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
		defer func() {
			if err != nil {
				_ = sqlDB.Close()
			}
		}()

		// SQLite supports a single writer; serialize pool writes and enable WAL + busy_timeout to prevent SQLITE_BUSY.
		sqlDB.SetMaxOpenConns(1)
		if _, err = sqlDB.Exec("PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;"); err != nil {
			return nil, fmt.Errorf("failed to configure sqlite pragmas: %w", err)
		}
		if err = RunMigrations(sqlDB, "sqlite"); err != nil {
			return nil, fmt.Errorf("sqlite migrations failed: %w", err)
		}
		return sqlDB, nil

	case "postgres", "postgresql":
		if dsn == "" {
			return nil, fmt.Errorf("postgres DSN cannot be empty")
		}
		sqlDB, err := sql.Open("postgres", dsn)
		if err != nil {
			return nil, fmt.Errorf("failed to open postgres database: %w", err)
		}
		defer func() {
			if err != nil {
				_ = sqlDB.Close()
			}
		}()

		sqlDB.SetMaxOpenConns(25)
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetConnMaxLifetime(5 * time.Minute)

		if err = RunMigrations(sqlDB, "postgres"); err != nil {
			return nil, fmt.Errorf("postgres migrations failed: %w", err)
		}
		return sqlDB, nil

	default:
		return nil, fmt.Errorf("unsupported database driver %q (expected 'sqlite' or 'postgres')", driverName)
	}
}
