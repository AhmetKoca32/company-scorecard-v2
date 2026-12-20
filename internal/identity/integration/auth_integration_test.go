//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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

// syncBuf is a log sink that tests read while handlers may still be writing.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// stack is the application wired as production wires it: the service connects as the runtime role,
// which row-level security binds. seed and pool are the owner's (the setup tool's identity): seed
// creates organizations and users, pool runs verification queries that must see every row.
type stack struct {
	logs   *syncBuf
	srv    *httptest.Server
	store  *infra.Postgres // runtime role
	seed   *infra.Postgres // owner
	pool   *pgxpool.Pool   // owner
	hasher *infra.Argon2
	rt     *pgxpool.Pool // runtime role, for tests that run SQL as the application would
	org    string
}

func start(t *testing.T) *stack {
	t.Helper()
	ctx := t.Context()
	inst := pg.Start(t)
	admin := inst.AdminPool(t)
	if err := migrate.Up(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(ctx, inst.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	logs := &syncBuf{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	prev := slog.Default()
	slog.SetDefault(logger) // code that logs through the default logger is captured too
	t.Cleanup(func() { slog.SetDefault(prev) })
	hasher, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: 8, Time: 1, Threads: 1}, 4)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.Real{}
	dg := infra.NewDigester([]byte("0123456789abcdef0123456789abcdef"))
	store := infra.NewPostgres(pool.Pool, infra.IDs{}, dg)
	sink := infra.NewAuditSink(infra.NewAuditLog(eventlog.NewWriter(pool.Pool), dg, clk), 256, 5*time.Second, clk, logger)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = sink.Close(ctx)
	})
	seed := infra.NewPostgres(admin, infra.IDs{}, dg)
	svc, err := app.NewService(app.Deps{
		Users: store, Throttle: store, Sessions: store,
		Events: infra.NewAuditLog(eventlog.NewWriter(pool.Pool), dg, clk), Audit: sink,
		Hasher: hasher, Tokens: infra.Tokens{}, Norm: infra.EmailNormalizer{}, Clock: clk, IDs: infra.IDs{}, Log: logger,
	}, app.Settings{MaxFailures: 5, LockFor: 15 * time.Minute, AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	h := idhttp.New(idhttp.Options{Service: svc, Limiter: ratelimit.New(clk, 1000, time.Minute, 100), Now: clk.Now, Log: logger})
	mux := http.NewServeMux()
	h.Routes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	org, err := seed.CreateOrganization(ctx, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	hash, err := hasher.Hash(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range domain.Roles {
		u := domain.User{OrganizationID: org, Email: string(r) + "@example.com", Name: "Acme " + string(r), PasswordHash: hash, Role: r}
		if err := seed.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	return &stack{logs: logs, srv: srv, store: store, seed: seed, pool: admin, hasher: hasher, rt: pool.Pool, org: org}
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

// An access token lives 15 minutes; after that the browser can only log out with the refresh
// cookie. This is the one logout path TestIntegrationLogoutImmediate does not reach (it sends a
// bearer token, so the session is revoked through the access digest).
func TestIntegrationLogoutWithRefreshCookieOnly(t *testing.T) {
	s := start(t)
	a, ac := s.login(t, "owner@example.com")
	b, _ := s.login(t, "owner@example.com") // a second session must survive

	resp, _ := s.do(t, http.MethodPost, "/api/v1/auth/logout", "", struct{}{}, ac) // no Authorization header
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("cookie-only logout: %d", resp.StatusCode)
	}
	if r, _ := s.do(t, http.MethodPost, "/api/v1/auth/refresh", "", struct{}{}, ac); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the refresh token must die at once, got %d", r.StatusCode)
	}
	if r, _ := s.do(t, http.MethodGet, "/api/v1/me", a.AccessToken, nil, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the session's access token must die with it, got %d", r.StatusCode)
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

const hmacKey = "0123456789abcdef0123456789abcdef" // the key start() gives the digester

func (s *stack) attempt(t *testing.T, email, pw string) int {
	t.Helper()
	resp, _ := s.do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": email, "password": pw}, nil)
	return resp.StatusCode
}

func (s *stack) subjects(t *testing.T, kind string) []string {
	t.Helper()
	rows, err := s.pool.Query(t.Context(), `select subject from event_log where kind = $1 order by occurred_at, id`, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sub string
		if err := rows.Scan(&sub); err != nil {
			t.Fatal(err)
		}
		out = append(out, sub)
	}
	return out
}

// TestIntegrationLockHoldsAcrossEmailCaseVariants: five failures with the address spelled in different
// cases lock the one account, and the lock answers 423 for every spelling (AC-2, AC-4).
func TestIntegrationLockHoldsAcrossEmailCaseVariants(t *testing.T) {
	s := start(t)
	for _, v := range []string{"OWNER@example.com", "Owner@Example.com", "owner@EXAMPLE.COM", "oWnEr@example.com", "owner@example.com"} {
		if got := s.attempt(t, v, "wrong password!!"); got != http.StatusUnauthorized && got != http.StatusLocked {
			t.Fatalf("%s: %d", v, got)
		}
	}
	for _, v := range []string{"owner@example.com", "OWNER@EXAMPLE.COM"} {
		if got := s.attempt(t, v, password); got != http.StatusLocked {
			t.Fatalf("%s must be locked even with the right password, got %d", v, got)
		}
	}
}

// TestIntegrationEventSubjectIsAKeyedDigest pins AC-10's positive half: the subject is the first 16
// bytes of HMAC-SHA256(key, normalized e-mail) in hex, equal for case variants and different for
// another address; unknown addresses are recorded too.
func TestIntegrationEventSubjectIsAKeyedDigest(t *testing.T) {
	s := start(t)
	s.attempt(t, "Owner@Example.com", "wrong password!!")
	s.attempt(t, "OWNER@example.com", "wrong password!!")
	s.attempt(t, "ghost@example.com", "wrong password!!")

	m := hmac.New(sha256.New, []byte(hmacKey))
	m.Write([]byte("owner@example.com"))
	owner := hex.EncodeToString(m.Sum(nil)[:16])
	m = hmac.New(sha256.New, []byte(hmacKey))
	m.Write([]byte("ghost@example.com"))
	ghost := hex.EncodeToString(m.Sum(nil)[:16])

	got := s.subjects(t, "login_failed")
	if len(got) != 3 || got[0] != owner || got[1] != owner || got[2] != ghost {
		t.Fatalf("subjects = %v, want [%s %s %s]", got, owner, owner, ghost)
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(got[0]) || owner == ghost {
		t.Fatalf("subject form or separation wrong: %v", got)
	}
}

// TestIntegrationTokensAreStoredAsDigests: the database holds SHA-256 digests, never the token
// itself (ADR 0003): a database leak must not hand out sessions.
func TestIntegrationTokensAreStoredAsDigests(t *testing.T) {
	s := start(t)
	ss, cookie := s.login(t, "owner@example.com")
	var access, refresh []byte
	if err := s.pool.QueryRow(t.Context(), `select access_hash from sessions`).Scan(&access); err != nil {
		t.Fatal(err)
	}
	if err := s.pool.QueryRow(t.Context(), `select hash from refresh_tokens`).Scan(&refresh); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		stored []byte
		token  string
	}{"access": {access, ss.AccessToken}, "refresh": {refresh, cookie.Value}} {
		want := sha256.Sum256([]byte(c.token))
		if !bytes.Equal(c.stored, want[:]) {
			t.Errorf("%s token: stored value is not its SHA-256", name)
		}
		if bytes.Contains(c.stored, []byte(c.token)) {
			t.Errorf("%s token stored in the clear", name)
		}
	}
}

// TestIntegrationLogsHoldNoSecrets drives the whole stack (login, failure, lock, refresh, logout)
// with every logger captured and finds no password, token or plain e-mail in the output (AC-9).
func TestIntegrationLogsHoldNoSecrets(t *testing.T) {
	s := start(t)
	ss, cookie := s.login(t, "owner@example.com")
	resp, body := s.do(t, http.MethodPost, "/api/v1/auth/refresh", "", struct{}{}, cookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh: %d %s", resp.StatusCode, body)
	}
	var again session
	_ = json.Unmarshal(body, &again)
	newCookie := refreshCookie(resp)
	s.do(t, http.MethodPost, "/api/v1/auth/refresh", "", struct{}{}, cookie) // reuse: logs the revocation
	s.do(t, http.MethodPost, "/api/v1/auth/logout", again.AccessToken, struct{}{}, newCookie)
	for i := 0; i < 6; i++ { // failures and a lock
		s.attempt(t, "viewer@example.com", "wrong password!!")
	}
	s.do(t, http.MethodGet, "/api/v1/me", ss.AccessToken, nil, nil)

	logs := s.logs.String()
	for name, secret := range map[string]string{
		"password": password, "wrong password": "wrong password!!", "access token": ss.AccessToken,
		"second access token": again.AccessToken, "refresh token": cookie.Value, "rotated refresh token": newCookie.Value,
		"plain e-mail": "viewer@example.com", "owner e-mail": "owner@example.com",
	} {
		if secret != "" && strings.Contains(logs, secret) {
			t.Errorf("the log output contains the %s", name)
		}
	}
}
