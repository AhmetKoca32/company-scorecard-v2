package server

import "net/http"

// New returns the service router. Each route function registers a module's endpoints.
func New(p Pinger, routes ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /readyz", ReadyHandler(p))
	for _, add := range routes {
		add(mux)
	}
	return secureHeaders(mux)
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
