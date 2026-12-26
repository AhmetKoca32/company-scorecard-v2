package idhttp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"net/netip"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/problem"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
)

// Service is the part of app.Service the handlers call.
type Service interface {
	Login(ctx context.Context, in app.LoginInput) (app.LoginResult, error)
	Refresh(ctx context.Context, refreshToken string) (app.TokenPair, app.SessionView, error)
	Logout(ctx context.Context, accessToken, refreshToken string) error
	// Profile reads a user of the actor's own organization; ErrNotFound for anything else.
	Profile(ctx context.Context, actor app.SessionView, id, ip string) (app.Profile, error)
	Authenticator
}

// Authenticator resolves an access token.
type Authenticator interface {
	Authenticate(ctx context.Context, accessToken string) (app.SessionView, error)
}

// Limiter is the per-key request allowance (internal/platform/ratelimit satisfies it).
type Limiter interface {
	Allow(key string) (ok bool, retryAfter time.Duration)
}

// Options configure Handler.
type Options struct {
	Service        Service
	Limiter        Limiter
	TrustedProxies []netip.Prefix
	CookieSecure   bool
	// LoginTimeout bounds one login, including the wait for a free password-hash slot; past it the
	// answer is 503 instead of a request that waits as long as the client does. Default 3 s.
	LoginTimeout time.Duration
	Now          func() time.Time
	Log          *slog.Logger
}

// Handler serves the auth endpoints.
type Handler struct{ Options }

// New returns a Handler.
func New(o Options) *Handler {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.LoginTimeout <= 0 {
		o.LoginTimeout = 3 * time.Second
	}
	if o.Now == nil {
		o.Now = clock.Real{}.Now
	}
	return &Handler{o}
}

const (
	refreshCookie = "refresh_token"
	cookiePath    = "/api/v1/auth"
	maxBody       = 4 << 10
)

// Routes registers the endpoints on mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/auth/login", noStore(http.HandlerFunc(h.login)))
	mux.Handle("POST /api/v1/auth/refresh", noStore(http.HandlerFunc(h.refresh)))
	mux.Handle("POST /api/v1/auth/logout", noStore(http.HandlerFunc(h.logout)))
	mux.Handle("GET /api/v1/me", RequireAuth(h.Service, http.HandlerFunc(h.me)))
	mux.Handle("GET /api/v1/users/{id}", RequireAuth(h.Service, http.HandlerFunc(h.userProfile)))
}

type userJSON struct {
	ID           string `json:"id"`
	Role         string `json:"role"`
	Organization struct {
		ID   string `json:"id"`
		Name string `json:"name,omitempty"`
	} `json:"organization"`
}

type sessionJSON struct {
	AccessToken string    `json:"access_token"`
	ExpiresAt   time.Time `json:"expires_at"`
	User        userJSON  `json:"user"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// requireJSON enforces application/json: with SameSite=Strict on the refresh cookie it is what
// keeps a cross-site form post from driving refresh or logout.
func requireJSON(w http.ResponseWriter, r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		problem.Write(w, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Content-Type must be application/json.", 0)
		return false
	}
	return true
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: refreshCookie, Value: token, Path: cookiePath, Expires: expires,
		HttpOnly: true, Secure: h.CookieSecure, SameSite: http.SameSiteStrictMode})
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: refreshCookie, Value: "", Path: cookiePath, MaxAge: -1,
		HttpOnly: true, Secure: h.CookieSecure, SameSite: http.SameSiteStrictMode})
}

func (h *Handler) internalError(w http.ResponseWriter, r *http.Request, err error) {
	// The matched route, never the raw path: a path may carry a user id (docs/security.md).
	attrs := []any{"request_id", server.RequestID(r.Context()), "route", r.Pattern, "err", err}
	if v, ok := SessionFrom(r.Context()); ok {
		attrs = append(attrs, "tenant_id", v.OrganizationID)
	}
	h.Log.ErrorContext(r.Context(), "request failed", attrs...)
	problem.Write(w, http.StatusInternalServerError, "internal", "Internal error", "", 0)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	ip := ClientIP(r, h.TrustedProxies)
	// The allowance is spent before anything else: a request refused here never reaches the
	// service, so it cannot move a lock counter (AC-5).
	if ok, wait := h.Limiter.Allow(ip); !ok {
		secs := int(math.Ceil(wait.Seconds()))
		problem.Write(w, http.StatusTooManyRequests, "rate-limited", "Too many requests", "Too many login requests.", max(secs, 1))
		return
	}
	if !requireJSON(w, r) {
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(&body); err != nil {
		problem.Write(w, http.StatusBadRequest, "invalid-input", "Invalid request", "The request body is not valid.", 0)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.LoginTimeout)
	defer cancel()
	res, err := h.Service.Login(ctx, app.LoginInput{Email: body.Email, Password: body.Password, IP: ip})
	var locked *app.LockedError
	switch {
	case err == nil:
		h.setRefreshCookie(w, res.Refresh, res.RefreshExpires)
		out := sessionJSON{AccessToken: res.Access, ExpiresAt: res.AccessExpires}
		out.User = userJSON{ID: res.UserID, Role: string(res.Role)}
		out.User.Organization.ID, out.User.Organization.Name = res.OrganizationID, res.OrganizationName
		writeJSON(w, http.StatusOK, out)
	case errors.Is(err, app.ErrInvalidInput):
		problem.Write(w, http.StatusBadRequest, "invalid-input", "Invalid request", "Check the e-mail address and password.", 0)
	case errors.Is(err, app.ErrBadCredential):
		problem.Write(w, http.StatusUnauthorized, "invalid-credentials", "Unauthorized", "Invalid e-mail or password.", 0)
	case errors.As(err, &locked):
		secs := int(math.Ceil(locked.Until.Sub(h.Now()).Seconds()))
		problem.Write(w, http.StatusLocked, "account-locked", "Locked", "Too many failed attempts.", max(secs, 1))
	case errors.Is(err, app.ErrBusy), errors.Is(err, context.DeadlineExceeded):
		problem.Write(w, http.StatusServiceUnavailable, "unavailable", "Service unavailable", "", 1)
	default:
		h.internalError(w, r, err)
	}
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	c, err := r.Cookie(refreshCookie)
	if err != nil || c.Value == "" {
		problem.Write(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Authentication is required.", 0)
		return
	}
	pair, v, err := h.Service.Refresh(r.Context(), c.Value)
	switch {
	case err == nil:
		h.setRefreshCookie(w, pair.Refresh, pair.RefreshExpires)
		out := sessionJSON{AccessToken: pair.Access, ExpiresAt: pair.AccessExpires}
		out.User = userJSON{ID: v.UserID, Role: string(v.Role)}
		out.User.Organization.ID = v.OrganizationID
		writeJSON(w, http.StatusOK, out)
	case isInvalid(err):
		h.clearRefreshCookie(w)
		problem.Write(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Authentication is required.", 0)
	default:
		h.internalError(w, r, err)
	}
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var refresh string
	if c, err := r.Cookie(refreshCookie); err == nil {
		refresh = c.Value
	}
	if err := h.Service.Logout(r.Context(), bearer(r), refresh); err != nil {
		h.internalError(w, r, err)
		return
	}
	h.clearRefreshCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	v, _ := SessionFrom(r.Context())
	u := userJSON{ID: v.UserID, Role: string(v.Role)}
	u.Organization.ID = v.OrganizationID
	writeJSON(w, http.StatusOK, u)
}

// userProfile serves the profile (name, role) of a user of the caller's own organization. The
// organization is the one in the caller's session. Nothing the client sends (header, query, body)
// is read to choose it, and a user of another organization answers exactly as a missing one.
func (h *Handler) userProfile(w http.ResponseWriter, r *http.Request) {
	v, _ := SessionFrom(r.Context())
	p, err := h.Service.Profile(r.Context(), v, r.PathValue("id"), ClientIP(r, h.TrustedProxies))
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Role string `json:"role"`
		}{p.ID, p.Name, string(p.Role)})
	case errors.Is(err, app.ErrNotFound):
		problem.Write(w, http.StatusNotFound, "not-found", "Not found", "", 0)
	default:
		h.internalError(w, r, err)
	}
}

func isInvalid(err error) bool { return errors.Is(err, app.ErrTokenInvalid) }

// noStore keeps tokens and errors out of any cache.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
