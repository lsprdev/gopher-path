// Command myapp is a complete example application built with the gopher-path framework.
// It demonstrates the MCS architecture with a Users domain, JWT authentication,
// an auto-generated Swagger spec, and the embedded admin panel.
//
// Run:
//
//	cd example/myapp && go run .
//
// Then visit:
//   - http://localhost:8080/admin/         → Admin dashboard
//   - http://localhost:8080/swagger        → Swagger UI
//   - http://localhost:8080/swagger.json   → Raw OpenAPI spec
package main

import (
	"context"
	"log"

	"github.com/lsprdev/gopher-path/example/myapp/config"
	"github.com/lsprdev/gopher-path/example/myapp/domains/users"
	"github.com/lsprdev/gopher-path/pkg/admin"
	"github.com/lsprdev/gopher-path/pkg/auth"
	"github.com/lsprdev/gopher-path/pkg/core"
	"github.com/lsprdev/gopher-path/pkg/database/sqlite"
	"github.com/lsprdev/gopher-path/pkg/swagger"
)

func main() {
	cfg := config.Load()

	// ── Database ──────────────────────────────────────────────────────────────
	db, err := sqlite.New(cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(context.Background(), users.Migrations); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	// ── Dependency Injection ──────────────────────────────────────────────────
	jwtMgr := auth.New(cfg.JWTSecret)

	userRepo := users.NewRepository(db)
	userSvc := users.NewService(userRepo, jwtMgr)
	userCtrl := users.NewController(userSvc)

	// ── Application ───────────────────────────────────────────────────────────
	app := core.New(&core.Config{
		Port:      cfg.Port,
		JWTSecret: cfg.JWTSecret,
		Debug:     cfg.Debug,
	})

	// Global middlewares (order matters — recovery must be first)
	app.Use(core.Recover())
	app.Use(core.Logger())
	app.Use(core.CORS())

	// ── Public routes ─────────────────────────────────────────────────────────
	app.Post("/auth/register", userCtrl.Register,
		core.WithSummary("Register a new account"),
		core.WithTags("auth"),
	)
	app.Post("/auth/login", userCtrl.Login,
		core.WithSummary("Authenticate and receive a JWT"),
		core.WithTags("auth"),
	)

	// ── Protected routes (JWT required) ───────────────────────────────────────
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

	// ── Swagger ───────────────────────────────────────────────────────────────
	swaggerBuilder := swagger.New(swagger.Config{
		Title:       "My App API",
		Description: "Example application built with gopher-path.",
		Version:     "1.0.0",
		ServerURL:   "http://localhost:" + cfg.Port,
	})
	swaggerHandler := swaggerBuilder.Handler(app.Routes())
	app.Handle("/swagger.json", swaggerHandler)
	app.Handle("/swagger", swaggerHandler)

	// ── Admin panel ───────────────────────────────────────────────────────────
	adminPanel, err := admin.New(admin.Config{Title: "My App"})
	if err != nil {
		log.Fatalf("admin: %v", err)
	}
	app.Handle("/admin/", adminPanel.Handler(app.Routes()))

	// ── Start ─────────────────────────────────────────────────────────────────
	if err := app.Start(); err != nil {
		log.Fatalf("server: %v", err)
	}
}
