package db

import (
	"errors"
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	pgx5 "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"pep-po-tool/migrations"
)

// RunMigrations applies all pending up migrations embedded in migrations.Files.
func RunMigrations(databaseURL string) error {
	m, cleanup, err := newMigrator(databaseURL)
	if err != nil {
		return err
	}
	defer cleanup()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// RollbackOne steps back the most recent migration.
func RollbackOne(databaseURL string) error {
	m, cleanup, err := newMigrator(databaseURL)
	if err != nil {
		return err
	}
	defer cleanup()

	if err := m.Steps(-1); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("rollback migration: %w", err)
	}
	return nil
}

// MigrationVersion returns the current schema version and dirty flag.
func MigrationVersion(databaseURL string) (uint, bool, error) {
	m, cleanup, err := newMigrator(databaseURL)
	if err != nil {
		return 0, false, err
	}
	defer cleanup()

	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	return version, dirty, err
}

func newMigrator(databaseURL string) (*migrate.Migrate, func(), error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, func() {}, fmt.Errorf("DATABASE_URL is required for migrations")
	}

	connCfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, func() {}, fmt.Errorf("parse migration database URL: %w", err)
	}
	configurePGXConn(connCfg)

	sqlDB := stdlib.OpenDB(*connCfg)
	dbDriver, err := pgx5.WithInstance(sqlDB, &pgx5.Config{})
	if err != nil {
		_ = sqlDB.Close()
		return nil, func() {}, fmt.Errorf("create pgx5 migration driver: %w", err)
	}

	sourceDriver, err := iofs.New(migrations.Files, ".")
	if err != nil {
		_ = dbDriver.Close()
		return nil, func() {}, fmt.Errorf("create iofs migration source: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", sourceDriver, "pgx5", dbDriver)
	if err != nil {
		_ = dbDriver.Close()
		return nil, func() {}, fmt.Errorf("create migrator: %w", err)
	}

	cleanup := func() {
		_, _ = m.Close()
	}
	return m, cleanup, nil
}
