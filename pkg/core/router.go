package core

import "net/http"

// Router is a sub-router that prefixes all registered routes with a common path segment.
// Create one via app.Group("/api/v1").
type Router struct {
	app         *App
	prefix      string
	middlewares []MiddlewareFunc
}

// Use adds middleware scoped to this Router group only.
func (r *Router) Use(m MiddlewareFunc) {
	r.middlewares = append(r.middlewares, m)
}

func (r *Router) Get(pattern string, h HandlerFunc, opts ...RouteOption) {
	r.register(http.MethodGet, pattern, h, opts...)
}
func (r *Router) Post(pattern string, h HandlerFunc, opts ...RouteOption) {
	r.register(http.MethodPost, pattern, h, opts...)
}
func (r *Router) Put(pattern string, h HandlerFunc, opts ...RouteOption) {
	r.register(http.MethodPut, pattern, h, opts...)
}
func (r *Router) Delete(pattern string, h HandlerFunc, opts ...RouteOption) {
	r.register(http.MethodDelete, pattern, h, opts...)
}
func (r *Router) Patch(pattern string, h HandlerFunc, opts ...RouteOption) {
	r.register(http.MethodPatch, pattern, h, opts...)
}

func (r *Router) register(method, pattern string, h HandlerFunc, opts ...RouteOption) {
	if len(r.middlewares) > 0 {
		h = r.wrapWithMiddlewares(h)
	}
	r.app.register(method, r.prefix+pattern, h, opts...)
}

// wrapWithMiddlewares wraps a HandlerFunc so that group-level middlewares are
// applied before the handler runs. Because middlewares expect http.Handler,
// we convert back and forth.
func (r *Router) wrapWithMiddlewares(h HandlerFunc) HandlerFunc {
	return func(c *Context) error {
		var handlerErr error
		inner := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			nc := newContext(w, req)
			nc.store = c.store
			handlerErr = h(nc)
		})
		Chain(inner, r.middlewares...).ServeHTTP(c.Writer, c.Request)
		return handlerErr
	}
}
