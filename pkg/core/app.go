package core

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Config holds all server and application configuration.
type Config struct {
	// Port to listen on (default: "8080").
	Port string
	// JWTSecret used for signing/verifying JWT tokens.
	JWTSecret string
	// Debug enables verbose logging when true.
	Debug bool
	// ReadTimeout for incoming requests (default: 15s).
	ReadTimeout time.Duration
	// WriteTimeout for outgoing responses (default: 15s).
	WriteTimeout time.Duration
	// IdleTimeout for keep-alive connections (default: 60s).
	IdleTimeout time.Duration
}

// DefaultConfig returns a Config populated with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		Port:         "8080",
		JWTSecret:    "changeme-use-env-variable",
		Debug:        false,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

// RouteInfo stores metadata for a single registered route.
// It is used by the Swagger builder and Admin panel.
type RouteInfo struct {
	Method      string
	Pattern     string
	Summary     string
	Description string
	Tags        []string
	Protected   bool
}

// RouteOption is a functional option for configuring RouteInfo.
type RouteOption func(*RouteInfo)

// WithSummary sets the Swagger summary for the route.
func WithSummary(s string) RouteOption { return func(r *RouteInfo) { r.Summary = s } }

// WithDescription sets the Swagger description for the route.
func WithDescription(s string) RouteOption { return func(r *RouteInfo) { r.Description = s } }

// WithTags sets the Swagger tags for the route.
func WithTags(tags ...string) RouteOption { return func(r *RouteInfo) { r.Tags = tags } }

// WithProtected marks the route as JWT-protected in Swagger docs.
func WithProtected() RouteOption { return func(r *RouteInfo) { r.Protected = true } }

// App is the central framework struct. Create one with New().
type App struct {
	mux         *http.ServeMux
	middlewares []MiddlewareFunc
	routes      []RouteInfo
	config      *Config
	logger      *log.Logger
}

// New creates and returns a new App. Pass nil to use DefaultConfig.
func New(cfg *Config) *App {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	return &App{
		mux:    http.NewServeMux(),
		config: cfg,
		logger: log.New(os.Stdout, "[gopher-path] ", log.LstdFlags),
	}
}

// Use registers a global middleware applied to every request.
func (a *App) Use(m MiddlewareFunc) { a.middlewares = append(a.middlewares, m) }

// Routes returns metadata for all registered routes (used by Swagger/Admin).
func (a *App) Routes() []RouteInfo { return a.routes }

// Config returns the application configuration.
func (a *App) Config() *Config { return a.config }

// ServeHTTP implements http.Handler so *App can be passed to http.Server.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	Chain(a.mux, a.middlewares...).ServeHTTP(w, r)
}

// Start begins serving HTTP and blocks until SIGINT/SIGTERM is received,
// at which point it performs a graceful shutdown.
func (a *App) Start() error {
	srv := &http.Server{
		Addr:         ":" + a.config.Port,
		Handler:      a,
		ReadTimeout:  a.config.ReadTimeout,
		WriteTimeout: a.config.WriteTimeout,
		IdleTimeout:  a.config.IdleTimeout,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	go func() {
		a.logger.Printf("listening on :%s", a.config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			a.logger.Fatalf("server error: %v", err)
		}
	}()

	<-quit
	a.logger.Println("shutting down gracefully…")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// Handle registers a raw http.Handler at the given pattern (no metadata).
func (a *App) Handle(pattern string, h http.Handler) {
	a.mux.Handle(pattern, h)
}

// Group returns a Router that prefixes all routes with prefix.
func (a *App) Group(prefix string) *Router {
	return &Router{app: a, prefix: prefix}
}

// ---- HTTP verb helpers ----

func (a *App) Get(pattern string, h HandlerFunc, opts ...RouteOption) {
	a.register(http.MethodGet, pattern, h, opts...)
}
func (a *App) Post(pattern string, h HandlerFunc, opts ...RouteOption) {
	a.register(http.MethodPost, pattern, h, opts...)
}
func (a *App) Put(pattern string, h HandlerFunc, opts ...RouteOption) {
	a.register(http.MethodPut, pattern, h, opts...)
}
func (a *App) Delete(pattern string, h HandlerFunc, opts ...RouteOption) {
	a.register(http.MethodDelete, pattern, h, opts...)
}
func (a *App) Patch(pattern string, h HandlerFunc, opts ...RouteOption) {
	a.register(http.MethodPatch, pattern, h, opts...)
}

// register is the internal route wiring method.
func (a *App) register(method, pattern string, h HandlerFunc, opts ...RouteOption) {
	info := RouteInfo{Method: method, Pattern: pattern}
	for _, o := range opts {
		o(&info)
	}
	a.routes = append(a.routes, info)

	a.mux.HandleFunc(fmt.Sprintf("%s %s", method, pattern), func(w http.ResponseWriter, r *http.Request) {
		ctx := newContext(w, r)
		if err := h(ctx); err != nil {
			ctx.Error(err)
		}
	})
}
