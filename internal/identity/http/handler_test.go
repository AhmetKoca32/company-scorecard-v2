package idhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
)

var now = time.Date(2026, 3, 1, 14, 0, 0, 0, time.UTC)

// stub is a programmable Service that counts calls.
type stub struct {
	mu        sync.Mutex
	loginErr  error
	loginHang bool // Login waits for its context, as a request queued behind busy hash slots does
	loginDL   bool
	logins    int
	refreshes int
	authErr   error
	logoutAcc string
	logoutRef string
	profiles  []profileCall

	profileErr error
}

// profileCall is what the handler passed to Service.Profile.
type profileCall struct {
	actor  app.SessionView
	id, ip string
}

func (s *stub) Profile(_ context.Context, actor app.SessionView, id, ip string) (app.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profiles = append(s.profiles, profileCall{actor, id, ip})
	if s.profileErr != nil {
		return app.Profile{}, s.profileErr
	}
	if id == "u2" {
		return app.Profile{ID: "u2", Name: "Ayşe Yılmaz", Role: "sales"}, nil
	}
	return app.Profile{}, app.ErrNotFound
}

func (s *stub) Login(ctx context.Context, in app.LoginInput) (app.LoginResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logins++
	if s.loginHang {
		_, s.loginDL = ctx.Deadline()
		select {
		case <-ctx.Done():
			return app.LoginResult{}, ctx.Err()
		case <-time.After(2 * time.Second): // a missing deadline fails the test instead of hanging it
			return app.LoginResult{}, errors.New("no deadline reached the service")
		}
	}
	if s.loginErr != nil {
		return app.LoginResult{}, s.loginErr
	}
	return app.LoginResult{
		TokenPair: app.TokenPair{Access: "ACCESS-SECRET", AccessExpires: now.Add(15 * time.Minute), Refresh: "REFRESH-SECRET", RefreshExpires: now.Add(7 * 24 * time.Hour)},
		UserID:    "u1", OrganizationID: "o1", OrganizationName: "Acme", Role: "finance",
	}, nil
}
func (s *stub) Refresh(_ context.Context, tok string) (app.TokenPair, app.SessionView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshes++
	if tok != "REFRESH-SECRET" {
		return app.TokenPair{}, app.SessionView{}, app.ErrTokenInvalid
	}
	return app.TokenPair{Access: "ACCESS-2", AccessExpires: now.Add(30 * time.Minute), Refresh: "REFRESH-2", RefreshExpires: now.Add(7 * 24 * time.Hour)},
		app.SessionView{UserID: "u1", OrganizationID: "o1", Role: "finance"}, nil
}
func (s *stub) Logout(_ context.Context, acc, ref string) error {
	s.logoutAcc, s.logoutRef = acc, ref
	return nil
}
func (s *stub) Authenticate(_ context.Context, tok string) (app.SessionView, error) {
	if s.authErr != nil {
		return app.SessionView{}, s.authErr
	}
	if tok != "ACCESS-SECRET" {
		return app.SessionView{}, app.ErrTokenInvalid
	}
	return app.SessionView{SessionID: "s1", UserID: "u1", OrganizationID: "o1", Role: "finance"}, nil
}

type fixture struct {
	h   http.Handler
	svc *stub
	clk *clock.Fake
	log *bytes.Buffer
}

func newFixture(t *testing.T, secure bool) *fixture {
	t.Helper()
	f := &fixture{svc: &stub{}, clk: clock.NewFake(now), log: &bytes.Buffer{}}
	hd := New(Options{Service: f.svc, Limiter: ratelimit.New(f.clk, 10, time.Minute, 100), CookieSecure: secure,
		Now: f.clk.Now, Log: slog.New(slog.NewTextHandler(f.log, nil))})
	mux := http.NewServeMux()
	hd.Routes(mux)
	f.h = mux
	return f
}

func (f *fixture) do(method, path, ctype, body string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	r.RemoteAddr = "203.0.113.7:4000"
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

const goodLogin = `{"email":"ali@example.com","password":"right-password-1"}`

func TestLoginSuccessShape(t *testing.T) {
	f := newFixture(t, true)
	w := f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d headers %v", w.Code, w.Header())
	}
	var got sessionJSON
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != "ACCESS-SECRET" || got.User.Role != "finance" || got.User.Organization.ID != "o1" || got.User.Organization.Name != "Acme" {
		t.Fatalf("login response must name the organization and the role: %+v", got)
	}
	if strings.Contains(w.Body.String(), "REFRESH-SECRET") {
		t.Fatal("the refresh token never goes in the body")
	}
}

func TestLoginErrorMapping(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		retry  bool
	}{
		{"bad credentials", app.ErrBadCredential, 401, false},
		{"invalid input", app.ErrInvalidInput, 400, false},
		{"locked", &app.LockedError{Until: now.Add(14*time.Minute + 30*time.Second)}, 423, true},
		{"busy", app.ErrBusy, 503, true},
		{"unexpected", errors.New("pq: connection refused at 10.0.0.5"), 500, false},
	}
	for _, c := range cases {
		f := newFixture(t, true)
		f.svc.loginErr = c.err
		w := f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil)
		if w.Code != c.status || w.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: status %d type %q", c.name, w.Code, w.Header().Get("Content-Type"))
		}
		if (w.Header().Get("Retry-After") != "") != c.retry {
			t.Errorf("%s: Retry-After %q", c.name, w.Header().Get("Retry-After"))
		}
		if strings.Contains(w.Body.String(), "10.0.0.5") || strings.Contains(w.Body.String(), "pq:") {
			t.Errorf("%s: internal detail leaked: %s", c.name, w.Body.String())
		}
	}
	f := newFixture(t, true)
	f.svc.loginErr = &app.LockedError{Until: now.Add(14*time.Minute + 30*time.Second)}
	if ra := f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil).Header().Get("Retry-After"); ra != "870" {
		t.Fatalf("Retry-After is the remaining lock in whole seconds (rounded up), got %q", ra)
	}
}

func TestLoginBadBodiesDoNotReachTheService(t *testing.T) {
	f := newFixture(t, true)
	for name, c := range map[string]struct{ ctype, body string }{
		"not json":    {"application/json", "{nope"},
		"empty":       {"application/json", ""},
		"huge":        {"application/json", `{"email":"` + strings.Repeat("a", 10000) + `"}`},
		"wrong ctype": {"text/plain", goodLogin},
		"form":        {"application/x-www-form-urlencoded", "email=a&password=b"},
	} {
		w := f.do("POST", "/api/v1/auth/login", c.ctype, c.body, nil)
		if w.Code != 400 && w.Code != 415 {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
	if f.svc.logins != 0 {
		t.Fatalf("malformed requests reached the service %d times", f.svc.logins)
	}
}

func TestRateLimitedDoesNotCountFailure(t *testing.T) {
	f := newFixture(t, true)
	f.svc.loginErr = app.ErrBadCredential
	for i := 1; i <= 10; i++ {
		if w := f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil); w.Code != 401 {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	w := f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil)
	if w.Code != 429 || w.Header().Get("Retry-After") != "60" {
		t.Fatalf("11th request: %d Retry-After=%q", w.Code, w.Header().Get("Retry-After"))
	}
	for range 5 {
		f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil)
	}
	if f.svc.logins != 10 {
		t.Fatalf("limited requests must never reach the login use case (and so never a lock counter): %d calls", f.svc.logins)
	}
	// a malformed body is limited too: the allowance is spent before parsing
	f2 := newFixture(t, true)
	for range 10 {
		f2.do("POST", "/api/v1/auth/login", "application/json", "{", nil)
	}
	if w := f2.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil); w.Code != 429 {
		t.Fatalf("invalid requests count against the IP allowance, got %d", w.Code)
	}
}

func TestRefreshCookieAttributes(t *testing.T) {
	for _, secure := range []bool{true, false} {
		f := newFixture(t, secure)
		w := f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil)
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("want one cookie, got %v", cookies)
		}
		c := cookies[0]
		if c.Name != "refresh_token" || c.Value != "REFRESH-SECRET" || !c.HttpOnly || c.Secure != secure ||
			c.SameSite != http.SameSiteStrictMode || c.Path != "/api/v1/auth" || !c.Expires.Equal(now.Add(7*24*time.Hour)) {
			t.Fatalf("secure=%v: bad cookie %+v", secure, c)
		}
	}
}

func TestRefreshNeedsJSONContentTypeAndCookie(t *testing.T) {
	f := newFixture(t, true)
	cookie := map[string]string{"Cookie": "refresh_token=REFRESH-SECRET"}
	if w := f.do("POST", "/api/v1/auth/refresh", "text/plain", "", cookie); w.Code != 415 {
		t.Fatalf("a non-JSON refresh is refused (CSRF), got %d", w.Code)
	}
	if w := f.do("POST", "/api/v1/auth/refresh", "", "", cookie); w.Code != 415 {
		t.Fatalf("a refresh without content type is refused, got %d", w.Code)
	}
	if f.svc.refreshes != 0 {
		t.Fatal("refused requests must not reach the service")
	}
	if w := f.do("POST", "/api/v1/auth/refresh", "application/json", "{}", nil); w.Code != 401 {
		t.Fatalf("no cookie: 401, got %d", w.Code)
	}
	w := f.do("POST", "/api/v1/auth/refresh", "application/json", "{}", cookie)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "ACCESS-2") {
		t.Fatalf("refresh: %d %s", w.Code, w.Body.String())
	}
	if c := w.Result().Cookies(); len(c) != 1 || c[0].Value != "REFRESH-2" {
		t.Fatalf("refresh rotates the cookie: %v", c)
	}
	bad := f.do("POST", "/api/v1/auth/refresh", "application/json", "{}", map[string]string{"Cookie": "refresh_token=stolen"})
	if bad.Code != 401 || bad.Result().Cookies()[0].MaxAge != -1 {
		t.Fatalf("an invalid refresh token is 401 and clears the cookie: %d", bad.Code)
	}
}

func TestLogoutClearsCookie(t *testing.T) {
	f := newFixture(t, true)
	if w := f.do("POST", "/api/v1/auth/logout", "text/plain", "", nil); w.Code != 415 {
		t.Fatalf("logout needs JSON too, got %d", w.Code)
	}
	w := f.do("POST", "/api/v1/auth/logout", "application/json", "{}",
		map[string]string{"Authorization": "Bearer ACCESS-SECRET", "Cookie": "refresh_token=REFRESH-SECRET"})
	if w.Code != 204 {
		t.Fatalf("logout: %d", w.Code)
	}
	c := w.Result().Cookies()
	if len(c) != 1 || c[0].MaxAge != -1 || c[0].Value != "" || c[0].Path != "/api/v1/auth" {
		t.Fatalf("logout must delete the refresh cookie: %v", c)
	}
	if f.svc.logoutAcc != "ACCESS-SECRET" || f.svc.logoutRef != "REFRESH-SECRET" {
		t.Fatalf("both tokens go to the use case: %q %q", f.svc.logoutAcc, f.svc.logoutRef)
	}
}

func TestMeRejectsMissingAndBadAuthorization(t *testing.T) {
	f := newFixture(t, true)
	for name, hdr := range map[string]map[string]string{
		"none": nil, "wrong scheme": {"Authorization": "Basic ACCESS-SECRET"}, "empty bearer": {"Authorization": "Bearer "},
		"tampered": {"Authorization": "Bearer ACCESS-SECRETx"}, "token in the query is ignored": nil,
	} {
		path := "/api/v1/me"
		if name == "token in the query is ignored" {
			path += "?access_token=ACCESS-SECRET"
		}
		w := f.do("GET", path, "", "", hdr)
		if w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: want 401 with WWW-Authenticate, got %d", name, w.Code)
		}
	}
	w := f.do("GET", "/api/v1/me", "", "", map[string]string{"Authorization": "Bearer ACCESS-SECRET"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"role":"finance"`) {
		t.Fatalf("valid token: %d %s", w.Code, w.Body.String())
	}
}

func TestMeFailsClosedWhenTheStoreFails(t *testing.T) {
	f := newFixture(t, true)
	f.svc.authErr = errors.New("connection refused")
	w := f.do("GET", "/api/v1/me", "", "", map[string]string{"Authorization": "Bearer ACCESS-SECRET"})
	if w.Code != 503 || strings.Contains(w.Body.String(), "ACCESS-SECRET") || strings.Contains(w.Body.String(), "refused") {
		t.Fatalf("a failing session store is 503, never a pass and never a leak: %d %s", w.Code, w.Body.String())
	}
}

func TestNoSecretsInLogs(t *testing.T) {
	f := newFixture(t, true)
	f.svc.loginErr = errors.New("db exploded")
	f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil) // the 500 path logs
	f.svc.loginErr = nil
	f.do("POST", "/api/v1/auth/login", "application/json", goodLogin, nil)
	f.do("POST", "/api/v1/auth/refresh", "application/json", "{}", map[string]string{"Cookie": "refresh_token=REFRESH-SECRET"})
	f.do("POST", "/api/v1/auth/logout", "application/json", "{}", map[string]string{"Authorization": "Bearer ACCESS-SECRET"})
	for _, secret := range []string{"right-password-1", "ali@example.com", "ACCESS-SECRET", "REFRESH-SECRET", "ACCESS-2", "REFRESH-2"} {
		if strings.Contains(f.log.String(), secret) {
			t.Fatalf("log output contains %q:\n%s", secret, f.log.String())
		}
	}
}

// TestLoginHasADeadline: a login that would wait for a free hash slot is cut off with 503, not held
// until the client gives up (review M-1).
func TestLoginHasADeadline(t *testing.T) {
	f := &fixture{svc: &stub{loginHang: true}, clk: clock.NewFake(now), log: &bytes.Buffer{}}
	hd := New(Options{Service: f.svc, Limiter: ratelimit.New(f.clk, 10, time.Minute, 100), LoginTimeout: 30 * time.Millisecond,
		Now: f.clk.Now, Log: slog.New(slog.NewTextHandler(f.log, nil))})
	mux := http.NewServeMux()
	hd.Routes(mux)
	f.h = mux

	start := time.Now()
	w := f.do(http.MethodPost, "/api/v1/auth/login", "application/json", `{"email":"a@example.com","password":"a-long-enough-pass"}`, nil)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" {
		t.Fatalf("want 503 with Retry-After, got %d %v", w.Code, w.Header())
	}
	if !f.svc.loginDL {
		t.Fatal("the service must receive a context with a deadline")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("the request was not cut off in time: %v", time.Since(start))
	}
}

// AC-1: nothing the client sends chooses the organization; the service gets the session's.
func TestUserProfileIgnoresClientOrganization(t *testing.T) {
	f := newFixture(t, true)
	auth := map[string]string{"Authorization": "Bearer ACCESS-SECRET"}
	withHeaders := func(extra map[string]string) map[string]string {
		h := map[string]string{}
		for k, v := range auth {
			h[k] = v
		}
		for k, v := range extra {
			h[k] = v
		}
		return h
	}
	cases := []struct {
		name, path, ctype, body string
		hdr                     map[string]string
	}{
		{"plain", "/api/v1/users/u2", "", "", auth},
		{"header", "/api/v1/users/u2", "", "", withHeaders(map[string]string{
			"X-Organization-Id": "o2", "X-Tenant-Id": "o2", "X-Org": "o2", "Organization-Id": "o2"})},
		{"query", "/api/v1/users/u2?organization_id=o2&tenant_id=o2&org=o2&organization=o2", "", "", auth},
		{"body", "/api/v1/users/u2", "application/json", `{"organization_id":"o2","tenant_id":"o2"}`, auth},
		{"cookie", "/api/v1/users/u2", "", "", withHeaders(map[string]string{"Cookie": "organization_id=o2; tenant_id=o2"})},
	}
	for _, c := range cases {
		w := f.do(http.MethodGet, c.path, c.ctype, c.body, c.hdr)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"Ayşe Yılmaz"`) || !strings.Contains(w.Body.String(), `"role":"sales"`) {
			t.Fatalf("%s: %d %s", c.name, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "email") {
			t.Fatalf("%s: the profile must not carry an e-mail: %s", c.name, w.Body.String())
		}
	}
	if len(f.svc.profiles) != len(cases) {
		t.Fatalf("want %d service calls, got %d", len(cases), len(f.svc.profiles))
	}
	for i, p := range f.svc.profiles {
		if p.actor.OrganizationID != "o1" || p.actor.UserID != "u1" || p.id != "u2" {
			t.Fatalf("%s: the service must get the session's organization o1, got %+v", cases[i].name, p)
		}
		if p.ip != "203.0.113.7" {
			t.Fatalf("%s: the resolved client address goes to the audit event, got %q", cases[i].name, p.ip)
		}
	}
}

func TestUserProfileNeedsAuth(t *testing.T) {
	f := newFixture(t, true)
	for name, hdr := range map[string]map[string]string{
		"none": nil, "wrong": {"Authorization": "Bearer nope"}, "scheme": {"Authorization": "Basic QUJD"},
	} {
		w := f.do(http.MethodGet, "/api/v1/users/u2", "", "", hdr)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s: want 401, got %d", name, w.Code)
		}
	}
	if len(f.svc.profiles) != 0 {
		t.Fatal("an unauthenticated request must not reach the service")
	}
}

// AC-3: every miss answers with the same status and the same bytes, whatever id was asked for.
func TestUserProfileNotFoundIsIdenticalForEveryID(t *testing.T) {
	f := newFixture(t, true)
	auth := map[string]string{"Authorization": "Bearer ACCESS-SECRET"}
	var first string
	for i, id := range []string{"u-missing", "0190a0b0-2222-7000-8000-000000000003", "not-a-uuid", "u2x", "%20"} {
		w := f.do(http.MethodGet, "/api/v1/users/"+id, "", "", auth)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%q: want 404, got %d", id, w.Code)
		}
		if i == 0 {
			first = w.Body.String()
		} else if w.Body.String() != first {
			t.Fatalf("%q: the body differs from the first miss:\n%s\n%s", id, w.Body.String(), first)
		}
		if strings.Contains(w.Body.String(), id) && id != "u2x" {
			t.Fatalf("%q: the answer must not echo the id: %s", id, w.Body.String())
		}
	}
}

type ready struct{}

func (ready) Ping(context.Context) error { return nil }

// The support code a user reads out must lead to the cause, not only to the request line.
func TestFailuresAreLoggedWithTheRequestID(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	prev := slog.Default()
	slog.SetDefault(log)
	t.Cleanup(func() { slog.SetDefault(prev) })

	svc := &stub{}
	hd := New(Options{Service: svc, Limiter: ratelimit.New(clock.NewFake(now), 10, time.Minute, 100), Log: log})
	h := server.New(ready{}, hd.Routes)
	get := func() (int, string) {
		logs.Reset()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/users/user-7f3a", nil)
		r.Header.Set("Authorization", "Bearer ACCESS-SECRET")
		r.Header.Set("X-Request-Id", "req-0a1b2c3d")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, logs.String()
	}
	line := func(out, msg string) string {
		for l := range strings.SplitSeq(out, "\n") {
			if strings.Contains(l, `msg="`+msg+`"`) {
				return l
			}
		}
		t.Fatalf("no %q line in: %s", msg, out)
		return ""
	}
	for _, c := range []struct {
		msg    string
		status int
		set    func()
		want   []string
	}{
		{"session lookup failed", 503, func() { svc.authErr = errors.New("store-down") }, []string{"err=store-down"}},
		{"request failed", 500, func() { svc.authErr, svc.profileErr = nil, errors.New("query-down") }, []string{"err=query-down", "tenant_id=o1"}},
	} {
		c.set()
		status, out := get()
		if status != c.status {
			t.Fatalf("%s: status %d, want %d", c.msg, status, c.status)
		}
		l := line(out, c.msg)
		for _, want := range append(c.want, "request_id=req-0a1b2c3d", `route="GET /api/v1/users/{id}"`) {
			if !strings.Contains(l, want) {
				t.Errorf("%s: the line must carry %s: %s", c.msg, want, l)
			}
		}
		if strings.Contains(out, "user-7f3a") || strings.Contains(out, "ACCESS-SECRET") {
			t.Errorf("%s: the raw path or the token reached the log: %s", c.msg, out)
		}
	}
}
