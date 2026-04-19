package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/lsprdev/gopher-path/pkg/core"
)

// Middleware returns a core.MiddlewareFunc that validates Bearer JWT tokens.
// On success it stores the user ID and full claims in the request context
// using the keys defined in the core package (core.UserIDContextKey and
// core.ClaimsContextKey).
//
// Usage:
//
//	jwtMgr := auth.New(cfg.JWTSecret)
//	protected := app.Group("/api")
//	protected.Use(auth.Middleware(jwtMgr))
func Middleware(j *JWT) core.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := r.Header.Get("Authorization")
			if raw == "" {
				writeAuthError(w, http.StatusUnauthorized, "missing authorization header")
				return
			}

			parts := strings.SplitN(raw, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
				writeAuthError(w, http.StatusUnauthorized, "authorization header must be 'Bearer <token>'")
				return
			}

			claims, err := j.Validate(parts[1])
			if err != nil {
				status := http.StatusUnauthorized
				writeAuthError(w, status, err.Error())
				return
			}

			// Inject user identity into the standard request context.
			ctx := context.WithValue(r.Context(), core.UserIDContextKey, claims.Subject)
			ctx = context.WithValue(ctx, core.ClaimsContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ClaimsFromContext extracts the JWT Claims from a standard context.Context.
// The claims are placed there by Middleware after successful validation.
func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(core.ClaimsContextKey).(*Claims)
	return c, ok
}

func writeAuthError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// Inline JSON to avoid importing encoding/json just for this.
	_, _ = w.Write([]byte(`{"error":"` + msg + `"}`))
}
