// Package sqlite provides a SQLite adapter for the database.DB interface
// using the pure-Go modernc.org/sqlite driver (no CGO required).
package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lsprdev/gopher-path/pkg/database"
	_ "modernc.org/sqlite" // register the "sqlite" driver
)

type db struct {
	raw *sql.DB
}

// New opens a SQLite database at the given data source name and returns a
// database.DB implementation. Common DSNs:
//   - "file:app.db?cache=shared&_fk=true"   – disk-based
//   - ":memory:"                              – in-memory (tests)
func New(dsn string) (database.DB, error) {
	raw, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %q: %w", dsn, err)
	}
	if err := raw.Ping(); err != nil {
		return nil, fmt.Errorf("sqlite: ping %q: %w", dsn, err)
	}
	// Enable WAL for better concurrent read performance.
	if _, err := raw.Exec("PRAGMA journal_mode=WAL;"); err != nil {
		return nil, fmt.Errorf("sqlite: enable WAL: %w", err)
	}
	// Enforce foreign-key constraints (disabled by default in SQLite).
	if _, err := raw.Exec("PRAGMA foreign_keys=ON;"); err != nil {
		return nil, fmt.Errorf("sqlite: enable FK: %w", err)
	}
	return &db{raw: raw}, nil
}

func (d *db) Exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return d.raw.ExecContext(ctx, q, args...)
}

func (d *db) Query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return d.raw.QueryContext(ctx, q, args...)
}

func (d *db) QueryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return d.raw.QueryRowContext(ctx, q, args...)
}

func (d *db) Begin(ctx context.Context) (database.Tx, error) {
	t, err := d.raw.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("sqlite: begin tx: %w", err)
	}
	return &tx{raw: t}, nil
}

func (d *db) Migrate(ctx context.Context, queries []string) error {
	for i, q := range queries {
		if _, err := d.raw.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("sqlite: migration[%d] failed: %w\n→ %s", i, err, q)
		}
	}
	return nil
}

func (d *db) Close() error { return d.raw.Close() }

// ---- transaction ----

type tx struct{ raw *sql.Tx }

func (t *tx) Exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return t.raw.ExecContext(ctx, q, args...)
}
func (t *tx) Query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return t.raw.QueryContext(ctx, q, args...)
}
func (t *tx) QueryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return t.raw.QueryRowContext(ctx, q, args...)
}
func (t *tx) Commit() error   { return t.raw.Commit() }
func (t *tx) Rollback() error { return t.raw.Rollback() }
