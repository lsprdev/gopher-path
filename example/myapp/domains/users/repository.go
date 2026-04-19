package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lsprdev/gopher-path/pkg/database"
)

// ErrNotFound is returned when a user cannot be found.
var ErrNotFound = errors.New("user not found")

// UserRepository extends the generic Repository with a user-specific query.
type UserRepository interface {
	database.Repository[User]
	FindByEmail(ctx context.Context, email string) (*User, error)
}

type sqliteRepo struct{ db database.DB }

// NewRepository returns a UserRepository backed by the given database.DB.
func NewRepository(db database.DB) UserRepository {
	return &sqliteRepo{db: db}
}

func (r *sqliteRepo) Create(ctx context.Context, u *User) error {
	now := time.Now()
	res, err := r.db.Exec(ctx,
		`INSERT INTO users (name, email, password, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		u.Name, u.Email, u.Password, now, now,
	)
	if err != nil {
		return fmt.Errorf("users repo: create: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("users repo: last insert id: %w", err)
	}
	u.ID = id
	u.CreatedAt = now
	u.UpdatedAt = now
	return nil
}

func (r *sqliteRepo) FindByID(ctx context.Context, id int64) (*User, error) {
	row := r.db.QueryRow(ctx,
		`SELECT id, name, email, password, created_at, updated_at FROM users WHERE id = ?`, id,
	)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *sqliteRepo) FindByEmail(ctx context.Context, email string) (*User, error) {
	row := r.db.QueryRow(ctx,
		`SELECT id, name, email, password, created_at, updated_at FROM users WHERE email = ?`, email,
	)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *sqliteRepo) FindAll(ctx context.Context) ([]User, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, name, email, password, created_at, updated_at FROM users ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("users repo: find all: %w", err)
	}
	defer rows.Close()

	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("users repo: scan: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *sqliteRepo) Update(ctx context.Context, u *User) error {
	u.UpdatedAt = time.Now()
	_, err := r.db.Exec(ctx,
		`UPDATE users SET name = ?, email = ?, updated_at = ? WHERE id = ?`,
		u.Name, u.Email, u.UpdatedAt, u.ID,
	)
	if err != nil {
		return fmt.Errorf("users repo: update: %w", err)
	}
	return nil
}

func (r *sqliteRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.Exec(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("users repo: delete: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("users repo: delete rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanUser(row *sql.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.CreatedAt, &u.UpdatedAt)
	return &u, err
}
