# 🐹 gopher-path

> A zero-dependency, production-ready Go web framework built entirely on `net/http` (Go 1.22+).

[![Go Version](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

**gopher-path** is an opinionated backend framework for Go developers who want the performance and simplicity of the standard library with the ergonomics of a modern framework. It leverages Go 1.22's improved `http.ServeMux` (native HTTP verb routing and path parameters) to eliminate the need for third-party routers entirely.

---

## ✨ Features

| Feature | Details |
|---|---|
| 🛣️ **Routing** | `GET /users/{id}` — native `net/http` Go 1.22 ServeMux, zero deps |
| 🏗️ **MCS Architecture** | Model · Controller · Service separation enforced by project structure |
| 🗃️ **Database** | SQLite by default via pure-Go driver; swap to PostgreSQL/MySQL via interface |
| 🔐 **JWT Auth** | HMAC-SHA256 tokens, pure stdlib — no external JWT library |
| 📁 **File Storage** | Multipart upload, MIME validation, sanitised filenames |
| 📄 **Swagger / OpenAPI** | Auto-generated OpenAPI 3.0 spec from registered routes |
| 🖥️ **Admin Panel** | Embedded single-page dashboard served from binary (`//go:embed`) |
| 🧰 **CLI** | `gopher-path new <name>` scaffolds a complete project in seconds |

---

## 🚀 Quick Start

### 1. Install the CLI

```bash
go install github.com/lsprdev/gopher-path/cmd/gopher-path@latest
```

### 2. Scaffold a new project

```bash
gopher-path new my-api
cd my-api
go mod tidy
go run .
```

### 3. Open your browser

| URL | Description |
|---|---|
| `http://localhost:8080/admin/` | Admin dashboard |
| `http://localhost:8080/swagger` | Swagger UI |
| `http://localhost:8080/swagger.json` | Raw OpenAPI spec |

---

## 📦 Project Structure

### Framework repository layout

```
gopher-path/
├── cmd/
│   └── gopher-path/        # CLI binary (go install …/cmd/gopher-path)
│       └── main.go
├── pkg/
│   ├── core/               # Router, Context, Middleware
│   │   ├── app.go
│   │   ├── context.go
│   │   ├── middleware.go
│   │   └── router.go
│   ├── database/           # DB interface + generic Repository[T]
│   │   ├── database.go
│   │   └── sqlite/
│   │       └── sqlite.go   # Pure-Go SQLite adapter (no CGO)
│   ├── auth/               # JWT manager + auth middleware
│   │   ├── jwt.go
│   │   └── middleware.go
│   ├── storage/            # Multipart file upload utilities
│   │   └── storage.go
│   ├── swagger/            # OpenAPI 3.0 builder
│   │   └── swagger.go
│   └── admin/              # Embedded admin panel
│       ├── admin.go
│       └── ui/             # HTML/CSS/JS — compiled into the binary
│           ├── index.html
│           └── assets/
│               ├── style.css
│               └── app.js
├── internal/
│   └── scaffold/           # Project scaffolding logic (used by CLI)
│       └── scaffold.go
└── example/
    └── myapp/              # Complete working example
        ├── main.go
        ├── config/
        └── domains/
            └── users/      # Users domain (Model + Repository + Service + Controller)
```

### Generated project layout

```
my-api/
├── go.mod
├── main.go                 # App wiring + server start
├── .env.example
├── config/
│   └── config.go           # Environment-based config
└── domains/
    └── users/              # Example domain — copy to add more
        ├── model.go        # Entity + request/response types + migrations
        ├── repository.go   # database.Repository[User] implementation
        ├── service.go      # Business logic (no HTTP)
        └── controller.go   # HTTP handlers (no SQL)
```

---

## 🏗️ Architecture Overview

gopher-path enforces a strict **MCS (Model · Controller · Service)** separation:

```
HTTP Request
     │
     ▼
 Controller          ← knows about HTTP (core.Context)
     │
     ▼
  Service            ← knows about business rules, calls Repository
     │
     ▼
 Repository          ← knows about SQL, implements database.Repository[T]
     │
     ▼
  database.DB        ← interface — swap SQLite → PostgreSQL with one line
```

---

## 🧩 Usage Examples

### Create a new app

```go
app := core.New(&core.Config{
    Port:      "8080",
    JWTSecret: os.Getenv("JWT_SECRET"),
})

app.Use(core.Recover())
app.Use(core.Logger())
app.Use(core.CORS())
```

### Register routes

```go
// Public
app.Post("/auth/login", userCtrl.Login,
    core.WithSummary("Authenticate and receive a JWT"),
    core.WithTags("auth"),
)

// Protected group
api := app.Group("/api/v1")
api.Use(auth.Middleware(jwtMgr))

api.Get("/users/{id}", userCtrl.GetByID,
    core.WithSummary("Get a user by ID"),
    core.WithTags("users"),
    core.WithProtected(),
)
```

### Write a handler

```go
func (c *Controller) GetByID(ctx *core.Context) error {
    id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
    if err != nil {
        return ctx.ErrorStatus(http.StatusBadRequest, "invalid id")
    }
    user, err := c.svc.GetByID(ctx.StdContext(), id)
    if err != nil {
        return ctx.ErrorStatus(http.StatusNotFound, "user not found")
    }
    return ctx.JSON(http.StatusOK, user)
}
```

### Define a Repository

```go
// model.go — define the interface extending the generic base
type UserRepository interface {
    database.Repository[User]           // Create, FindByID, FindAll, Update, Delete
    FindByEmail(ctx context.Context, email string) (*User, error)
}

// repository.go — implement it against SQLite (or any other DB)
type sqliteRepo struct{ db database.DB }

func (r *sqliteRepo) FindByEmail(ctx context.Context, email string) (*User, error) {
    row := r.db.QueryRow(ctx,
        `SELECT id, name, email FROM users WHERE email = ?`, email)
    // …
}
```

### Issue and validate JWT tokens

```go
jwtMgr := auth.New(os.Getenv("JWT_SECRET"))

// Generate
token, err := jwtMgr.Generate(userID, 24*time.Hour, map[string]any{
    "email": user.Email,
})

// Validate (done automatically by auth.Middleware)
claims, err := jwtMgr.Validate(tokenString)
```

### Upload files

```go
store, _ := storage.New(&storage.Config{
    UploadDir:        "./uploads",
    MaxFileSize:      5 << 20, // 5 MB
    AllowedMIMETypes: []string{"image/jpeg", "image/png"},
})

func uploadHandler(ctx *core.Context) error {
    file, err := store.Upload(ctx.Request, "avatar")
    if err != nil {
        return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
    }
    return ctx.JSON(http.StatusOK, file)
}
```

### Add Swagger docs

```go
builder := swagger.New(swagger.Config{
    Title:     "My API",
    Version:   "1.0.0",
    ServerURL: "http://localhost:8080",
})
handler := builder.Handler(app.Routes())
app.Handle("/swagger.json", handler)
app.Handle("/swagger", handler)
```

---

## 🗃️ Database Adapters

The `database.DB` interface makes it trivial to swap databases:

```go
// SQLite (included, pure Go, no CGO)
db, err := sqlite.New("file:app.db?cache=shared&_fk=true")

// In-memory SQLite (great for tests)
db, err := sqlite.New(":memory:")

// PostgreSQL (future adapter — implement database.DB)
// db, err := postgres.New(os.Getenv("DATABASE_URL"))
```

---

## 🔐 Environment Variables

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | HTTP server port |
| `JWT_SECRET` | `dev-secret-…` | **Change in production!** HMAC signing key |
| `DATABASE_DSN` | `file:app.db?…` | SQLite DSN (or future adapter URL) |
| `DEBUG` | `false` | Enable verbose logging |

---

## 🛣️ Roadmap

- [ ] PostgreSQL adapter (`pkg/database/postgres`)
- [ ] Rate limiting middleware
- [ ] Request validation helpers
- [ ] WebSocket support
- [ ] `gopher-path add <domain>` CLI command for adding new domains
- [ ] Hot reload for development

---

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feat/my-feature`)
3. Commit your changes (`git commit -m 'feat: add awesome feature'`)
4. Push the branch and open a Pull Request

---

## 📄 License

MIT © gopher-path contributors