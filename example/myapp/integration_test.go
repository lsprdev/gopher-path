// Integration tests for the example myapp.
// These tests spin up a real HTTP server against an in-memory SQLite database,
// so they exercise the full stack: routing → middleware → controller → service → repository.
//
// Run from the repo root:
//
//	go test ./example/myapp/... -v
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lsprdev/gopher-path/example/myapp/domains/users"
	"github.com/lsprdev/gopher-path/pkg/admin"
	"github.com/lsprdev/gopher-path/pkg/auth"
	"github.com/lsprdev/gopher-path/pkg/core"
	"github.com/lsprdev/gopher-path/pkg/database/sqlite"
	"github.com/lsprdev/gopher-path/pkg/swagger"
)

// ---- helpers ----------------------------------------------------------------

// buildApp wires up the full application against an in-memory SQLite DB
// and returns the *core.App (which implements http.Handler).
func buildApp(t *testing.T) *core.App {
	t.Helper()

	db, err := sqlite.New(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := db.Migrate(context.Background(), users.Migrations); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	const secret = "test-secret-key"
	jwtMgr := auth.New(secret)

	userRepo := users.NewRepository(db)
	userSvc := users.NewService(userRepo, jwtMgr)
	userCtrl := users.NewController(userSvc)

	app := core.New(&core.Config{
		Port:      "0", // unused — we use httptest.Server
		JWTSecret: secret,
	})

	app.Use(core.Recover())
	app.Use(core.Logger())

	// Public routes
	app.Post("/auth/register", userCtrl.Register,
		core.WithSummary("Register"), core.WithTags("auth"))
	app.Post("/auth/login", userCtrl.Login,
		core.WithSummary("Login"), core.WithTags("auth"))

	// Protected routes
	api := app.Group("/api/v1")
	api.Use(auth.Middleware(jwtMgr))

	api.Get("/users", userCtrl.List,
		core.WithSummary("List users"), core.WithTags("users"), core.WithProtected())
	api.Get("/users/{id}", userCtrl.GetByID,
		core.WithSummary("Get user"), core.WithTags("users"), core.WithProtected())
	api.Put("/users/{id}", userCtrl.Update,
		core.WithSummary("Update user"), core.WithTags("users"), core.WithProtected())
	api.Delete("/users/{id}", userCtrl.Delete,
		core.WithSummary("Delete user"), core.WithTags("users"), core.WithProtected())

	// Swagger
	swaggerBuilder := swagger.New(swagger.Config{
		Title:   "Test API",
		Version: "1.0.0",
	})
	swaggerHandler := swaggerBuilder.Handler(app.Routes())
	app.Handle("/swagger.json", swaggerHandler)
	app.Handle("/swagger", swaggerHandler)

	// Admin
	adminPanel, err := admin.New(admin.Config{Title: "Test App"})
	if err != nil {
		t.Fatalf("admin: %v", err)
	}
	app.Handle("/admin/", adminPanel.Handler(app.Routes()))

	return app
}

// newServer creates a real TCP listener and returns its URL + a cleanup func.
func newServer(t *testing.T, handler http.Handler) string {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv.URL
}

// jsonBody encodes v into a *bytes.Buffer for use as an HTTP request body.
func jsonBody(t *testing.T, v any) *bytes.Buffer {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return bytes.NewBuffer(b)
}

// decode reads an HTTP response body into v.
func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

// mustStatus fails the test if the response status code differs from want.
func mustStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Errorf("status = %d, want %d", resp.StatusCode, want)
	}
}

// ---- test fixtures ----------------------------------------------------------

type registerReq struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResp struct {
	Token string          `json:"token"`
	User  json.RawMessage `json:"user"`
}

type userResp struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type errResp struct {
	Error string `json:"error"`
}

// ---- tests ------------------------------------------------------------------

func TestRegister(t *testing.T) {
	base := newServer(t, buildApp(t))
	client := &http.Client{Timeout: 5 * time.Second}

	t.Run("success", func(t *testing.T) {
		resp, err := client.Post(base+"/auth/register", "application/json",
			jsonBody(t, registerReq{"Alice", "alice@test.com", "secret123"}))
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusCreated)

		var u userResp
		decode(t, resp, &u)
		if u.Name != "Alice" {
			t.Errorf("name = %q, want %q", u.Name, "Alice")
		}
		if u.Email != "alice@test.com" {
			t.Errorf("email = %q, want %q", u.Email, "alice@test.com")
		}
		if u.ID == 0 {
			t.Error("expected non-zero ID")
		}
	})

	t.Run("missing name", func(t *testing.T) {
		resp, err := client.Post(base+"/auth/register", "application/json",
			jsonBody(t, registerReq{"", "x@test.com", "secret123"}))
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusBadRequest)
	})

	t.Run("password too short", func(t *testing.T) {
		resp, err := client.Post(base+"/auth/register", "application/json",
			jsonBody(t, registerReq{"Bob", "bob@test.com", "123"}))
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusBadRequest)
	})
}

func TestLogin(t *testing.T) {
	base := newServer(t, buildApp(t))
	client := &http.Client{Timeout: 5 * time.Second}

	// Register first
	_, err := client.Post(base+"/auth/register", "application/json",
		jsonBody(t, registerReq{"Alice", "alice@test.com", "secret123"}))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("success", func(t *testing.T) {
		resp, err := client.Post(base+"/auth/login", "application/json",
			jsonBody(t, loginReq{"alice@test.com", "secret123"}))
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusOK)

		var lr loginResp
		decode(t, resp, &lr)
		if lr.Token == "" {
			t.Error("expected non-empty JWT token")
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		resp, err := client.Post(base+"/auth/login", "application/json",
			jsonBody(t, loginReq{"alice@test.com", "wrongpassword"}))
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusUnauthorized)
	})

	t.Run("unknown email", func(t *testing.T) {
		resp, err := client.Post(base+"/auth/login", "application/json",
			jsonBody(t, loginReq{"ghost@test.com", "secret123"}))
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusUnauthorized)
	})
}

// loginAndGetToken is a test helper that registers + logs in and returns a JWT.
func loginAndGetToken(t *testing.T, base string, client *http.Client) string {
	t.Helper()

	_, err := client.Post(base+"/auth/register", "application/json",
		jsonBody(t, registerReq{"Alice", "alice@test.com", "secret123"}))
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	resp, err := client.Post(base+"/auth/login", "application/json",
		jsonBody(t, loginReq{"alice@test.com", "secret123"}))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	mustStatus(t, resp, http.StatusOK)

	var lr loginResp
	decode(t, resp, &lr)
	if lr.Token == "" {
		t.Fatal("empty token")
	}
	return lr.Token
}

func bearerReq(t *testing.T, method, url, token string, body *bytes.Buffer) *http.Request {
	t.Helper()
	var req *http.Request
	var err error
	if body != nil {
		req, err = http.NewRequest(method, url, body)
	} else {
		req, err = http.NewRequest(method, url, nil)
	}
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

func TestProtectedRoutes(t *testing.T) {
	base := newServer(t, buildApp(t))
	client := &http.Client{Timeout: 5 * time.Second}
	token := loginAndGetToken(t, base, client)

	t.Run("list users without token returns 401", func(t *testing.T) {
		req := bearerReq(t, http.MethodGet, base+"/api/v1/users", "", nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusUnauthorized)

		var er errResp
		decode(t, resp, &er)
		if er.Error == "" {
			t.Error("expected error message in body")
		}
	})

	t.Run("list users with valid token returns 200", func(t *testing.T) {
		req := bearerReq(t, http.MethodGet, base+"/api/v1/users", token, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusOK)

		var list []userResp
		decode(t, resp, &list)
		if len(list) != 1 {
			t.Errorf("got %d users, want 1", len(list))
		}
	})

	t.Run("get user by ID", func(t *testing.T) {
		req := bearerReq(t, http.MethodGet, base+"/api/v1/users/1", token, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusOK)

		var u userResp
		decode(t, resp, &u)
		if u.ID != 1 {
			t.Errorf("id = %d, want 1", u.ID)
		}
	})

	t.Run("get non-existent user returns 404", func(t *testing.T) {
		req := bearerReq(t, http.MethodGet, base+"/api/v1/users/9999", token, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusNotFound)
	})

	t.Run("invalid user ID returns 400", func(t *testing.T) {
		req := bearerReq(t, http.MethodGet, base+"/api/v1/users/abc", token, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusBadRequest)
	})

	t.Run("malformed bearer token returns 401", func(t *testing.T) {
		req := bearerReq(t, http.MethodGet, base+"/api/v1/users", "not.a.valid.token", nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusUnauthorized)
	})

	t.Run("wrong auth scheme returns 401", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, base+"/api/v1/users", nil)
		req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusUnauthorized)
	})
}

func TestUpdateUser(t *testing.T) {
	base := newServer(t, buildApp(t))
	client := &http.Client{Timeout: 5 * time.Second}
	token := loginAndGetToken(t, base, client)

	t.Run("update name", func(t *testing.T) {
		body := jsonBody(t, map[string]string{"name": "Alice Updated"})
		req := bearerReq(t, http.MethodPut, base+"/api/v1/users/1", token, body)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusOK)

		var u userResp
		decode(t, resp, &u)
		if u.Name != "Alice Updated" {
			t.Errorf("name = %q, want %q", u.Name, "Alice Updated")
		}
	})

	t.Run("update non-existent user returns 404", func(t *testing.T) {
		body := jsonBody(t, map[string]string{"name": "Ghost"})
		req := bearerReq(t, http.MethodPut, base+"/api/v1/users/9999", token, body)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusNotFound)
	})
}

func TestDeleteUser(t *testing.T) {
	base := newServer(t, buildApp(t))
	client := &http.Client{Timeout: 5 * time.Second}
	token := loginAndGetToken(t, base, client)

	t.Run("delete existing user", func(t *testing.T) {
		req := bearerReq(t, http.MethodDelete, base+"/api/v1/users/1", token, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusNoContent)
	})

	t.Run("list after delete returns empty", func(t *testing.T) {
		req := bearerReq(t, http.MethodGet, base+"/api/v1/users", token, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusOK)

		var list []userResp
		decode(t, resp, &list)
		if len(list) != 0 {
			t.Errorf("expected 0 users after delete, got %d", len(list))
		}
	})

	t.Run("delete non-existent user returns 404", func(t *testing.T) {
		req := bearerReq(t, http.MethodDelete, base+"/api/v1/users/9999", token, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		mustStatus(t, resp, http.StatusNotFound)
	})
}

func TestSwaggerEndpoint(t *testing.T) {
	base := newServer(t, buildApp(t))
	client := &http.Client{Timeout: 5 * time.Second}

	resp, err := client.Get(base + "/swagger.json")
	if err != nil {
		t.Fatal(err)
	}
	mustStatus(t, resp, http.StatusOK)
	if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("content-type = %q, want application/json; charset=utf-8", ct)
	}

	var spec map[string]any
	decode(t, resp, &spec)

	if spec["openapi"] != "3.0.3" {
		t.Errorf("openapi version = %v, want 3.0.3", spec["openapi"])
	}
	if _, ok := spec["paths"]; !ok {
		t.Error("swagger spec missing 'paths'")
	}
}

func TestAdminPanel(t *testing.T) {
	base := newServer(t, buildApp(t))
	client := &http.Client{Timeout: 5 * time.Second}

	resp, err := client.Get(base + "/admin/")
	if err != nil {
		t.Fatal(err)
	}
	mustStatus(t, resp, http.StatusOK)
	if ct := resp.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("content-type = %q, want text/html; charset=utf-8", ct)
	}
}

func TestJWT(t *testing.T) {
	const secret = "my-test-secret"
	jwtMgr := auth.New(secret)

	t.Run("generate and validate", func(t *testing.T) {
		token, err := jwtMgr.Generate("user-42", time.Hour, nil)
		if err != nil {
			t.Fatal(err)
		}
		claims, err := jwtMgr.Validate(token)
		if err != nil {
			t.Fatal(err)
		}
		if claims.Subject != "user-42" {
			t.Errorf("subject = %q, want %q", claims.Subject, "user-42")
		}
	})

	t.Run("expired token", func(t *testing.T) {
		token, err := jwtMgr.Generate("user-42", -time.Second, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = jwtMgr.Validate(token)
		if err != auth.ErrTokenExpired {
			t.Errorf("err = %v, want ErrTokenExpired", err)
		}
	})

	t.Run("invalid signature", func(t *testing.T) {
		token, err := jwtMgr.Generate("user-42", time.Hour, nil)
		if err != nil {
			t.Fatal(err)
		}
		// Tamper with the last character of the signature
		tampered := token[:len(token)-1] + "X"
		_, err = jwtMgr.Validate(tampered)
		if err != auth.ErrTokenInvalid {
			t.Errorf("err = %v, want ErrTokenInvalid", err)
		}
	})

	t.Run("malformed token", func(t *testing.T) {
		_, err := jwtMgr.Validate("notavalidtoken")
		if err != auth.ErrTokenMalformed {
			t.Errorf("err = %v, want ErrTokenMalformed", err)
		}
	})

	t.Run("extra claims are preserved", func(t *testing.T) {
		extra := map[string]any{"role": "admin", "plan": "pro"}
		token, err := jwtMgr.Generate("user-1", time.Hour, extra)
		if err != nil {
			t.Fatal(err)
		}
		claims, err := jwtMgr.Validate(token)
		if err != nil {
			t.Fatal(err)
		}
		if claims.Extra["role"] != "admin" {
			t.Errorf("role = %v, want admin", claims.Extra["role"])
		}
	})
}

// TestPortZero verifies that core.App can listen on a random OS-assigned port.
func TestPortZero(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()

	app := core.New(&core.Config{
		Port:      fmt.Sprintf("%d", port),
		JWTSecret: "test",
	})
	app.Get("/ping", func(ctx *core.Context) error {
		return ctx.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	srv := httptest.NewServer(app)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/ping")
	if err != nil {
		t.Fatal(err)
	}
	mustStatus(t, resp, http.StatusOK)

	var body map[string]string
	decode(t, resp, &body)
	if body["status"] != "ok" {
		t.Errorf("status = %q, want ok", body["status"])
	}
}
