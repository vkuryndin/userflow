package handlers

import (
	"net/http"
	"sync"

	"github.com/gorilla/mux"
)

// staticDispatcher uses Gorilla Mux's registered route matching, but avoids
// creating request contexts for literal routes that do not read mux.Vars or
// mux.CurrentRoute. Everything else uses the original ServeHTTP path.
// The router is immutable after construction.
type staticDispatcher struct {
	router  *mux.Router
	matches sync.Pool
}

func newStaticDispatcher(router *mux.Router) http.Handler {
	d := &staticDispatcher{router: router}
	d.matches.New = func() any { return &mux.RouteMatch{Vars: make(map[string]string)} }
	return d
}

func (d *staticDispatcher) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// These exact paths are already canonical. Noncanonical paths, other
	// methods, dynamic routes and errors retain Gorilla's normal behavior.
	switch r.URL.Path {
	case "/api/users":
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			d.router.ServeHTTP(w, r)
			return
		}
	case "/healthz", "/metrics":
		if r.Method != http.MethodGet {
			d.router.ServeHTTP(w, r)
			return
		}
	default:
		d.router.ServeHTTP(w, r)
		return
	}
	match := d.matches.Get().(*mux.RouteMatch)
	ok := d.router.Match(r, match) && match.MatchErr == nil && len(match.Vars) == 0
	handler := match.Handler
	vars := match.Vars
	clear(vars)
	*match = mux.RouteMatch{Vars: vars}
	d.matches.Put(match)
	if !ok || handler == nil {
		d.router.ServeHTTP(w, r)
		return
	}
	handler.ServeHTTP(w, r)
}
