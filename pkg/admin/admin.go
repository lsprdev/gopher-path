// Package admin embeds and serves the gopher-path admin panel.
// The UI is a single-page HTML dashboard that displays all registered routes,
// their HTTP methods, tags, and auth requirements.
package admin

import (
	"embed"
	"html/template"
	"net/http"
	"strings"

	"github.com/lsprdev/gopher-path/pkg/core"
)

//go:embed ui/index.html ui/assets/style.css ui/assets/app.js
var uiFiles embed.FS

// Config holds admin panel options.
type Config struct {
	// Title is displayed in the admin UI header (default: "My App").
	Title string
}

// Admin serves the embedded admin panel.
type Admin struct {
	cfg  Config
	tmpl *template.Template
}

// New creates an Admin instance. Returns an error if the embedded template
// cannot be parsed.
func New(cfg Config) (*Admin, error) {
	if cfg.Title == "" {
		cfg.Title = "My App"
	}
	funcMap := template.FuncMap{
		"lower": strings.ToLower,
		"len":   func(v []core.RouteInfo) int { return len(v) },
	}
	tmpl, err := template.New("index.html").Funcs(funcMap).ParseFS(uiFiles, "ui/index.html")
	if err != nil {
		return nil, err
	}
	return &Admin{cfg: cfg, tmpl: tmpl}, nil
}

// Handler returns an http.Handler that serves:
//   - GET /admin/          → HTML dashboard
//   - GET /admin/assets/*  → static CSS/JS files
func (a *Admin) Handler(routes []core.RouteInfo) http.Handler {
	mux := http.NewServeMux()

	// Serve static assets embedded in the binary.
	mux.Handle("/admin/assets/", http.FileServer(http.FS(uiFiles)))

	// Serve the main dashboard.
	mux.HandleFunc("/admin/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		data := struct {
			Title  string
			Routes []core.RouteInfo
		}{
			Title:  a.cfg.Title,
			Routes: routes,
		}
		if err := a.tmpl.Execute(w, data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	return mux
}
