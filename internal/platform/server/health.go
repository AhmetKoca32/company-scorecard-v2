// Package server holds the HTTP wiring of the API service.
package server

import (
	"context"
	"net/http"
	"time"
)

// Pinger reports whether a dependency (the database) is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

const readyTimeout = 2 * time.Second

// ReadyHandler answers GET /readyz: 200 when the dependency is reachable,
// 503 otherwise. The bodies are fixed strings and never carry a version,
// an address or an error text.
func ReadyHandler(p Pinger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err := p.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready"))
			return
		}
		_, _ = w.Write([]byte("ready"))
	})
}

// New returns the service router.
func New(p Pinger) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /readyz", ReadyHandler(p))
	return mux
}
