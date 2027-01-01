//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	idhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/http"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	japp "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	jhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/http"
	jinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
	qapp "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	qhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/http"
	qinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/infra"
	scapp "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
	schttp "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/http"
	scinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

// newYear is 31 December 23:30 UTC: already 1 January 2027 in Istanbul, still December in New York.
var newYear = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)

// syncBuffer is a log target several requests may write to.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// stack serves identity, quotes and the scorecard as the runtime role. A user signs in with the
// bearer token "<user id>/<organization id>": who a session belongs to is identity's own tests'
// matter; the role still comes from the user's record through the production adapter.
type stack struct {
	url     string
	clock   *clock.Fake // of quotes and the scorecard
	admin   *pgxpool.Pool
	runtime *pgxpool.Pool
	seed    *infra.Postgres
	logs    *syncBuffer
	keys    int
}

type user struct{ id, org, email string }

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
	if err := db.CheckRuntimeRole(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := &stack{clock: clock.NewFake(newYear), admin: admin, runtime: pool.Pool, logs: &syncBuffer{}}
	log := slog.New(slog.NewTextHandler(s.logs, nil))
	dg := infra.NewDigester([]byte("0123456789abcdef0123456789abcdef"))
	store := infra.NewPostgres(pool.Pool, infra.IDs{}, dg)
	hasher, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: 8, Time: 1, Threads: 1}, 1)
	if err != nil {
		t.Fatal(err)
	}
	events := infra.NewAuditLog(eventlog.NewWriter(pool.Pool), dg, clock.Real{})
	sink := infra.NewAuditSink(events, 16, 5*time.Second, clock.Real{}, log)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = sink.Close(ctx)
	})
	identity, err := app.NewService(app.Deps{Users: store, Throttle: store, Sessions: store, Events: events, Audit: sink,
		Hasher: hasher, Tokens: infra.Tokens{}, Norm: infra.EmailNormalizer{}, Clock: clock.Real{}, IDs: infra.IDs{}, Log: log,
	}, app.Settings{MaxFailures: 5, LockFor: time.Minute, AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	jobStore := jinfra.NewPostgres(pool)
	quotes, err := qapp.NewService(qapp.Deps{Store: qinfra.NewPostgres(pool), Actors: qinfra.NewActors(identity), Jobs: qinfra.NewJobs(japp.NewQuoteJobs(jobStore)), TitleKeys: qinfra.TitleKeys{},
		Attempts: qinfra.NewAttempts(eventlog.NewWriter(pool.Pool), s.clock), Clock: s.clock, IDs: infra.IDs{}, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	auth := func(next http.Handler) http.Handler { return idhttp.RequireAuth(tokens{}, next) }
	quotesHTTP, err := qhttp.New(qhttp.Options{Service: quotes, Auth: auth, Log: log, Writes: ratelimit.New(clock.Real{}, 10_000, time.Minute, 100),
		Details: ratelimit.New(clock.Real{}, 10_000, time.Minute, 100),
		Actor: func(ctx context.Context) (qapp.Actor, bool) {
			v, ok := idhttp.SessionFrom(ctx)
			return qapp.Actor{UserID: v.UserID, OrganizationID: v.OrganizationID}, ok
		}})
	if err != nil {
		t.Fatal(err)
	}
	// a quote is won through the jobs module, which opens a job with it
	jobs, err := japp.NewService(japp.Deps{Store: jobStore, Transactions: jobStore, Quotes: jinfra.NewQuotes(quotes), Actors: jinfra.NewActors(identity),
		Attempts: jinfra.NewAttempts(eventlog.NewWriter(pool.Pool), s.clock), Clock: s.clock, IDs: infra.IDs{}, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	jobsHTTP, err := jhttp.New(jhttp.Options{Service: jobs, Auth: auth, Log: log, Writes: ratelimit.New(clock.Real{}, 10_000, time.Minute, 100),
		Details: ratelimit.New(clock.Real{}, 10_000, time.Minute, 100),
		Actor: func(ctx context.Context) (japp.Actor, bool) {
			v, ok := idhttp.SessionFrom(ctx)
			return japp.Actor{UserID: v.UserID, OrganizationID: v.OrganizationID}, ok
		}})
	if err != nil {
		t.Fatal(err)
	}
	scorecard, err := schttp.New(schttp.Options{Auth: auth, Log: log,
		Service: scapp.NewService(scinfra.NewHeaders(identity), scinfra.NewPipeline(quotes), s.clock, log),
		Viewer: func(ctx context.Context) (scapp.Viewer, bool) {
			v, ok := idhttp.SessionFrom(ctx)
			return scapp.Viewer{UserID: v.UserID, OrganizationID: v.OrganizationID}, ok
		}})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.New(pool, quotesHTTP.Routes, jobsHTTP.Routes, scorecard.Routes))
	t.Cleanup(srv.Close)
	s.url, s.seed = srv.URL, infra.NewPostgres(admin, infra.IDs{}, dg)
	return s
}

// tokens reads the test token.
type tokens struct{}

func (tokens) Authenticate(_ context.Context, token string) (app.SessionView, error) {
	id, org, ok := strings.Cut(token, "/")
	if !ok {
		return app.SessionView{}, app.ErrTokenInvalid
	}
	return app.SessionView{UserID: id, OrganizationID: org}, nil
}

func (s *stack) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.admin.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (s *stack) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.admin.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (s *stack) org(t *testing.T, name, zone string) string {
	t.Helper()
	id, err := s.seed.CreateOrganization(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	s.exec(t, `update organizations set timezone = nullif($2, '') where id = $1`, id, zone)
	return id
}

func (s *stack) user(t *testing.T, org, email string, role domain.Role) user {
	t.Helper()
	if err := s.seed.CreateUser(t.Context(), domain.User{OrganizationID: org, Email: email, Name: "Ad " + email, PasswordHash: "x", Role: role}); err != nil {
		t.Fatal(err)
	}
	u := user{org: org, email: email}
	if err := s.admin.QueryRow(t.Context(), `select id::text from users where email = $1`, email).Scan(&u.id); err != nil {
		t.Fatal(err)
	}
	return u
}

// newKey makes a fresh request key.
func (s *stack) newKey() string {
	s.keys++
	return fmt.Sprintf("10000000-0000-4000-8000-%012d", s.keys)
}

type answer struct {
	code int
	body string
}

func (a answer) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(a.body), v); err != nil {
		t.Fatalf("%v in %s", err, a.body)
	}
}

// request sends one request; it is safe to call from several goroutines.
func (s *stack) request(ctx context.Context, u user, method, path, key, body string, header map[string]string) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.url+path, strings.NewReader(body))
	if err != nil {
		return answer{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+u.id+"/"+u.org)
	req.Header.Set("Idempotency-Key", key)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	return answer{res.StatusCode, string(b)}, err
}

func (s *stack) send(t *testing.T, u user, method, path, key, body string) answer {
	t.Helper()
	a, err := s.request(t.Context(), u, method, path, key, body, nil)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (s *stack) get(t *testing.T, u user, path string) answer {
	t.Helper()
	return s.send(t, u, http.MethodGet, path, "", "")
}

const (
	customersPath = "/api/v1/customers"
	quotesPath    = "/api/v1/quotes"
	cardPath      = "/api/v1/scorecard"
)

// customer adds a customer and returns its id.
func (s *stack) customer(t *testing.T, u user, title string) string {
	t.Helper()
	a := s.send(t, u, http.MethodPost, customersPath, s.newKey(), `{"title":"`+title+`"}`)
	var out struct{ ID string }
	a.json(t, &out)
	if a.code != http.StatusCreated || out.ID == "" {
		t.Fatalf("customer %s: %d %s", title, a.code, a.body)
	}
	return out.ID
}

func quoteBody(customer, title string, lira int64, until string) string {
	return fmt.Sprintf(`{"customer_id":"%s","title":"%s","amount_kurus":%d,"valid_until":"%s"}`, customer, title, lira*100, until)
}

// open opens a quote and returns its number.
func (s *stack) open(t *testing.T, u user, customer, title string, lira int64, until string) string {
	t.Helper()
	a := s.send(t, u, http.MethodPost, quotesPath, s.newKey(), quoteBody(customer, title, lira, until))
	var out struct{ Number string }
	a.json(t, &out)
	if a.code != http.StatusCreated || out.Number == "" {
		t.Fatalf("quote %s: %d %s", title, a.code, a.body)
	}
	return out.Number
}

type list struct {
	OwnOnly bool  `json:"own_only"`
	MayOpen bool  `json:"may_open"`
	Total   int64 `json:"total_kurus"`
	Count   int
	Expiry  []struct {
		Group string
		Total int64 `json:"total_kurus"`
		Count int
	}
	HasClosed bool `json:"has_closed"`
	Quotes    []struct {
		ID, Number, Title, Customer, Status string
		Rev                                 int
		Amount                              int64  `json:"amount_kurus"`
		ValidUntil                          string `json:"valid_until"`
		DaysLeft                            int    `json:"days_left"`
		AgeDays                             int    `json:"age_days"`
	}
}

func (s *stack) list(t *testing.T, u user) list {
	t.Helper()
	a := s.get(t, u, quotesPath)
	if a.code != http.StatusOK {
		t.Fatalf("list: %d %s", a.code, a.body)
	}
	var l list
	a.json(t, &l)
	return l
}

func (l list) numbers() string {
	var out []string
	for _, q := range l.Quotes {
		out = append(out, q.Number)
	}
	return strings.Join(out, " ")
}

// openHero is the scorecard's open quotes as raw JSON.
func (s *stack) openHero(t *testing.T, u user) string {
	t.Helper()
	a := s.get(t, u, cardPath)
	var c struct{ Heroes map[string]json.RawMessage }
	a.json(t, &c)
	if a.code != http.StatusOK || c.Heroes == nil {
		t.Fatalf("scorecard: %d %s", a.code, a.body)
	}
	for _, k := range []string{"quarter_target", "month_net", "overdue"} {
		if string(c.Heroes[k]) != "null" {
			t.Errorf("%s has no data yet, got %s", k, c.Heroes[k])
		}
	}
	return string(c.Heroes["open_quotes"])
}

func hero(lira int64, count int) string {
	return fmt.Sprintf(`{"total_kurus":%d,"count":%d}`, lira*100, count)
}

func sqlState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// AC-1
func TestIntegrationCustomerCreate(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	owner, sales := s.user(t, org, "o@example.com", domain.RoleOwner), s.user(t, org, "s@example.com", domain.RoleSales)
	s.customer(t, owner, "Yalnız Unvan")
	full := `{"title":" Aras Kargo ","contact_name":"Ayşe Kaya","email":"ayse@aras.com","phone":"0212 000 00 00","tags":["lojistik"," İzmir "]}`
	if a := s.send(t, sales, http.MethodPost, customersPath, s.newKey(), full); a.code != http.StatusCreated {
		t.Fatalf("%d %s", a.code, a.body)
	}
	for _, u := range []user{owner, sales} {
		var out struct {
			Customers []struct {
				Title, ContactName, Email, Phone string
				Tags                             []string
			}
		}
		a := s.get(t, u, customersPath)
		a.json(t, &out)
		if len(out.Customers) != 2 || out.Customers[0].Title != "Aras Kargo" && out.Customers[1].Title != "Aras Kargo" {
			t.Fatalf("%s sees %s", u.email, a.body)
		}
		for _, want := range []string{`"contact_name":"Ayşe Kaya"`, `"email":"ayse@aras.com"`, `"phone":"0212 000 00 00"`, `"tags":["lojistik","İzmir"]`, `"tags":[]`} {
			if !strings.Contains(a.body, want) {
				t.Errorf("want %s in %s", want, a.body)
			}
		}
	}
}

// AC-2
func TestIntegrationDuplicateCustomerTitle(t *testing.T) {
	s := start(t)
	a, b := s.org(t, "Alfa", ""), s.org(t, "Beta", "")
	ua, ub := s.user(t, a, "a@example.com", domain.RoleOwner), s.user(t, b, "b@example.com", domain.RoleOwner)
	inB := s.customer(t, ub, "IŞIK Lojistik")
	first := s.customer(t, ua, "IŞIK Lojistik") // B's customer of the same title is no obstacle
	for _, title := range []string{"ışık lojistik", "  Işık   LOJİSTİK "} {
		res := s.send(t, ua, http.MethodPost, customersPath, s.newKey(), `{"title":"`+title+`"}`)
		if res.code != http.StatusConflict || !strings.Contains(res.body, "title-taken") || !strings.Contains(res.body, first) || !strings.Contains(res.body, `"title":"IŞIK Lojistik"`) {
			t.Errorf("%q: %d %s", title, res.code, res.body)
		}
		if strings.Contains(res.body, inB) {
			t.Errorf("B's customer shows in A's answer: %s", res.body)
		}
	}
	// two users add one new title at the same moment: one customer, and the other is shown it
	second := s.user(t, a, "a2@example.com", domain.RoleSales)
	codes := s.together(t, 8, func(i int) (answer, error) {
		return s.request(t.Context(), []user{ua, second}[i%2], http.MethodPost, customersPath, fmt.Sprintf("20000000-0000-4000-8000-%012d", i), `{"title":"Yeni"}`, nil)
	})
	created := 0
	for _, r := range codes {
		if r.code == http.StatusCreated {
			created++
		} else if r.code != http.StatusConflict || !strings.Contains(r.body, "title-taken") {
			t.Errorf("%d %s", r.code, r.body)
		}
	}
	if n := s.count(t, `select count(*) from customers where organization_id = $1`, a); created != 1 || n != 2 {
		t.Fatalf("%d created, %d customers in A", created, n)
	}
}

// together runs n requests at the same time.
func (s *stack) together(t *testing.T, n int, f func(int) (answer, error)) []answer {
	t.Helper()
	out, errs := make([]answer, n), make([]error, n)
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() { defer wg.Done(); <-gate; out[i], errs[i] = f(i) }()
	}
	close(gate)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	return out
}

// AC-3
func TestIntegrationQuoteOpen(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	for i, role := range []domain.Role{domain.RoleOwner, domain.RoleSales} {
		u := s.user(t, org, string(role)+"@example.com", role)
		number := s.open(t, u, s.customer(t, u, "Müşteri "+string(role)), "Depo "+string(role), 395_000, "2027-01-31")
		if want := fmt.Sprintf("TKF-2027-%03d", i+1); number != want {
			t.Errorf("number = %s, want %s", number, want)
		}
		q := s.list(t, u).Quotes[0]
		if q.Number != number || q.Status != "draft" || q.Rev != 0 {
			t.Errorf("the new quote is on top, a draft at R0: %+v", q)
		}
		if n := s.count(t, `select count(*) from quotes where responsible_id = $1 and created_by = $1`, u.id); n != 1 {
			t.Errorf("%s must be responsible for the quote", role)
		}
	}
}

// AC-3, I-2: a revision is never changed or removed. The owner can run the statements, so only the
// trigger can refuse it; the runtime role lacks the privilege already.
func TestIntegrationRevisionsAreAppendOnly(t *testing.T) {
	s := start(t)
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	s.open(t, u, s.customer(t, u, "Aras"), "Depo", 1, "2027-01-31")
	s.change(t, u, s.list(t, u).Quotes[0].ID, "send", "")
	for _, c := range []struct{ stmt, refusal string }{
		{`update quote_revisions set amount_kurus = 200`, "quote_revisions is append-only"},
		{`delete from quote_revisions`, "quote_revisions is append-only"},
		{`truncate quote_revisions`, "quote_revisions is append-only"},
		{`update quote_changes set note = 'x'`, "quote_changes is append-only"},
		{`delete from quote_changes`, "quote_changes is append-only"},
		{`truncate quote_changes`, "quote_changes is append-only"},
	} {
		stmt := c.stmt
		if _, err := s.admin.Exec(t.Context(), stmt); err == nil || !strings.Contains(err.Error(), c.refusal) {
			t.Errorf("owner, %q: %v", stmt, err)
		}
		err := tenant.WithTx(t.Context(), s.runtime, u.org, func(tx pgx.Tx) error { _, err := tx.Exec(t.Context(), stmt); return err })
		if sqlState(err) != "42501" {
			t.Errorf("runtime role, %q: %v", stmt, err)
		}
	}
	for _, stmt := range []string{`update quotes set title = 'x'`, `delete from quotes`, `update customers set title = 'x'`, `delete from customers`, `delete from quote_counters`} {
		err := tenant.WithTx(t.Context(), s.runtime, u.org, func(tx pgx.Tx) error { _, err := tx.Exec(t.Context(), stmt); return err })
		if sqlState(err) != "42501" {
			t.Errorf("nothing edits or deletes yet, %q: %v", stmt, err)
		}
	}
}

// AC-4
func TestIntegrationQuoteNumbers(t *testing.T) {
	s := start(t)
	ist := s.user(t, s.org(t, "Istanbul", "Europe/Istanbul"), "ist@example.com", domain.RoleOwner)
	ny := s.user(t, s.org(t, "New York", "America/New_York"), "ny@example.com", domain.RoleOwner)
	cIst, cNY := s.customer(t, ist, "Aras"), s.customer(t, ny, "Aras")

	// one instant, two years; and one counter per organization
	if got := s.open(t, ny, cNY, "a", 1, "2027-01-31"); got != "TKF-2026-001" {
		t.Errorf("New York is still in 2026: %s", got)
	}
	if got := s.open(t, ist, cIst, "a", 1, "2027-01-31"); got != "TKF-2027-001" {
		t.Errorf("Istanbul is in 2027 and starts at 001: %s", got)
	}
	s.clock.Advance(24 * time.Hour)
	if got := s.open(t, ny, cNY, "b", 1, "2027-01-31"); got != "TKF-2027-001" {
		t.Errorf("a new year starts at 001 again: %s", got)
	}

	// a refused opening spends no number
	if a := s.send(t, ist, http.MethodPost, quotesPath, s.newKey(), quoteBody(s.newKey(), "x", 1, "2027-01-31")); a.code != http.StatusNotFound {
		t.Fatalf("%d %s", a.code, a.body)
	}

	// twenty at once: 002 to 021, each once
	got := s.together(t, 20, func(i int) (answer, error) {
		return s.request(t.Context(), ist, http.MethodPost, quotesPath, fmt.Sprintf("30000000-0000-4000-8000-%012d", i), quoteBody(cIst, "eş zamanlı", 1, "2027-01-31"), nil)
	})
	var numbers, want []string
	for i, a := range got {
		var q struct{ Number string }
		a.json(t, &q)
		if a.code != http.StatusCreated {
			t.Errorf("%d %s", a.code, a.body)
		}
		numbers, want = append(numbers, q.Number), append(want, fmt.Sprintf("TKF-2027-%03d", i+2))
	}
	slices.Sort(numbers)
	if !slices.Equal(numbers, want) {
		t.Errorf("got %v, want %v", numbers, want)
	}

	// 999, then 1000, and 1000 is the newer one although it sorts lower as text
	s.exec(t, `update quote_counters set last_seq = 998 where organization_id = $1 and year = 2027`, ist.org)
	a, b := s.open(t, ist, cIst, "c", 1, "2027-01-31"), s.open(t, ist, cIst, "d", 1, "2027-01-31")
	if a != "TKF-2027-999" || b != "TKF-2027-1000" || !strings.HasPrefix(s.list(t, ist).numbers(), "TKF-2027-1000 TKF-2027-999 ") {
		t.Errorf("%s, %s, list %s", a, b, s.list(t, ist).numbers())
	}
}

// AC-5
func TestIntegrationInvalidInputStoresNothing(t *testing.T) {
	s := start(t)
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	c := s.customer(t, u, "Aras")
	for _, body := range []string{
		quoteBody("", "Depo", 1, "2027-01-31"), quoteBody(c, " ", 1, "2027-01-31"), quoteBody(c, strings.Repeat("x", 201), 1, "2027-01-31"),
		quoteBody(c, "Depo", 0, "2027-01-31"), quoteBody(c, "Depo", 1_000_000_000, "2027-01-31"),
		strings.Replace(quoteBody(c, "Depo", 1, "2027-01-31"), ":100,", ":39550,", 1),
		quoteBody(c, "Depo", 1, "2026-12-31"), quoteBody(c, "Depo", 1, "2029-01-02"), quoteBody(c, "Depo", 1, ""), quoteBody(c, `a\u0000`, 1, "2027-01-31"),
	} {
		if a := s.send(t, u, http.MethodPost, quotesPath, s.newKey(), body); a.code != http.StatusUnprocessableEntity {
			t.Errorf("%.90s: %d %s", body, a.code, a.body)
		}
	}
	for _, body := range []string{`{"title":""}`, `{"title":"B","email":"x"}`, `{"title":"B","phone":"` + strings.Repeat("1", 51) + `"}`, `{"title":"a\u0000b"}`} {
		if a := s.send(t, u, http.MethodPost, customersPath, s.newKey(), body); a.code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", body, a.code, a.body)
		}
	}
	if q, n := s.count(t, `select count(*) from quotes`), s.count(t, `select count(*) from customers`); q != 0 || n != 1 {
		t.Fatalf("nothing refused may be stored: %d quotes, %d customers", q, n)
	}
	// the limits themselves pass, in the database too
	s.open(t, u, c, "bugün", 1, "2027-01-01")
	s.open(t, u, c, "iki yıl", 999_999_999, "2029-01-01")
	s.customer(t, u, strings.Repeat("ﷺ", 200)) // eighteen times longer once folded
}

// AC-6
func TestIntegrationQuoteList(t *testing.T) {
	s := start(t)
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	if l := s.list(t, u); l.Count != 0 || l.Total != 0 || !l.MayOpen {
		t.Fatalf("empty: %+v", l)
	}
	aras, sun := s.customer(t, u, "Aras"), s.customer(t, u, "Güneş")
	s.open(t, u, aras, "Depo", 395_000, "2027-01-31")
	s.clock.Advance(48 * time.Hour)
	s.open(t, u, sun, "Panel", 1_460_000, "2027-01-13")
	l := s.list(t, u)
	if len(l.Quotes) != 2 || l.numbers() != "TKF-2027-002 TKF-2027-001" || l.Count != 2 || l.Total != 185_500_000 {
		t.Fatalf("%+v", l)
	}
	q := l.Quotes[1]
	if q.Title != "Depo" || q.Customer != "Aras" || q.Amount != 39_500_000 || q.Status != "draft" || q.Rev != 0 || q.ValidUntil != "2027-01-31" || q.DaysLeft != 28 || q.AgeDays != 2 {
		t.Errorf("%+v", q)
	}
	if l.Quotes[0].AgeDays != 0 || l.Quotes[0].Customer != "Güneş" {
		t.Errorf("%+v", l.Quotes[0])
	}
}

// AC-7
func TestIntegrationExpiredQuoteStaysInTotal(t *testing.T) {
	s := start(t)
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	s.open(t, u, s.customer(t, u, "Aras"), "Depo", 395_000, "2027-01-02")
	for _, want := range []int{1, 0, -1} {
		l := s.list(t, u)
		if len(l.Quotes) != 1 || l.Quotes[0].DaysLeft != want || l.Total != 39_500_000 || s.openHero(t, u) != hero(395_000, 1) {
			t.Errorf("want %d days left and the full total: %+v", want, l)
		}
		s.clock.Advance(24 * time.Hour)
	}
}

// AC-8: every cell of the matrix over HTTP. A refusal shows no data and stores nothing.
func TestIntegrationQuoteRoles(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	users := map[domain.Role]user{}
	for _, r := range domain.Roles {
		users[r] = s.user(t, org, string(r)+"@example.com", r)
	}
	owner, sales := users[domain.RoleOwner], users[domain.RoleSales]
	c := s.customer(t, owner, "Gizli Müşteri")
	s.open(t, owner, c, "Sahibin teklifi", 1_000, "2027-01-31")
	s.open(t, sales, c, "Satışın teklifi", 10, "2027-01-31")

	own := map[domain.Role]string{domain.RoleOwner: s.list(t, owner).Quotes[1].ID, domain.RoleSales: s.list(t, sales).Quotes[0].ID}
	own[domain.RoleFinance], own[domain.RoleViewer] = own[domain.RoleOwner], own[domain.RoleOwner]
	for role, want := range map[domain.Role][5]bool{ // read customers, add, read quotes, open, change one
		domain.RoleOwner: {true, true, true, true, true}, domain.RoleSales: {true, true, true, true, true},
		domain.RoleFinance: {true, false, true, false, false}, domain.RoleViewer: {},
	} {
		for i, a := range []answer{
			s.get(t, users[role], customersPath),
			s.send(t, users[role], http.MethodPost, customersPath, s.newKey(), `{"title":"Yeni `+string(role)+`"}`),
			s.get(t, users[role], quotesPath),
			s.send(t, users[role], http.MethodPost, quotesPath, s.newKey(), quoteBody(c, "Yeni", 1, "2027-01-31")),
			s.send(t, users[role], http.MethodPost, quotesPath+"/"+own[role]+"/send", s.newKey(), `{"version":0}`),
		} {
			if want[i] {
				if a.code/100 != 2 {
					t.Errorf("%s, request %d: %d %s", role, i, a.code, a.body)
				}
				continue
			}
			if a.code != http.StatusForbidden || strings.Contains(a.body, "Gizli") || strings.Contains(a.body, "teklifi") || strings.Contains(a.body, c) {
				t.Errorf("%s, request %d must be refused without data: %d %s", role, i, a.code, a.body)
			}
		}
	}
	if q, n := s.count(t, `select count(*) from quotes`), s.count(t, `select count(*) from customers`); q != 4 || n != 3 {
		t.Errorf("the refused requests stored something: %d quotes, %d customers", q, n)
	}

	for _, r := range []domain.Role{domain.RoleOwner, domain.RoleFinance} {
		if l := s.list(t, users[r]); l.Count != 4 || l.Total != 101_200 || l.OwnOnly || l.MayOpen != (r == domain.RoleOwner) {
			t.Errorf("%s sees all four: %+v", r, l)
		}
	}
	l := s.list(t, sales)
	if l.Count != 2 || l.Total != 1_100 || !l.OwnOnly || strings.Contains(s.get(t, sales, quotesPath).body, "Sahibin") {
		t.Errorf("sales sees its own two and their total: %+v", l)
	}
}

// AC-9: whatever A claims, it reaches nothing of B's, and B's customer answers as a missing one.
func TestIntegrationQuotesNeverCrossTenants(t *testing.T) {
	s := start(t)
	a, b := s.org(t, "Alfa", ""), s.org(t, "Beta", "")
	ua, ub := s.user(t, a, "a@example.com", domain.RoleOwner), s.user(t, b, "b@example.com", domain.RoleOwner)
	secret := s.customer(t, ub, "Betanın Müşterisi")
	for range 3 {
		s.open(t, ub, secret, "Betanın İşi", 777, "2027-01-31")
	}
	own := s.customer(t, ua, "Alfanın Müşterisi")

	claims := map[string]string{"X-Tenant-Id": b, "X-Organization-Id": b, "X-User-Id": ub.id}
	query := "?organization_id=" + b + "&tenant_id=" + b + "&responsible_id=" + ub.id
	for _, path := range []string{customersPath, quotesPath, cardPath} {
		plain := s.get(t, ua, path)
		got, err := s.request(t.Context(), ua, http.MethodGet, path+query, "", `{"organization_id":"`+b+`"}`, claims)
		if err != nil || got != plain || plain.code != http.StatusOK {
			t.Errorf("%s: a claim changed the answer: %+v, %v", path, got, err)
		}
		if strings.Contains(plain.body, "Beta") || strings.Contains(plain.body, secret) || strings.Contains(plain.body, "77700") {
			t.Errorf("%s: B shows in %s", path, plain.body)
		}
	}
	if got := s.openHero(t, ua); got != "null" {
		t.Errorf("A has no open quotes, whatever B has: %s", got)
	}

	missing := s.newKey()
	var answers []answer
	for _, id := range []string{secret, missing} {
		body := strings.TrimSuffix(quoteBody(id, "Deneme", 1, "2027-01-31"), "}") + `,"organization_id":"` + b + `"}`
		res, err := s.request(t.Context(), ua, http.MethodPost, quotesPath, s.newKey(), body, claims)
		if err != nil {
			t.Fatal(err)
		}
		answers = append(answers, res)
	}
	if answers[0] != answers[1] || answers[0].code != http.StatusNotFound {
		t.Errorf("foreign and missing must answer alike: %+v", answers)
	}
	for _, id := range []string{secret, missing} {
		if n := s.count(t, `select count(*) from event_log where kind = 'unknown_customer_ref' and subject = $1 and actor_id = $2 and tenant_id = $3`, id, ua.id, a); n != 1 {
			t.Errorf("the attempt on %s is recorded once, got %d", id, n)
		}
	}
	if n := s.count(t, `select count(*) from quotes where organization_id = $1`, a) + s.count(t, `select count(*) from quote_counters where organization_id = $1`, a); n != 0 {
		t.Errorf("a refused opening left %d rows", n)
	}
	// each organization counts for itself: B's three do not move A's first, nor A's B's fourth
	if got := s.open(t, ua, own, "Alfa işi", 1, "2027-01-31"); got != "TKF-2027-001" {
		t.Errorf("A's first is %s", got)
	}
	if got := s.open(t, ub, secret, "Betanın İşi", 1, "2027-01-31"); got != "TKF-2027-004" {
		t.Errorf("B's fourth is %s", got)
	}
}

// AC-9: row-level security alone, with no condition in the query, and the composite keys.
func TestIntegrationQuoteTablesAreTenantBound(t *testing.T) {
	s := start(t)
	a, b := s.org(t, "Alfa", ""), s.org(t, "Beta", "")
	ua, ub := s.user(t, a, "a@example.com", domain.RoleOwner), s.user(t, b, "b@example.com", domain.RoleOwner)
	ca, cb := s.customer(t, ua, "A müşterisi"), s.customer(t, ub, "B müşterisi")
	s.open(t, ua, ca, "a", 1, "2027-01-31")
	s.open(t, ub, cb, "b", 1, "2027-01-31")
	s.open(t, ub, cb, "b", 1, "2027-01-31")
	for _, u := range []user{ua, ub} { // each quote has one change
		for _, q := range s.list(t, u).Quotes {
			s.change(t, u, q.ID, "send", "")
		}
	}
	ctx := t.Context()
	for table, inB := range map[string]int{"customers": 1, "quotes": 2, "quote_revisions": 2, "quote_counters": 1, "quote_changes": 2} {
		var n int
		if err := s.runtime.QueryRow(ctx, `select count(*) from `+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s without a tenant: %d rows, %v", table, n, err)
		}
		for org, want := range map[string]int{a: 1, b: inB} {
			var total, own int
			err := tenant.WithTx(ctx, s.runtime, org, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `select count(*), count(*) filter (where organization_id = $1) from `+table, org).Scan(&total, &own)
			})
			if err != nil || total != want || own != want {
				t.Errorf("%s in %s: %d rows, %d its own, want %d; %v", table, org, total, own, want, err)
			}
		}
	}
	insertCustomer := `insert into customers (id, organization_id, title, title_key, contact_name, email, phone, tags, created_by, request_key, created_at)
		values (gen_random_uuid(), $1, 'x', sha256('x'), '', '', '', '{}', $2, gen_random_uuid(), now())`
	insertQuote := `insert into quotes (id, organization_id, customer_id, title, year, seq, status, responsible_id, created_by, request_key, created_at)
		values (gen_random_uuid(), $1, $2, 'x', 2027, 900, 'draft', $3, $4, gen_random_uuid(), now())`
	insertRevision := `insert into quote_revisions values ($1, $2, 1, 100, '2027-01-31', $3, now(), 'not')`
	insertChange := `insert into quote_changes (organization_id, quote_id, version, operation, from_status, to_status, rev, actor_id, request_key, created_at)
		values ($1, $2, 9, 'send', 'draft', 'sent', 0, $3, gen_random_uuid(), now())`
	quoteOf := func(org string) (id string) {
		if err := s.admin.QueryRow(ctx, `select id from quotes where organization_id = $1 limit 1`, org).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	qa, qb := quoteOf(a), quoteOf(b)
	// Each composite key has a case only that key can refuse, and is named: another refusal does not count.
	for name, c := range map[string]struct {
		sql              string
		args             []any
		want, constraint string
	}{
		"a row for B":           {insertQuote, []any{b, cb, ub.id, ub.id}, "42501", ""},
		"B's customer":          {insertQuote, []any{a, cb, ua.id, ua.id}, "23503", "quotes_customer_fk"},
		"B's user responsible":  {insertQuote, []any{a, ca, ub.id, ua.id}, "23503", "quotes_responsible_fk"},
		"a quote by B's user":   {insertQuote, []any{a, ca, ua.id, ub.id}, "23503", "quotes_created_by_fk"},
		"a customer by B's":     {insertCustomer, []any{a, ub.id}, "23503", "customers_created_by_fk"},
		"a revision of B's":     {insertRevision, []any{a, qb, ua.id}, "23503", "quote_revisions_quote_fk"},
		"a revision by B's":     {insertRevision, []any{a, qa, ub.id}, "23503", "quote_revisions_created_by_fk"},
		"B's counter":           {`insert into quote_counters values ($1, 2030, 1)`, []any{b}, "42501", ""},
		"a revision of B's own": {`insert into quote_revisions select $1, id, 1, 100, '2027-01-31', $2, now(), 'not' from quotes limit 1`, []any{b, ub.id}, "42501", ""},
		"a change for B":        {insertChange, []any{b, qb, ub.id}, "42501", ""},
		"a change of B's quote": {insertChange, []any{a, qb, ua.id}, "23503", "quote_changes_quote_fk"},
		"a change by B's user":  {insertChange, []any{a, qa, ub.id}, "23503", "quote_changes_actor_fk"},
	} {
		err := tenant.WithTx(ctx, s.runtime, a, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, c.sql, c.args...); return err })
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.Code != c.want || pe.ConstraintName != c.constraint {
			t.Errorf("inside A, %s: want %s %s, got %v", name, c.want, c.constraint, err)
		}
	}
	err := tenant.WithTx(ctx, s.runtime, a, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update quote_counters set last_seq = 500 where organization_id = $1`, b)
		if err == nil && tag.RowsAffected() != 0 {
			err = errors.New("A moved B's counter")
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
	err = tenant.WithTx(ctx, s.runtime, a, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update quotes set status = 'lost', version = version + 1 where id = $1`, qb)
		if err == nil && tag.RowsAffected() != 0 {
			err = errors.New("A changed B's quote")
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}

// AC-10
func TestIntegrationScorecardOpenQuotes(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	other := s.user(t, s.org(t, "Beta", ""), "b@example.com", domain.RoleOwner)
	s.open(t, other, s.customer(t, other, "X"), "x", 5_000, "2027-01-31")
	users := map[domain.Role]user{}
	for _, r := range domain.Roles {
		users[r] = s.user(t, org, string(r)+"@example.com", r)
		if got := s.openHero(t, users[r]); got != "null" {
			t.Errorf("%s: no open quotes is null, got %s", r, got)
		}
	}
	owner := users[domain.RoleOwner]
	c := s.customer(t, owner, "Aras")
	s.open(t, owner, c, "a", 395_000, "2027-01-31")
	s.open(t, users[domain.RoleSales], c, "b", 1_460_000, "2027-01-31")
	for r, u := range users {
		if got := s.openHero(t, u); got != hero(1_855_000, 2) {
			t.Errorf("%s sees the whole organization's total: %s", r, got)
		}
	}
	for i := range 2 { // beyond a billion lira
		s.open(t, owner, c, fmt.Sprint(i), 999_999_999, "2027-01-31")
	}
	if got := s.openHero(t, users[domain.RoleViewer]); got != hero(2_001_854_998, 4) {
		t.Errorf("a new quote is on the next scorecard: %s", got)
	}
}

// AC-13
func TestIntegrationRetryCreatesOneRecord(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	u, colleague := s.user(t, org, "u@example.com", domain.RoleSales), s.user(t, org, "c@example.com", domain.RoleSales)
	stranger := s.user(t, s.org(t, "Beta", ""), "b@example.com", domain.RoleOwner)

	// customers: the same request eight times at once is one customer, and nobody hears "title taken"
	key, body := s.newKey(), `{"title":"Aras","phone":"1"}`
	var id string
	created := 0
	for _, a := range s.together(t, 8, func(int) (answer, error) {
		return s.request(t.Context(), u, http.MethodPost, customersPath, key, body, nil)
	}) {
		var c struct{ ID string }
		a.json(t, &c)
		if a.code == http.StatusCreated {
			created++
		} else if a.code != http.StatusOK {
			t.Errorf("a repeat is a success: %d %s", a.code, a.body)
		}
		if id == "" {
			id = c.ID
		}
		if c.ID != id {
			t.Errorf("every answer names the one customer: %s and %s", id, c.ID)
		}
	}
	if created != 1 {
		t.Errorf("%d answers say created", created)
	}
	if a := s.send(t, u, http.MethodPost, customersPath, key, `{"title":"Aras","phone":"2"}`); a.code != http.StatusConflict || !strings.Contains(a.body, "already-saved") || !strings.Contains(a.body, id) {
		t.Errorf("a changed retry: %d %s", a.code, a.body)
	}

	// quotes: the same, and the number after them is the next one
	key, body = s.newKey(), quoteBody(id, "Depo", 395_000, "2027-01-31")
	for _, a := range s.together(t, 8, func(int) (answer, error) {
		return s.request(t.Context(), u, http.MethodPost, quotesPath, key, body, nil)
	}) {
		if a.code/100 != 2 || !strings.Contains(a.body, "TKF-2027-001") {
			t.Errorf("%d %s", a.code, a.body)
		}
	}
	if a := s.send(t, u, http.MethodPost, quotesPath, key, quoteBody(id, "Depo", 400_000, "2027-01-31")); a.code != http.StatusConflict || !strings.Contains(a.body, `"number":"TKF-2027-001"`) {
		t.Errorf("a changed retry: %d %s", a.code, a.body)
	}
	if l := s.list(t, u); l.Count != 1 || l.Total != 39_500_000 {
		t.Errorf("one quote with its first amount: %+v", l)
	}
	if n := s.count(t, `select count(*) from event_log where kind = 'quote_opened'`); n != 1 {
		t.Errorf("one opening event, got %d", n)
	}

	// a key belongs to one user of one organization
	if a := s.send(t, colleague, http.MethodPost, quotesPath, key, quoteBody(id, "Başka", 1, "2027-01-31")); a.code != http.StatusCreated || !strings.Contains(a.body, "TKF-2027-002") {
		t.Errorf("a colleague's request with the same key is its own, with the next number: %d %s", a.code, a.body)
	}
	if a := s.send(t, stranger, http.MethodPost, customersPath, key, `{"title":"Aras"}`); a.code != http.StatusCreated || strings.Contains(a.body, id) {
		t.Errorf("another organization's: %d %s", a.code, a.body)
	}

	// the role is judged before the key: a demoted user does not get the old record back
	s.exec(t, `update users set role = 'viewer' where id = $1`, u.id)
	if a := s.send(t, u, http.MethodPost, quotesPath, key, body); a.code != http.StatusForbidden || strings.Contains(a.body, "TKF") {
		t.Errorf("demoted: %d %s", a.code, a.body)
	}
	if a := s.send(t, colleague, http.MethodPost, quotesPath, "", body); a.code != http.StatusBadRequest {
		t.Errorf("no key: %d %s", a.code, a.body)
	}
}

// AC-14
func TestIntegrationQuoteOpenedEvent(t *testing.T) {
	s := start(t)
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	c := s.customer(t, u, "Aras")
	number := s.open(t, u, c, "Depo", 395_000, "2027-01-31")
	var actor, org, subject string
	var at time.Time
	if err := s.admin.QueryRow(t.Context(), `select actor_id::text, tenant_id::text, subject, occurred_at from event_log where kind = 'quote_opened'`).Scan(&actor, &org, &subject, &at); err != nil {
		t.Fatal(err)
	}
	if actor != u.id || org != u.org || subject != number || !at.Equal(newYear) {
		t.Errorf("who, where, which, when: %s %s %s %s", actor, org, subject, at)
	}
	// no event, no quote: the event is part of the opening
	s.exec(t, `revoke insert on event_log from scorecard_app`)
	if a := s.send(t, u, http.MethodPost, quotesPath, s.newKey(), quoteBody(c, "Olaysız", 1, "2027-01-31")); a.code != http.StatusInternalServerError {
		t.Errorf("%d %s", a.code, a.body)
	}
	s.exec(t, `grant insert on event_log to scorecard_app`)
	if l := s.list(t, u); l.Count != 1 {
		t.Errorf("a quote without its event stayed: %+v", l)
	}
	if got := s.open(t, u, c, "Sonraki", 1, "2027-01-31"); got != "TKF-2027-002" {
		t.Errorf("the undone opening spent a number: next is %s", got)
	}
}

// AC-14: neither the log nor the event log holds contact details or amounts, on failures either.
func TestIntegrationQuoteLogsHoldNoPersonalData(t *testing.T) {
	s := start(t)
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(s.logs, nil))) // the request log line
	t.Cleanup(func() { slog.SetDefault(old) })
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	card := `{"title":"Gizli Unvan","contact_name":"Zeynep Gizli","email":"zeynep@gizli.com","phone":"0555 123 45 67","tags":["gizlietiket"]}`
	send := func(want int) {
		t.Helper()
		if a := s.send(t, u, http.MethodPost, customersPath, s.newKey(), card); a.code != want {
			t.Fatalf("customer: want %d, got %d %s", want, a.code, a.body)
		}
		if a := s.send(t, u, http.MethodPost, quotesPath, s.newKey(), quoteBody(s.newKey(), "Gizli Başlık", 7_654_321, "2027-01-31")); a.code/100 == 2 {
			t.Fatalf("quote: %d", a.code)
		}
	}
	send(http.StatusCreated)
	send(http.StatusConflict)
	c := s.customer(t, u, "Başka")
	s.open(t, u, c, "Gizli Başlık", 7_654_321, "2027-01-31")
	// a failure while the quote is being written, with its title and amount at hand
	s.exec(t, `revoke insert on quote_revisions from scorecard_app`)
	if a := s.send(t, u, http.MethodPost, quotesPath, s.newKey(), quoteBody(c, "Gizli Başlık", 7_654_321, "2027-01-31")); a.code != http.StatusInternalServerError {
		t.Fatalf("quote: %d %s", a.code, a.body)
	}
	if logs := s.logs.String(); !strings.Contains(logs, "quotes: revision") {
		t.Fatalf("the failed write was not captured: %s", logs)
	}
	s.exec(t, `revoke select, insert on customers from scorecard_app`)
	send(http.StatusInternalServerError)

	logs := s.logs.String()
	// the canary: the capture works, for failures and for requests
	if !strings.Contains(logs, "quotes request failed") || !strings.Contains(logs, "tenant_id="+u.org) || !strings.Contains(logs, "POST /api/v1/quotes") {
		t.Fatalf("the log was not captured: %s", logs)
	}
	var events string
	if err := s.admin.QueryRow(t.Context(), `select coalesce(string_agg(e::text, ' '), '') from event_log e`).Scan(&events); err != nil || !strings.Contains(events, "quote_opened") {
		t.Fatalf("events: %s, %v", events, err)
	}
	// The phone is looked for with its spaces: four bare digits turn up in random ids by chance.
	for _, secret := range []string{"Gizli", "zeynep", "0555 123", "123 45 67", "gizlietiket", "7654321", "7.654.321", "765432100"} {
		if strings.Contains(logs, secret) || strings.Contains(events, secret) {
			t.Errorf("%q was logged", secret)
		}
	}
}

// AC-16
func TestIntegrationExpiryBreakdownForSales(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	owner, sales := s.user(t, org, "o@example.com", domain.RoleOwner), s.user(t, org, "s@example.com", domain.RoleSales)
	c := s.customer(t, owner, "Aras")
	s.open(t, sales, c, "dün bitti", 1, "2027-01-01")
	s.clock.Advance(24 * time.Hour) // 2 January
	for i, until := range []string{"2027-01-02", "2027-01-09", "2027-01-10", "2027-01-16", "2027-01-17"} {
		s.open(t, sales, c, "s", 10*int64(i+1), until)
	}
	s.open(t, owner, c, "sahibin", 5_000, "2027-01-03")
	want := func(u user, groups ...string) {
		t.Helper()
		l := s.list(t, u)
		var got []string
		var sum int64
		for _, g := range l.Expiry {
			got = append(got, fmt.Sprintf("%s:%d:%d", g.Group, g.Total/100, g.Count))
			sum += g.Total
		}
		if !slices.Equal(got, groups) || sum != l.Total {
			t.Errorf("%s: %v (sum %d, total %d), want %v", u.email, got, sum, l.Total, groups)
		}
	}
	want(sales, "expired:1:1", "within_7:30:2", "from_8_to_14:70:2", "from_15:50:1")
	want(owner, "expired:1:1", "within_7:5030:3", "from_8_to_14:70:2", "from_15:50:1")
}
