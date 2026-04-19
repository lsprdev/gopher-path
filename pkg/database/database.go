// Package database defines the core DB and Repository interfaces used throughout
// the framework. Concrete adapters (SQLite, PostgreSQL, …) implement these
// interfaces, making it trivial to swap the underlying database without touching
// business logic.
package database

import (
	"context"
	"database/sql"
)

// DB is the primary interface every database adapter must implement.
// It mirrors the most useful methods from *sql.DB while remaining adapter-agnostic.
type DB interface {
	// Exec executes a query that does not return rows (INSERT, UPDATE, DELETE, …).
	Exec(ctx context.Context, query string, args ...any) (sql.Result, error)

	// Query executes a query that returns multiple rows.
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)

	// QueryRow executes a query that returns at most one row.
	QueryRow(ctx context.Context, query string, args ...any) *sql.Row

	// Begin starts a new database transaction.
	Begin(ctx context.Context) (Tx, error)

	// Migrate runs the supplied DDL/DML queries in order.
	// Use this for schema creation at application startup.
	Migrate(ctx context.Context, queries []string) error

	// Close releases all database resources.
	Close() error
}

// Tx represents an active database transaction.
type Tx interface {
	Exec(ctx context.Context, query string, args ...any) (sql.Result, error)
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) *sql.Row
	Commit() error
	Rollback() error
}

// Repository is a generic CRUD contract for a domain entity of type T.
// Implement this interface inside your domain's model layer to keep
// persistence concerns out of services and controllers.
//
// Example:
//
//	type UserRepository interface {
//	    database.Repository[User]
//	    FindByEmail(ctx context.Context, email string) (*User, error)
//	}
type Repository[T any] interface {
	Create(ctx context.Context, entity *T) error
	FindByID(ctx context.Context, id int64) (*T, error)
	FindAll(ctx context.Context) ([]T, error)
	Update(ctx context.Context, entity *T) error
	Delete(ctx context.Context, id int64) error
}
