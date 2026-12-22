package api

import (
	"log"
	"net/http"
)

type Middleware func(http.Handler) http.Handler

type Router struct {
	mux         *http.ServeMux
	middlewares []Middleware
}

func NewRouter() *Router {
	return &Router{
		mux:         http.NewServeMux(),
		middlewares: []Middleware{},
	}
}

func (r *Router) Use(mw ...Middleware) {
	r.middlewares = append(r.middlewares, mw...)
}

func (r *Router) Get(path string, handler http.HandlerFunc, middlewares ...Middleware) {
	r.handle("GET", path, handler, middlewares...)
}

func (r *Router) Post(path string, handler http.HandlerFunc, middlewares ...Middleware) {
	r.handle("POST", path, handler, middlewares...)
}

func (r *Router) Query(path string, handler http.HandlerFunc, middlewares ...Middleware) {
	r.handle("QUERY", path, handler, middlewares...)
}

func (r *Router) Patch(path string, handler http.HandlerFunc, middlewares ...Middleware) {
	r.handle("PATCH", path, handler, middlewares...)
}

func (r *Router) Delete(path string, handler http.HandlerFunc, middlewares ...Middleware) {
	r.handle("DELETE", path, handler, middlewares...)
}

func (r *Router) Static(dir string) {
	r.mux.Handle("GET /", http.FileServer(http.Dir(dir)))
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mux.ServeHTTP(w, req)
}

func (r *Router) handle(method, path string, handler http.Handler, localMiddlewares ...Middleware) {
	finalHandler := chain(handler, localMiddlewares...)

	finalHandler = chain(finalHandler, r.middlewares...)

	pattern := method + " " + path
	log.Printf("REGISTER ROUTE: %s", pattern)
	r.mux.Handle(pattern, finalHandler)
}

func chain(h http.Handler, middlewares ...Middleware) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		h = middlewares[i](h)
	}
	return h
}
