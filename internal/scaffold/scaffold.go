// Package scaffold generates new gopher-path projects from embedded templates.
package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

// data is passed to every template.
type data struct {
	Name    string // project name, e.g. "my-api"
	Module  string // go module path, e.g. "github.com/acme/my-api"
	PkgName string // Go-safe package name, e.g. "myapi"
}

// NewProject scaffolds a complete gopher-path project at ./<name>.
func NewProject(name string) error {
	module := name
	pkgName := toPackageName(name)

	d := data{
		Name:    name,
		Module:  module,
		PkgName: pkgName,
	}

	// ── directories ──────────────────────────────────────────────────────────
	dirs := []string{
		name,
		filepath.Join(name, "config"),
		filepath.Join(name, "domains", "users"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("mkdir %q: %w", dir, err)
		}
	}

	// ── files ─────────────────────────────────────────────────────────────────
	files := map[string]string{
		filepath.Join(name, "go.mod"):                            goModTmpl,
		filepath.Join(name, "main.go"):                           mainTmpl,
		filepath.Join(name, ".env.example"):                      envExampleTmpl,
		filepath.Join(name, "config", "config.go"):               configTmpl,
		filepath.Join(name, "domains", "users", "model.go"):      modelTmpl,
		filepath.Join(name, "domains", "users", "repository.go"): repositoryTmpl,
		filepath.Join(name, "domains", "users", "service.go"):    serviceTmpl,
		filepath.Join(name, "domains", "users", "controller.go"): controllerTmpl,
	}

	for path, tmplStr := range files {
		if err := writeTemplate(path, tmplStr, d); err != nil {
			return err
		}
	}
	return nil
}

func writeTemplate(path, tmplStr string, d data) error {
	tmpl, err := template.New(filepath.Base(path)).Parse(tmplStr)
	if err != nil {
		return fmt.Errorf("parse template %q: %w", path, err)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %q: %w", path, err)
	}
	defer f.Close()
	if err := tmpl.Execute(f, d); err != nil {
		return fmt.Errorf("execute template %q: %w", path, err)
	}
	return nil
}

// toPackageName converts a project name to a valid Go package name.
func toPackageName(name string) string {
	name = strings.ToLower(name)
	name = strings.ReplaceAll(name, "-", "")
	name = strings.ReplaceAll(name, "_", "")
	if name == "" {
		return "app"
	}
	return name
}

// ── templates ────────────────────────────────────────────────────────────────

var goModTmpl = `module {{.Module}}

go 1.22.0

require github.com/lsprdev/gopher-path v0.1.0
`

var envExampleTmpl = `# Copy this file to .env and fill in the values.
PORT=8080
JWT_SECRET=change-me-to-a-long-random-secret
DATABASE_DSN=file:app.db?cache=shared&_fk=true
DEBUG=false
`

var configTmpl = `package config

import "os"

// Config holds all runtime configuration.
type Config struct {
	Port        string
	JWTSecret   string
	DatabaseDSN string
	Debug       bool
}

// Load reads configuration from environment variables with safe defaults.
func Load() *Config {
	return &Config{
		Port:        getenv("PORT", "8080"),
		JWTSecret:   getenv("JWT_SECRET", "dev-secret-change-in-production"),
		DatabaseDSN: getenv("DATABASE_DSN", "file:app.db?cache=shared&_fk=true"),
		Debug:       getenv("DEBUG", "false") == "true",
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
`

var mainTmpl = `// Command {{.Name}} is a gopher-path application.
package main

import (
	"context"
	"log"

	"{{.Module}}/config"
	"{{.Module}}/domains/users"
	"github.com/lsprdev/gopher-path/pkg/admin"
	"github.com/lsprdev/gopher-path/pkg/auth"
	"github.com/lsprdev/gopher-path/pkg/core"
	"github.com/lsprdev/gopher-path/pkg/database/sqlite"
	"github.com/lsprdev/gopher-path/pkg/swagger"
)

func main() {
	cfg := config.Load()

	// Database
	db, err := sqlite.New(cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(context.Background(), users.Migrations); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	// Dependency injection
	jwtMgr := auth.New(cfg.JWTSecret)
	userRepo := users.NewRepository(db)
	userSvc  := users.NewService(userRepo, jwtMgr)
	userCtrl := users.NewController(userSvc)

	// Application
	app := core.New(&core.Config{
		Port:      cfg.Port,
		JWTSecret: cfg.JWTSecret,
		Debug:     cfg.Debug,
	})

	app.Use(core.Recover())
	app.Use(core.Logger())
	app.Use(core.CORS())

	// Public routes
	app.Post("/auth/register", userCtrl.Register,
		core.WithSummary("Register a new account"),
		core.WithTags("auth"),
	)
	app.Post("/auth/login", userCtrl.Login,
		core.WithSummary("Authenticate and receive a JWT"),
		core.WithTags("auth"),
	)

	// Protected routes
	api := app.Group("/api/v1")
	api.Use(auth.Middleware(jwtMgr))

	api.Get("/users", userCtrl.List,
		core.WithSummary("List all users"),
		core.WithTags("users"),
		core.WithProtected(),
	)
	api.Get("/users/{id}", userCtrl.GetByID,
		core.WithSummary("Get a user by ID"),
		core.WithTags("users"),
		core.WithProtected(),
	)
	api.Put("/users/{id}", userCtrl.Update,
		core.WithSummary("Update a user"),
		core.WithTags("users"),
		core.WithProtected(),
	)
	api.Delete("/users/{id}", userCtrl.Delete,
		core.WithSummary("Delete a user"),
		core.WithTags("users"),
		core.WithProtected(),
	)

	// Swagger docs
	swaggerBuilder := swagger.New(swagger.Config{
		Title:     "{{.Name}} API",
		Version:   "1.0.0",
		ServerURL: "http://localhost:" + cfg.Port,
	})
	swaggerHandler := swaggerBuilder.Handler(app.Routes())
	app.Handle("/swagger.json", swaggerHandler)
	app.Handle("/swagger", swaggerHandler)

	// Admin panel
	adminPanel, err := admin.New(admin.Config{Title: "{{.Name}}"})
	if err != nil {
		log.Fatalf("admin: %v", err)
	}
	app.Handle("/admin/", adminPanel.Handler(app.Routes()))

	if err := app.Start(); err != nil {
		log.Fatalf("server: %v", err)
	}
}
`

var modelTmpl = `package users

import "time"

// Migrations is the DDL for the users table.
var Migrations = []string{
	` + "`" + `CREATE TABLE IF NOT EXISTS users (
		id         INTEGER  PRIMARY KEY AUTOINCREMENT,
		name       TEXT     NOT NULL,
		email      TEXT     NOT NULL UNIQUE,
		password   TEXT     NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)` + "`" + `,
}

// User is the core domain entity.
type User struct {
	ID        int64     ` + "`" + `json:"id"` + "`" + `
	Name      string    ` + "`" + `json:"name"` + "`" + `
	Email     string    ` + "`" + `json:"email"` + "`" + `
	Password  string    ` + "`" + `json:"-"` + "`" + `
	CreatedAt time.Time ` + "`" + `json:"created_at"` + "`" + `
	UpdatedAt time.Time ` + "`" + `json:"updated_at"` + "`" + `
}

type CreateRequest struct {
	Name     string ` + "`" + `json:"name"` + "`" + `
	Email    string ` + "`" + `json:"email"` + "`" + `
	Password string ` + "`" + `json:"password"` + "`" + `
}

type UpdateRequest struct {
	Name  string ` + "`" + `json:"name,omitempty"` + "`" + `
	Email string ` + "`" + `json:"email,omitempty"` + "`" + `
}

type LoginRequest struct {
	Email    string ` + "`" + `json:"email"` + "`" + `
	Password string ` + "`" + `json:"password"` + "`" + `
}

type LoginResponse struct {
	Token string ` + "`" + `json:"token"` + "`" + `
	User  *User  ` + "`" + `json:"user"` + "`" + `
}
`

var repositoryTmpl = `package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lsprdev/gopher-path/pkg/database"
)

var ErrNotFound = errors.New("user not found")

type UserRepository interface {
	database.Repository[User]
	FindByEmail(ctx context.Context, email string) (*User, error)
}

type sqliteRepo struct{ db database.DB }

func NewRepository(db database.DB) UserRepository { return &sqliteRepo{db: db} }

func (r *sqliteRepo) Create(ctx context.Context, u *User) error {
	now := time.Now()
	res, err := r.db.Exec(ctx,
		` + "`INSERT INTO users (name, email, password, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`" + `,
		u.Name, u.Email, u.Password, now, now,
	)
	if err != nil {
		return fmt.Errorf("users: create: %w", err)
	}
	u.ID, _ = res.LastInsertId()
	u.CreatedAt, u.UpdatedAt = now, now
	return nil
}

func (r *sqliteRepo) FindByID(ctx context.Context, id int64) (*User, error) {
	row := r.db.QueryRow(ctx,
		` + "`SELECT id, name, email, password, created_at, updated_at FROM users WHERE id = ?`" + `, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *sqliteRepo) FindByEmail(ctx context.Context, email string) (*User, error) {
	row := r.db.QueryRow(ctx,
		` + "`SELECT id, name, email, password, created_at, updated_at FROM users WHERE email = ?`" + `, email)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *sqliteRepo) FindAll(ctx context.Context) ([]User, error) {
	rows, err := r.db.Query(ctx,
		` + "`SELECT id, name, email, password, created_at, updated_at FROM users ORDER BY id`" + `)
	if err != nil {
		return nil, fmt.Errorf("users: find all: %w", err)
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("users: scan: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *sqliteRepo) Update(ctx context.Context, u *User) error {
	u.UpdatedAt = time.Now()
	_, err := r.db.Exec(ctx,
		` + "`UPDATE users SET name = ?, email = ?, updated_at = ? WHERE id = ?`" + `,
		u.Name, u.Email, u.UpdatedAt, u.ID,
	)
	return err
}

func (r *sqliteRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.Exec(ctx, ` + "`DELETE FROM users WHERE id = ?`" + `, id)
	if err != nil {
		return fmt.Errorf("users: delete: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("users: delete rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanUser(row *sql.Row) (*User, error) {
	var u User
	return &u, row.Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.CreatedAt, &u.UpdatedAt)
}
`

var serviceTmpl = `package users

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lsprdev/gopher-path/pkg/auth"
)

type Service struct {
	repo UserRepository
	jwt  *auth.JWT
}

func NewService(repo UserRepository, jwt *auth.JWT) *Service {
	return &Service{repo: repo, jwt: jwt}
}

func (s *Service) Register(ctx context.Context, req *CreateRequest) (*User, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, errors.New("name is required")
	}
	if strings.TrimSpace(req.Email) == "" {
		return nil, errors.New("email is required")
	}
	if len(req.Password) < 6 {
		return nil, errors.New("password must be at least 6 characters")
	}
	u := &User{
		Name:     strings.TrimSpace(req.Name),
		Email:    strings.ToLower(strings.TrimSpace(req.Email)),
		Password: hashPassword(req.Password),
	}
	return u, s.repo.Create(ctx, u)
}

func (s *Service) Login(ctx context.Context, req *LoginRequest) (*LoginResponse, error) {
	u, err := s.repo.FindByEmail(ctx, strings.ToLower(req.Email))
	if err != nil {
		return nil, errors.New("invalid credentials")
	}
	if u.Password != hashPassword(req.Password) {
		return nil, errors.New("invalid credentials")
	}
	token, err := s.jwt.Generate(fmt.Sprintf("%d", u.ID), 24*time.Hour,
		map[string]any{"email": u.Email})
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}
	return &LoginResponse{Token: token, User: u}, nil
}

func (s *Service) List(ctx context.Context) ([]User, error)             { return s.repo.FindAll(ctx) }
func (s *Service) GetByID(ctx context.Context, id int64) (*User, error) { return s.repo.FindByID(ctx, id) }
func (s *Service) Delete(ctx context.Context, id int64) error           { return s.repo.Delete(ctx, id) }

func (s *Service) Update(ctx context.Context, id int64, req *UpdateRequest) (*User, error) {
	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != "" {
		u.Name = strings.TrimSpace(req.Name)
	}
	if req.Email != "" {
		u.Email = strings.ToLower(strings.TrimSpace(req.Email))
	}
	return u, s.repo.Update(ctx, u)
}

func hashPassword(pw string) string {
	sum := sha256.Sum256([]byte(pw))
	return fmt.Sprintf("%x", sum)
}
`

var controllerTmpl = `package users

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/lsprdev/gopher-path/pkg/core"
)

type Controller struct{ svc *Service }

func NewController(svc *Service) *Controller { return &Controller{svc: svc} }

func (c *Controller) Register(ctx *core.Context) error {
	var req CreateRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
	}
	user, err := c.svc.Register(ctx.StdContext(), &req)
	if err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
	}
	return ctx.JSON(http.StatusCreated, user)
}

func (c *Controller) Login(ctx *core.Context) error {
	var req LoginRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
	}
	resp, err := c.svc.Login(ctx.StdContext(), &req)
	if err != nil {
		return ctx.ErrorStatus(http.StatusUnauthorized, err.Error())
	}
	return ctx.JSON(http.StatusOK, resp)
}

func (c *Controller) List(ctx *core.Context) error {
	list, err := c.svc.List(ctx.StdContext())
	if err != nil {
		return err
	}
	if list == nil {
		list = []User{}
	}
	return ctx.JSON(http.StatusOK, list)
}

func (c *Controller) GetByID(ctx *core.Context) error {
	id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
	if err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, "invalid user ID")
	}
	user, err := c.svc.GetByID(ctx.StdContext(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ctx.ErrorStatus(http.StatusNotFound, "user not found")
		}
		return err
	}
	return ctx.JSON(http.StatusOK, user)
}

func (c *Controller) Update(ctx *core.Context) error {
	id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
	if err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, "invalid user ID")
	}
	var req UpdateRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
	}
	user, err := c.svc.Update(ctx.StdContext(), id, &req)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ctx.ErrorStatus(http.StatusNotFound, "user not found")
		}
		return err
	}
	return ctx.JSON(http.StatusOK, user)
}

func (c *Controller) Delete(ctx *core.Context) error {
	id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
	if err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, "invalid user ID")
	}
	if err := c.svc.Delete(ctx.StdContext(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ctx.ErrorStatus(http.StatusNotFound, "user not found")
		}
		return err
	}
	ctx.NoContent(http.StatusNoContent)
	return nil
}
`
