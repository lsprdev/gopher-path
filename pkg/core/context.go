package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// contextKey is an unexported type for context keys in this package.
type contextKey string

const (
	// UserIDContextKey is the context key used by the auth middleware
	// to store the authenticated user's subject/ID.
	UserIDContextKey contextKey = "gopher_user_id"
	// ClaimsContextKey is the context key used to store full JWT claims.
	ClaimsContextKey contextKey = "gopher_claims"
)

// Context wraps http.ResponseWriter and *http.Request with convenience helpers.
type Context struct {
	Writer  http.ResponseWriter
	Request *http.Request

	mu    sync.RWMutex
	store map[string]any
}

func newContext(w http.ResponseWriter, r *http.Request) *Context {
	return &Context{
		Writer:  w,
		Request: r,
		store:   make(map[string]any),
	}
}

// Set stores an arbitrary value in the per-request store.
func (c *Context) Set(key string, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store[key] = value
}

// Get retrieves a value from the per-request store.
func (c *Context) Get(key string) (any, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.store[key]
	return v, ok
}

// Param returns a URL path parameter extracted by the Go 1.22 ServeMux.
// Example: for pattern "/users/{id}", Param("id") returns the actual value.
func (c *Context) Param(key string) string {
	return c.Request.PathValue(key)
}

// Query returns the first value for the named query parameter.
func (c *Context) Query(key string) string {
	return c.Request.URL.Query().Get(key)
}

// QueryDefault returns the query parameter or a fallback default.
func (c *Context) QueryDefault(key, def string) string {
	if v := c.Query(key); v != "" {
		return v
	}
	return def
}

// Bind decodes the JSON request body into v.
func (c *Context) Bind(v any) error {
	if c.Request.Body == nil {
		return fmt.Errorf("request body is empty")
	}
	defer c.Request.Body.Close()
	if err := json.NewDecoder(c.Request.Body).Decode(v); err != nil {
		return fmt.Errorf("failed to decode JSON body: %w", err)
	}
	return nil
}

// JSON writes a JSON-encoded response with the given HTTP status code.
func (c *Context) JSON(status int, data any) error {
	c.Writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.Writer.WriteHeader(status)
	return json.NewEncoder(c.Writer).Encode(data)
}

// NoContent writes a response with no body.
func (c *Context) NoContent(status int) {
	c.Writer.WriteHeader(status)
}

// Error writes a JSON error response with status 500.
func (c *Context) Error(err error) {
	_ = c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

// ErrorStatus writes a JSON error response with a specific status code.
func (c *Context) ErrorStatus(status int, message string) error {
	return c.JSON(status, map[string]string{"error": message})
}

// GetUserID returns the authenticated user's ID from the request context.
// This is populated by the auth.Middleware after JWT validation.
func (c *Context) GetUserID() (string, bool) {
	id, ok := c.Request.Context().Value(UserIDContextKey).(string)
	return id, ok
}

// StdContext returns the standard library context from the request.
func (c *Context) StdContext() context.Context {
	return c.Request.Context()
}
