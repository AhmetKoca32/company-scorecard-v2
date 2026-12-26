package server

import (
	"net/http"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
)

// New returns the service router. Each route function registers a module's endpoints.
func New(p Pinger, routes ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /readyz", ReadyHandler(p))
	for _, add := range routes {
		add(mux)
	}
	return requestID(clock.Real{}, secureHeaders(mux))
}

// secureHeaders adds the response headers every endpoint carries (docs/security.md).
func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// NewHTTP returns the http.Server with the timeouts a public listener needs. A server with only
// ReadHeaderTimeout lets a slow body or an idle connection hold a goroutine, and a login that waits
// for a password-hash slot, forever (spec 0002, review M-1).
func NewHTTP(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}
