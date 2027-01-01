package db

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed migrations/*
var migrationsFS embed.FS

// RunDuckLakeMigrations executes all *.up.sql DDL migrations in migrations/ducklake in lexicographical order.
func RunDuckLakeMigrations(sqlDB *sql.DB) error {
	const dir = "migrations/ducklake"
	entries, err := migrationsFS.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to list ducklake migration files: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".up.sql") {
			continue
		}

		filePath := dir + "/" + entry.Name()
		content, err := migrationsFS.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("failed to read ducklake migration %s: %w", entry.Name(), err)
		}

		for stmt := range strings.SplitSeq(string(content), ";") {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			if _, err := sqlDB.Exec(stmt); err != nil {
				if !strings.Contains(err.Error(), "already partitioned") {
					return fmt.Errorf("ducklake migration %s failed on %q: %w", entry.Name(), stmt, err)
				}
			}
		}
	}
	return nil
}

// RunMigrations applies database migrations based on the driver.
func RunMigrations(sqlDB *sql.DB, driverName string) error {
	var (
		dbDriver database.Driver
		err      error
	)

	switch driverName {
	case "sqlite":
		dbDriver, err = sqlite.WithInstance(sqlDB, &sqlite.Config{})
		if err != nil {
			return fmt.Errorf("failed to create sqlite migrate driver: %w", err)
		}
	case "postgres":
		dbDriver, err = postgres.WithInstance(sqlDB, &postgres.Config{})
		if err != nil {
			return fmt.Errorf("failed to create postgres migrate driver: %w", err)
		}
	default:
		return fmt.Errorf("unsupported database driver for migrations: %s", driverName)
	}

	sourceSubdir := fmt.Sprintf("migrations/%s", driverName)
	sourceDriver, err := iofs.New(migrationsFS, sourceSubdir)
	if err != nil {
		return fmt.Errorf("failed to load migration sources for %s: %w", sourceSubdir, err)
	}

	m, err := migrate.NewWithInstance("iofs", sourceDriver, driverName, dbDriver)
	if err != nil {
		return fmt.Errorf("failed to initialize migrate instance: %w", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("failed to run migrations for %s: %w", driverName, err)
	}

	return nil
}
