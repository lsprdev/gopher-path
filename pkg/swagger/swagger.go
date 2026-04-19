// Package swagger generates an OpenAPI 3.0 specification from the routes
// registered in a gopher-path application and serves it as JSON.
package swagger

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/lsprdev/gopher-path/pkg/core"
)

// ---- OpenAPI 3.0 data structures ----

// Spec is the root OpenAPI 3.0 document.
type Spec struct {
	OpenAPI    string              `json:"openapi"`
	Info       Info                `json:"info"`
	Servers    []Server            `json:"servers,omitempty"`
	Paths      map[string]PathItem `json:"paths"`
	Components Components          `json:"components,omitempty"`
}

// Info holds API metadata.
type Info struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Version     string `json:"version"`
}

// Server holds a server URL entry.
type Server struct {
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
}

// PathItem groups all operations for a single path.
type PathItem struct {
	Get    *Operation `json:"get,omitempty"`
	Post   *Operation `json:"post,omitempty"`
	Put    *Operation `json:"put,omitempty"`
	Delete *Operation `json:"delete,omitempty"`
	Patch  *Operation `json:"patch,omitempty"`
}

// Operation describes a single API operation.
type Operation struct {
	Summary     string                `json:"summary,omitempty"`
	Description string                `json:"description,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	Parameters  []Parameter           `json:"parameters,omitempty"`
	Security    []SecurityRequirement `json:"security,omitempty"`
	Responses   map[string]Response   `json:"responses"`
}

// Parameter describes a path, query, or header parameter.
type Parameter struct {
	Name     string `json:"name"`
	In       string `json:"in"`
	Required bool   `json:"required"`
	Schema   Schema `json:"schema"`
}

// Schema is a minimal JSON Schema subset.
type Schema struct {
	Type string `json:"type"`
}

// Response is a simplified response definition.
type Response struct {
	Description string `json:"description"`
}

// Components holds reusable schema/security scheme definitions.
type Components struct {
	SecuritySchemes map[string]SecurityScheme `json:"securitySchemes,omitempty"`
}

// SecurityScheme defines an auth mechanism.
type SecurityScheme struct {
	Type         string `json:"type"`
	Scheme       string `json:"scheme,omitempty"`
	BearerFormat string `json:"bearerFormat,omitempty"`
}

// SecurityRequirement maps security scheme names to required scopes.
type SecurityRequirement map[string][]string

// ---- Builder ----

// Config holds configuration for the Swagger builder.
type Config struct {
	Title       string
	Description string
	Version     string
	// ServerURL is added to the servers list (e.g. "http://localhost:8080").
	ServerURL string
}

// Builder generates an OpenAPI Spec from gopher-path route metadata.
type Builder struct {
	cfg Config
}

// New returns a new Builder with the given configuration.
func New(cfg Config) *Builder {
	return &Builder{cfg: cfg}
}

// Build generates the full OpenAPI Spec from the supplied route slice.
func (b *Builder) Build(routes []core.RouteInfo) *Spec {
	spec := &Spec{
		OpenAPI: "3.0.3",
		Info: Info{
			Title:       b.cfg.Title,
			Description: b.cfg.Description,
			Version:     b.cfg.Version,
		},
		Paths: make(map[string]PathItem),
		Components: Components{
			SecuritySchemes: map[string]SecurityScheme{
				"bearerAuth": {
					Type:         "http",
					Scheme:       "bearer",
					BearerFormat: "JWT",
				},
			},
		},
	}

	if b.cfg.ServerURL != "" {
		spec.Servers = []Server{{URL: b.cfg.ServerURL, Description: "API server"}}
	}

	for _, route := range routes {
		oaPath := goPatternToOA(route.Pattern)
		item := spec.Paths[oaPath]

		op := &Operation{
			Summary:     route.Summary,
			Description: route.Description,
			Tags:        route.Tags,
			Parameters:  pathParams(route.Pattern),
			Responses: map[string]Response{
				"200": {Description: "Successful response"},
				"400": {Description: "Bad request"},
				"500": {Description: "Internal server error"},
			},
		}

		if route.Protected {
			op.Security = []SecurityRequirement{{"bearerAuth": {}}}
			op.Responses["401"] = Response{Description: "Unauthorized"}
		}

		switch strings.ToUpper(route.Method) {
		case http.MethodGet:
			item.Get = op
		case http.MethodPost:
			item.Post = op
		case http.MethodPut:
			item.Put = op
		case http.MethodDelete:
			item.Delete = op
		case http.MethodPatch:
			item.Patch = op
		}
		spec.Paths[oaPath] = item
	}

	return spec
}

// Handler returns an http.Handler that serves the Swagger JSON spec.
// Registers at /swagger.json and a Swagger UI redirect at /swagger.
//
// Example:
//
//	app.Handle("/swagger", swaggerBuilder.Handler(app.Routes()))
//	app.Handle("/swagger.json", swaggerBuilder.Handler(app.Routes()))
func (b *Builder) Handler(routes []core.RouteInfo) http.Handler {
	spec := b.Build(routes)
	data, _ := json.MarshalIndent(spec, "", "  ")

	mux := http.NewServeMux()
	mux.HandleFunc("/swagger.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("/swagger", func(w http.ResponseWriter, r *http.Request) {
		// Redirect to the public Swagger UI hosted on swagger.io pointing to our JSON.
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		specURL := scheme + "://" + r.Host + "/swagger.json"
		http.Redirect(w, r,
			"https://petstore.swagger.io/?url="+specURL,
			http.StatusTemporaryRedirect)
	})
	return mux
}

// ---- helpers ----

// goPatternToOA converts a Go 1.22 ServeMux pattern to an OpenAPI path.
// Go uses {param} and {param...} syntax; OpenAPI uses {param}.
func goPatternToOA(pattern string) string {
	// Remove trailing {$} exact-match marker.
	pattern = strings.TrimSuffix(pattern, "{$}")
	// Replace wildcard {name...} with {name}.
	for strings.Contains(pattern, "...}") {
		i := strings.LastIndex(pattern, "{")
		j := strings.Index(pattern[i:], "}")
		if j == -1 {
			break
		}
		segment := pattern[i : i+j+1]
		clean := "{" + strings.TrimSuffix(segment[1:len(segment)-1], "...") + "}"
		pattern = pattern[:i] + clean + pattern[i+j+1:]
	}
	return pattern
}

// pathParams extracts OpenAPI Parameter descriptors from a Go route pattern.
func pathParams(pattern string) []Parameter {
	var params []Parameter
	for _, seg := range strings.Split(pattern, "/") {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			name := strings.TrimSuffix(seg[1:len(seg)-1], "...")
			params = append(params, Parameter{
				Name:     name,
				In:       "path",
				Required: true,
				Schema:   Schema{Type: "string"},
			})
		}
	}
	return params
}
