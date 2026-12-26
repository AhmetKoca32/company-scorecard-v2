// Package idhttp is the HTTP surface of the identity module: login, refresh, logout, /me.
// It calls the app service only; adapters and settings are bound in cmd/api.
package idhttp

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/problem"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
)

// ClientIP returns the address rate limiting and the event log use for a request. The peer's
// X-Forwarded-For is believed only when the peer itself is a trusted proxy; the chain is then
// read from the right and the first address that is not a trusted proxy wins, so a client cannot
// choose its own address by writing the left end. Anything unparseable falls back to the peer.
// IPv6 addresses collapse to their /64 so one host cannot spread over its whole prefix.
func ClientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	peer = peer.Unmap()
	if !contains(trusted, peer) {
		return key(peer)
	}
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		raw := strings.TrimSpace(parts[i])
		if raw == "" {
			continue
		}
		ip, err := netip.ParseAddr(raw)
		if err != nil {
			return key(peer)
		}
		ip = ip.Unmap()
		if !contains(trusted, ip) {
			return key(ip)
		}
	}
	return key(peer)
}

func contains(nets []netip.Prefix, a netip.Addr) bool {
	for _, n := range nets {
		if n.Contains(a) {
			return true
		}
	}
	return false
}

func key(a netip.Addr) string {
	if a.Is6() {
		p, _ := a.Prefix(64)
		return p.String()
	}
	return a.String()
}

type ctxKey struct{}

// SessionFrom returns the session RequireAuth put in the context.
func SessionFrom(ctx context.Context) (app.SessionView, bool) {
	v, ok := ctx.Value(ctxKey{}).(app.SessionView)
	return v, ok
}

// bearer extracts the token of an "Authorization: Bearer <token>" header.
func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

// RequireAuth lets a request through only with a valid access token. A missing, malformed,
// tampered, expired or revoked token is 401; a failing session store is 503, never a pass, and its
// cause is logged with the request id (the support code the user sees).
func RequireAuth(a Authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		v, err := a.Authenticate(r.Context(), bearer(r))
		switch {
		case err == nil:
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, v)))
		case isInvalid(err):
			w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
			problem.Write(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Authentication is required.", 0)
		default:
			slog.ErrorContext(r.Context(), "session lookup failed", "request_id", server.RequestID(r.Context()), "route", r.Pattern, "err", err)
			problem.Write(w, http.StatusServiceUnavailable, "unavailable", "Service unavailable", "", 0)
		}
	})
}
