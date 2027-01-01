//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	idhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/http"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	japp "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	jinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
	qapp "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	qinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/infra"
	scapp "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
	schttp "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/http"
	scinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

const password = "correct horse battery"

// newYear is 31 December 23:30 UTC: already January in Istanbul, still December in New York.
var newYear = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)

// stack serves identity and scorecard as the runtime role. The scorecard's clock is fixed at newYear;
// identity keeps the real one, which decides when a token expires.
type stack struct {
	url   string
	seed  *infra.Postgres // owner
	admin *pgxpool.Pool   // owner
	hash  string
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
	hasher, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: 8, Time: 1, Threads: 1}, 4)
	if err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.DiscardHandler)
	clk := clock.Real{}
	dg := infra.NewDigester([]byte("0123456789abcdef0123456789abcdef"))
	store := infra.NewPostgres(pool.Pool, infra.IDs{}, dg)
	events := infra.NewAuditLog(eventlog.NewWriter(pool.Pool), dg, clk)
	sink := infra.NewAuditSink(events, 16, 5*time.Second, clk, quiet)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = sink.Close(ctx)
	})
	svc, err := app.NewService(app.Deps{
		Users: store, Throttle: store, Sessions: store, Events: events, Audit: sink,
		Hasher: hasher, Tokens: infra.Tokens{}, Norm: infra.EmailNormalizer{}, Clock: clk, IDs: infra.IDs{}, Log: quiet,
	}, app.Settings{MaxFailures: 5, LockFor: 15 * time.Minute, AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	identity := idhttp.New(idhttp.Options{Service: svc, Limiter: ratelimit.New(clk, 1000, time.Minute, 100), Now: clk.Now, Log: quiet})
	quotes, err := qapp.NewService(qapp.Deps{Store: qinfra.NewPostgres(pool), Actors: qinfra.NewActors(svc), TitleKeys: qinfra.TitleKeys{},
		Jobs:     qinfra.NewJobs(japp.NewQuoteJobs(jinfra.NewPostgres(pool))),
		Attempts: qinfra.NewAttempts(eventlog.NewWriter(pool.Pool), clk), Clock: clk, IDs: infra.IDs{}, Log: quiet})
	if err != nil {
		t.Fatal(err)
	}
	scorecard, err := schttp.New(schttp.Options{
		Service: scapp.NewService(scinfra.NewHeaders(svc), scinfra.NewPipeline(quotes), clock.NewFake(newYear), quiet),
		Auth:    func(next http.Handler) http.Handler { return idhttp.RequireAuth(svc, next) },
		Viewer: func(ctx context.Context) (scapp.Viewer, bool) {
			v, ok := idhttp.SessionFrom(ctx)
			return scapp.Viewer{UserID: v.UserID, OrganizationID: v.OrganizationID}, ok
		},
		Log: quiet,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.New(pool, identity.Routes, scorecard.Routes))
	t.Cleanup(srv.Close)
	hash, err := hasher.Hash(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	return &stack{url: srv.URL, seed: infra.NewPostgres(admin, infra.IDs{}, dg), admin: admin, hash: hash}
}

// org creates an organization; an empty zone leaves the column NULL.
func (s *stack) org(t *testing.T, name, zone string) string {
	t.Helper()
	id, err := s.seed.CreateOrganization(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	if zone != "" {
		if _, err := s.admin.Exec(t.Context(), `update organizations set timezone = $2 where id = $1`, id, zone); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func (s *stack) user(t *testing.T, org, email, name string, role domain.Role) {
	t.Helper()
	if err := s.seed.CreateUser(t.Context(), domain.User{OrganizationID: org, Email: email, Name: name, PasswordHash: s.hash, Role: role}); err != nil {
		t.Fatal(err)
	}
}

func (s *stack) send(t *testing.T, method, path, token, body string, header map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, s.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(b)
}

func (s *stack) login(t *testing.T, email string) string {
	t.Helper()
	code, body := s.send(t, http.MethodPost, "/api/v1/auth/login", "", `{"email":"`+email+`","password":"`+password+`"}`, nil)
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal([]byte(body), &out); code != http.StatusOK || err != nil || out.AccessToken == "" {
		t.Fatalf("login %s: %d %s", email, code, body)
	}
	return out.AccessToken
}

type card struct {
	User         struct{ Name, Role string }
	Organization struct{ Name string }
	Period       struct {
		Year, Quarter int
		Month         string
	}
}

func (s *stack) card(t *testing.T, email string) card {
	t.Helper()
	code, body := s.send(t, http.MethodGet, "/api/v1/scorecard", s.login(t, email), "", nil)
	var c card
	if err := json.Unmarshal([]byte(body), &c); code != http.StatusOK || err != nil {
		t.Fatalf("scorecard for %s: %d %s", email, code, body)
	}
	return c
}

// AC-1: the header is the user's and the organization's own record, and the period is the
// organization's calendar's.
func TestIntegrationScorecardHeader(t *testing.T) {
	s := start(t)
	for _, c := range []struct {
		org, zone, email string
		year, quarter    int
		month            string
	}{
		{"Istanbul Ltd", "Europe/Istanbul", "ist@example.com", 2027, 1, "2027-01"},
		{"Zonesuz Ltd", "", "null@example.com", 2027, 1, "2027-01"},
		{"New York Inc", "America/New_York", "ny@example.com", 2026, 4, "2026-12"},
	} {
		s.user(t, s.org(t, c.org, c.zone), c.email, "Kişi "+c.org, domain.RoleFinance)
		got := s.card(t, c.email)
		if got.User.Name != "Kişi "+c.org || got.User.Role != "finance" || got.Organization.Name != c.org {
			t.Errorf("%s: header = %+v", c.org, got)
		}
		if got.Period.Year != c.year || got.Period.Quarter != c.quarter || got.Period.Month != c.month {
			t.Errorf("%s (%q): period = %+v, want %d Q%d %s", c.org, c.zone, got.Period, c.year, c.quarter, c.month)
		}
	}
}

// AC-3: each of the four roles reads the scorecard; no session reads none.
func TestIntegrationScorecardForEveryRole(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	if len(domain.Roles) != 4 {
		t.Fatalf("the spec names four roles, the code has %d", len(domain.Roles))
	}
	for _, r := range domain.Roles {
		s.user(t, org, string(r)+"@example.com", "U "+string(r), r)
		if got := s.card(t, string(r)+"@example.com"); got.User.Role != string(r) {
			t.Errorf("%s: got %+v", r, got)
		}
	}
	for _, token := range []string{"", "not-a-token"} {
		if code, body := s.send(t, http.MethodGet, "/api/v1/scorecard", token, "", nil); code != http.StatusUnauthorized || strings.Contains(body, "Acme") {
			t.Errorf("token %q: want 401, got %d %s", token, code, body)
		}
	}
}

// AC-4: with no data the figures are null (never 0) and the sections are empty lists (never null).
func TestIntegrationScorecardIsEmpty(t *testing.T) {
	s := start(t)
	s.user(t, s.org(t, "Acme", ""), "a@example.com", "Ayşe", domain.RoleOwner)
	_, body := s.send(t, http.MethodGet, "/api/v1/scorecard", s.login(t, "a@example.com"), "", nil)
	for _, want := range []string{
		`"heroes":{"quarter_target":null,"open_quotes":null,"month_net":null,"overdue":null}`,
		`"target_chart":[]`, `"overdue_collections":[]`, `"expense_breakdown":[]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("want %s in %s", want, body)
		}
	}
}

// AC-5: A's user sees A only, whatever the request claims.
func TestIntegrationScorecardNeverShowsAnotherOrganization(t *testing.T) {
	s := start(t)
	orgA, orgB := s.org(t, "Alfa Ltd", ""), s.org(t, "Beta Gizli AS", "America/New_York")
	s.user(t, orgA, "a@example.com", "Ayşe Alfa", domain.RoleViewer)
	s.user(t, orgB, "b@example.com", "Berk Beta", domain.RoleOwner)
	s.user(t, orgB, "b2@example.com", "Banu Beta", domain.RoleSales)
	token := s.login(t, "a@example.com")
	_, plain := s.send(t, http.MethodGet, "/api/v1/scorecard", token, "", nil)
	if !strings.Contains(plain, "Alfa Ltd") || !strings.Contains(plain, "2027-01") {
		t.Fatalf("A's own scorecard: %s", plain)
	}
	claims := map[string]string{"X-Tenant-Id": orgB, "X-Organization-Id": orgB, "X-Org-Id": orgB}
	for _, path := range []string{
		"/api/v1/scorecard?organization_id=" + orgB + "&tenant_id=" + orgB + "&org=" + orgB,
		"/api/v1/scorecard",
	} {
		code, body := s.send(t, http.MethodGet, path, token, `{"organization_id":"`+orgB+`"}`, claims)
		if code != http.StatusOK || body != plain {
			t.Errorf("%s: a claim changed the answer: %d %s", path, code, body)
		}
		for _, secret := range []string{orgB, "Beta", "Berk", "Banu", "b@example.com", "2026-12", "New_York"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s: B's %q is in A's answer: %s", path, secret, body)
			}
		}
	}
	// the other direction shows the data was there to leak
	if got := s.card(t, "b@example.com"); got.Organization.Name != "Beta Gizli AS" || got.Period.Month != "2026-12" {
		t.Fatalf("B's own scorecard: %+v", got)
	}
}
