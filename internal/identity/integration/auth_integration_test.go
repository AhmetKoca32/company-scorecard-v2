//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	idhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/http"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

const password = "correct horse battery"

type stack struct {
	srv   *httptest.Server
	store *infra.Postgres
	pool  *db.Pool
	org   string
}

func start(t *testing.T) *stack {
	t.Helper()
	ctx := t.Context()
	pool, err := db.Open(ctx, pg.Start(t).URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := migrate.Up(ctx, pool.Pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	hasher, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: 8, Time: 1, Threads: 1}, 4)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.Real{}
	dg := infra.NewDigester([]byte("0123456789abcdef0123456789abcdef"))
	store := infra.NewPostgres(pool.Pool, infra.IDs{}, dg)
	svc := app.NewService(app.Deps{
		Users: store, Throttle: store, Sessions: store,
		Events: infra.NewAuditLog(eventlog.NewWriter(pool.Pool), dg, clk),
		Hasher: hasher, Tokens: infra.Tokens{}, Norm: infra.EmailNormalizer{}, Clock: clk, IDs: infra.IDs{},
	}, app.Settings{MaxFailures: 5, LockFor: 15 * time.Minute, AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour})
	h := idhttp.New(idhttp.Options{Service: svc, Limiter: ratelimit.New(clk, 1000, time.Minute, 100), Now: clk.Now})
	mux := http.NewServeMux()
	h.Routes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	org, err := store.CreateOrganization(ctx, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	hash, err := hasher.Hash(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range domain.Roles {
		u := domain.User{OrganizationID: org, Email: string(r) + "@example.com", PasswordHash: hash, Role: r}
		if err := store.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	return &stack{srv: srv, store: store, pool: pool, org: org}
}

type session struct {
	AccessToken string `json:"access_token"`
	User        struct {
		ID           string `json:"id"`
		Role         string `json:"role"`
		Organization struct{ ID, Name string }
	} `json:"user"`
}

func (s *stack) do(t *testing.T, method, path, bearer string, body any, cookie *http.Cookie) (reply, []byte) {
	t.Helper()
	var rd bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&rd).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequestWithContext(context.Background(), method, s.srv.URL+path, &rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	_, _ = out.ReadFrom(resp.Body)
	_ = resp.Body.Close()
	return reply{StatusCode: resp.StatusCode, Cookies: resp.Cookies()}, out.Bytes()
}

// reply is the part of an HTTP response the tests look at, with the body already closed.
type reply struct {
	StatusCode int
	Cookies    []*http.Cookie
}

func refreshCookie(resp reply) *http.Cookie {
	for _, c := range resp.Cookies {
		if c.Name == "refresh_token" {
			return c
		}
	}
	return nil
}

func (s *stack) login(t *testing.T, email string) (session, *http.Cookie) {
	t.Helper()
	resp, body := s.do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": email, "password": password}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login %s: %d %s", email, resp.StatusCode, body)
	}
	var ss session
	if err := json.Unmarshal(body, &ss); err != nil {
		t.Fatal(err)
	}
	c := refreshCookie(resp)
	if c == nil || !c.HttpOnly || c.Value == "" {
		t.Fatalf("missing HttpOnly refresh cookie: %+v", c)
	}
	return ss, c
}

func TestIntegrationLoginReturnsOrgAndRole(t *testing.T) {
	s := start(t)
	for _, r := range domain.Roles {
		ss, _ := s.login(t, strings.ToUpper(string(r))+"@Example.com") // case variants log in too
		if ss.User.Role != string(r) || ss.User.Organization.ID != s.org || ss.User.Organization.Name != "Acme" {
			t.Fatalf("role %s: got %+v", r, ss.User)
		}
		resp, body := s.do(t, http.MethodGet, "/api/v1/me", ss.AccessToken, nil, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), string(r)) {
			t.Fatalf("me for %s: %d %s", r, resp.StatusCode, body)
		}
	}
	if resp, _ := s.do(t, http.MethodGet, "/api/v1/me", "", nil, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me without a token: %d", resp.StatusCode)
	}
}

func TestIntegrationRefreshReuseRace(t *testing.T) {
	s := start(t)
	ss, old := s.login(t, "owner@example.com")

	const n = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	var ok []reply
	var okBodies []session
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, body := s.do(t, http.MethodPost, "/api/v1/auth/refresh", "", struct{}{}, old)
			if resp.StatusCode == http.StatusOK {
				var x session
				_ = json.Unmarshal(body, &x)
				mu.Lock()
				ok = append(ok, resp)
				okBodies = append(okBodies, x)
				mu.Unlock()
			} else if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("unexpected status %d", resp.StatusCode)
			}
		}()
	}
	wg.Wait()
	if len(ok) != 1 {
		t.Fatalf("exactly one concurrent refresh may win, got %d", len(ok))
	}
	// Reuse revoked the whole session: the winner's new tokens and the original access token die.
	if resp, _ := s.do(t, http.MethodGet, "/api/v1/me", okBodies[0].AccessToken, nil, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access token of a reused session must be rejected, got %d", resp.StatusCode)
	}
	if resp, _ := s.do(t, http.MethodPost, "/api/v1/auth/refresh", "", struct{}{}, refreshCookie(ok[0])); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the winner's refresh token must be revoked too, got %d", resp.StatusCode)
	}
	_ = ss
	var reuse int
	if err := s.pool.QueryRow(t.Context(), `SELECT count(*) FROM event_log WHERE kind = 'refresh_token_reused'`).Scan(&reuse); err != nil || reuse == 0 {
		t.Fatalf("a refresh_token_reused event must be logged, got %d (%v)", reuse, err)
	}
}

func TestIntegrationLogoutImmediate(t *testing.T) {
	s := start(t)
	a, ac := s.login(t, "owner@example.com")
	b, _ := s.login(t, "owner@example.com") // a second session must survive

	resp, _ := s.do(t, http.MethodPost, "/api/v1/auth/logout", a.AccessToken, struct{}{}, ac)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	if r, _ := s.do(t, http.MethodGet, "/api/v1/me", a.AccessToken, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access token must die at once, got %d", r.StatusCode)
	}
	if r, _ := s.do(t, http.MethodPost, "/api/v1/auth/refresh", "", struct{}{}, ac); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("refresh token must die at once, got %d", r.StatusCode)
	}
	if r, _ := s.do(t, http.MethodGet, "/api/v1/me", b.AccessToken, nil, nil); r.StatusCode != http.StatusOK {
		t.Fatalf("another session must stay valid, got %d", r.StatusCode)
	}
}

func TestIntegrationAuditLogHoldsDigestNotEmail(t *testing.T) {
	s := start(t)
	s.do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": "owner@example.com", "password": "wrong password!!"}, nil)
	var n, leaks int
	if err := s.pool.QueryRow(t.Context(), `SELECT count(*) FROM event_log WHERE kind = 'login_failed'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("expected one login_failed event, got %d (%v)", n, err)
	}
	if err := s.pool.QueryRow(t.Context(), `SELECT count(*) FROM event_log e WHERE e::text ILIKE '%owner@example.com%' OR e::text ILIKE '%wrong password%'`).Scan(&leaks); err != nil || leaks != 0 {
		t.Fatalf("event_log must not hold the e-mail or password, leaks=%d (%v)", leaks, err)
	}
}
