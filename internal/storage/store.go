// Package storage persists one versioned private document per workspace.
package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

var ErrConflict = errors.New("workspace version conflict")

func Open(ctx context.Context, dsn string) (*Store, error) {
	driver := "sqlite"
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		driver = "pgx"
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		db.SetMaxOpenConns(1)
		if _, err = db.ExecContext(ctx, "PRAGMA busy_timeout=5000"); err != nil {
			db.Close()
			return nil, err
		}
	}
	if err = migrate(ctx, db, driver); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func migrate(ctx context.Context, db *sql.DB, driver string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if driver == "pgx" {
		if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(18749612)"); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS cmc_migrations (version INTEGER PRIMARY KEY)"); err != nil {
		return err
	}
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(version),0) FROM cmc_migrations").Scan(&version); err != nil {
		return err
	}
	migrations := []string{`CREATE TABLE cmc_workspaces (
 workspace TEXT PRIMARY KEY,
 version BIGINT NOT NULL CHECK(version > 0),
 document BYTEA NOT NULL
 )`, alertMigration}
	if version > len(migrations) {
		return fmt.Errorf("unsupported database version %d", version)
	}
	for i := version; i < len(migrations); i++ {
		if _, err = tx.ExecContext(ctx, migrations[i]); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO cmc_migrations(version) VALUES($1)", i+1); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

// Load returns version zero for a missing workspace.
func (s *Store) Load(ctx context.Context, workspace string) (int64, []byte, error) {
	var version int64
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT version,document FROM cmc_workspaces WHERE workspace=$1", workspace).Scan(&version, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, nil
	}
	return version, data, err
}

// Version returns the storage generation without reading the document, or zero
// for a missing workspace.
func (s *Store) Version(ctx context.Context, workspace string) (int64, error) {
	var version int64
	err := s.db.QueryRowContext(ctx, "SELECT version FROM cmc_workspaces WHERE workspace=$1", workspace).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return version, err
}

func (s *Store) Save(ctx context.Context, workspace string, version int64, data []byte) error {
	return s.SaveWithAlerts(ctx, workspace, version, data, nil, nil)
}

func (s *Store) SaveWithAlerts(ctx context.Context, workspace string, version int64, data []byte, alerts []Alert, removed []RemovedRoute) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var result sql.Result
	if version == 0 {
		result, err = tx.ExecContext(ctx, "INSERT INTO cmc_workspaces(workspace,version,document) VALUES($1,1,$2) ON CONFLICT(workspace) DO NOTHING", workspace, data)
	} else {
		result, err = tx.ExecContext(ctx, "UPDATE cmc_workspaces SET document=$1,version=version+1 WHERE workspace=$2 AND version=$3", data, workspace, version)
	}
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	if err = saveAlerts(ctx, tx, workspace, alerts, removed); err != nil {
		return err
	}
	return tx.Commit()
}
