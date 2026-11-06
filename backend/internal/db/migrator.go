package db

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed migrations/*
var migrationsFS embed.FS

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

