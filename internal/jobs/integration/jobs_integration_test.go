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

// stack serves identity, quotes, jobs and the scorecard as the runtime role. A user signs in with the
// bearer token "<user id>/<organization id>": who a session belongs to is identity's own tests'
// matter; the role still comes from the user's record through the production adapter.
type stack struct {
	url     string
	clock   *clock.Fake // of quotes, jobs and the scorecard
	admin   *pgxpool.Pool
	runtime *pgxpool.Pool
	seed    *infra.Postgres
	logs    *syncBuffer
	keys    int
}

type user struct{ id, org, email string }

// options differ from the usual stack in one thing each.
type options struct {
	conns   int // the size of the pool; 0 for the default
	limited int // the writes and the details one user may ask for in a minute; 0 for no limit in reach
}

func start(t *testing.T) *stack { t.Helper(); return startWith(t, options{}) }

func startWith(t *testing.T, o options) *stack {
	t.Helper()
	ctx := t.Context()
	inst := pg.Start(t)
	admin := inst.AdminPool(t)
	if err := migrate.Up(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	url := inst.URL
	if o.conns > 0 {
		sep := "?"
		if strings.Contains(url, sep) {
			sep = "&"
		}
		url += fmt.Sprintf("%spool_max_conns=%d", sep, o.conns)
	}
	perMinute := 10_000
	if o.limited > 0 {
		perMinute = o.limited
	}
	pool, err := db.Open(ctx, url)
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
	jobsHTTP, err := jhttp.New(jhttp.Options{Service: jobs, Auth: auth, Log: log, Writes: ratelimit.New(clock.Real{}, perMinute, time.Minute, 100),
		Details: ratelimit.New(clock.Real{}, perMinute, time.Minute, 100),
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
	jobsPath      = "/api/v1/jobs"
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

// quote opens a quote and returns its id.
func (s *stack) quote(t *testing.T, u user, customer, title string, lira int64) string {
	t.Helper()
	a := s.send(t, u, http.MethodPost, quotesPath, s.newKey(), quoteBody(customer, title, lira, "2027-12-31"))
	var out struct{ ID string }
	a.json(t, &out)
	if a.code != http.StatusCreated || out.ID == "" {
		t.Fatalf("quote %s: %d %s", title, a.code, a.body)
	}
	return out.ID
}

func acme(t *testing.T) (*stack, user, string) {
	t.Helper()
	s := start(t)
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	return s, u, s.customer(t, u, "Aras")
}

type ref struct{ ID, Number string }

// done is what every command on a job answers.
type done struct{ Job, Quote *ref }

type quoteDetail struct {
	Number, Status string
	Version, Rev   int
	Amount         int64 `json:"amount_kurus"`
	Undone         *struct{ On, By, Reason string }
	Job            *struct {
		ID, Number string
		Version    int
	}
	Actions struct {
		OpenJob bool `json:"open_job"`
		UndoWin bool `json:"undo_win"`
	}
}

type line struct {
	Month  string
	Amount int64 `json:"amount_kurus"`
}

type jobDetail struct {
	ID, Number, Title, Customer, Status string
	Version                             int
	Amount                              int64 `json:"amount_kurus"`
	Quote                               *struct {
		ID, Number string
		Rev        int
	}
	Plan struct {
		Template string
		Lines    []line
	}
	OpenedBy  string `json:"opened_by"`
	OpenedOn  string `json:"opened_on"`
	Cancelled *struct{ On, By, Reason string }
	Actions   struct {
		ChangePlan bool `json:"change_plan"`
		Cancel     bool
	}
}

type jobList struct {
	OwnOnly bool   `json:"own_only"`
	MayOpen bool   `json:"may_open"`
	Today   string `json:"today"`
	View    string
	Total   int64 `json:"total_kurus"`
	Months  []struct {
		Month string
		Total int64 `json:"total_kurus"`
	}
	Jobs []struct {
		ID, Number, Title, Customer string
		Amount                      int64  `json:"amount_kurus"`
		First                       string `json:"first_month"`
		Last                        string `json:"last_month"`
		Lines                       int
		Quote                       *ref
	}
}

func read[T any](t *testing.T, s *stack, u user, path string) T {
	t.Helper()
	a := s.get(t, u, path)
	if a.code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, a.code, a.body)
	}
	var v T
	a.json(t, &v)
	return v
}

func (s *stack) quoteOf(t *testing.T, u user, id string) quoteDetail {
	t.Helper()
	return read[quoteDetail](t, s, u, quotesPath+"/"+id)
}

func (s *stack) job(t *testing.T, u user, id string) jobDetail {
	t.Helper()
	return read[jobDetail](t, s, u, jobsPath+"/"+id)
}

func (s *stack) jobs(t *testing.T, u user, view string) jobList {
	t.Helper()
	return read[jobList](t, s, u, jobsPath+"?view="+view)
}

func (l jobList) numbers() string {
	var out []string
	for _, j := range l.Jobs {
		out = append(out, j.Number)
	}
	return strings.Join(out, " ")
}

// months writes the totals of the chart in lira.
func (l jobList) months() string {
	var out []string
	for _, m := range l.Months {
		out = append(out, fmt.Sprintf("%s:%d", m.Month, m.Total/100))
	}
	return strings.Join(out, " ")
}

// lines writes a plan in lira.
func (d jobDetail) lines() string {
	var out []string
	for _, l := range d.Plan.Lines {
		out = append(out, fmt.Sprintf("%s:%d", l.Month, l.Amount/100))
	}
	return strings.Join(out, " ")
}

// Plans as the bodies carry them.
const single = `"plan":{"template":"single","start":"2027-01"}`

func installments(start string, count int) string {
	return fmt.Sprintf(`"plan":{"template":"installments","start":"%s","count":%d}`, start, count)
}

func monthly(start, end string) string {
	return fmt.Sprintf(`"plan":{"template":"monthly","start":"%s","end":"%s"}`, start, end)
}

// manual takes lines as "2027-01:500", in lira.
func manual(lines ...string) string {
	var out []string
	for _, l := range lines {
		month, lira, _ := strings.Cut(l, ":")
		out = append(out, fmt.Sprintf(`{"month":"%s","amount_kurus":%s00}`, month, lira))
	}
	return `"plan":{"template":"manual","lines":[` + strings.Join(out, ",") + `]}`
}

func directBody(customer, title string, lira int64, plan string) string {
	return fmt.Sprintf(`{"customer_id":"%s","title":"%s","amount_kurus":%d,%s}`, customer, title, lira*100, plan)
}

func body(version int, fields string) string {
	if fields != "" {
		fields = "," + fields
	}
	return fmt.Sprintf(`{"version":%d%s}`, version, fields)
}

// do sends a command and expects it to be stored.
func (s *stack) do(t *testing.T, u user, path, body string) done {
	t.Helper()
	a := s.send(t, u, http.MethodPost, path, s.newKey(), body)
	if a.code/100 != 2 {
		t.Fatalf("%s: %d %s", path, a.code, a.body)
	}
	var d done
	if strings.HasPrefix(path, jobsPath) || !strings.HasSuffix(path, "/send") && !strings.HasSuffix(path, "/close") {
		a.json(t, &d)
	}
	return d
}

// refused sends a command and expects the refusal.
func (s *stack) refused(t *testing.T, u user, path, body string, code int, text string) {
	t.Helper()
	if a := s.send(t, u, http.MethodPost, path, s.newKey(), body); a.code != code || !strings.Contains(a.body, text) {
		t.Errorf("%s %.120s: want %d %s, got %d %s", path, body, code, text, a.code, a.body)
	}
}

// direct opens a job without a quote and returns its id.
func (s *stack) direct(t *testing.T, u user, customer, title string, lira int64, plan string) string {
	t.Helper()
	return s.do(t, u, jobsPath, directBody(customer, title, lira, plan)).Job.ID
}

// sent opens a quote and marks it sent.
func (s *stack) sent(t *testing.T, u user, customer, title string, lira int64) string {
	t.Helper()
	id := s.quote(t, u, customer, title, lira)
	s.do(t, u, quotesPath+"/"+id+"/send", body(0, ""))
	return id
}

// won brings a new quote to won and returns its id and its job's.
func (s *stack) won(t *testing.T, u user, customer, title string, lira int64, plan string) (quote, job string) {
	t.Helper()
	quote = s.sent(t, u, customer, title, lira)
	return quote, s.do(t, u, quotesPath+"/"+quote+"/win", body(1, plan)).Job.ID
}

// wonBefore makes a sent quote one that was won before wins opened jobs.
func (s *stack) wonBefore(t *testing.T, u user, quote string) {
	t.Helper()
	tx, err := s.admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), `insert into quote_changes (organization_id, quote_id, version, operation, from_status, to_status, rev, actor_id, request_key, created_at)
		select organization_id, id, version + 1, 'won', status, 'won', (select max(rev) from quote_revisions where quote_id = q.id), $2, gen_random_uuid(), $3 from quotes q where id = $1`,
		quote, u.id, s.clock.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `update quotes set status = 'won', version = version + 1 where id = $1`, quote); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// everything is all that a refused command must leave as it was, the numbers given included. Only the
// record of an attempt on what the user does not see is left out: it is meant to stay.
func (s *stack) everything(t *testing.T) string {
	t.Helper()
	var out strings.Builder
	for _, table := range []string{"quotes", "quote_changes", "quote_revisions", "customers", "jobs", "job_plans", "revenue_lines", "job_changes", "job_counters", "event_log"} {
		var rows string
		if err := s.admin.QueryRow(t.Context(), `select coalesce(string_agg(x::text, E'\n' order by x::text), '') from `+table+` x where x::text !~ 'unknown_[a-z]+_ref'`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		out.WriteString(table + ":\n" + rows + "\n")
	}
	return out.String()
}

func (s *stack) unchanged(t *testing.T, before, what string) {
	t.Helper()
	if now := s.everything(t); now != before {
		t.Errorf("%s changed something:\n%s\n--- was\n%s", what, now, before)
	}
}

func (s *stack) events(t *testing.T, where string, args ...any) []string {
	t.Helper()
	rows, err := s.admin.Query(t.Context(), `select kind || ' ' || subject from event_log where `+where+` order by id`, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sqlState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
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

// AC-1
func TestIntegrationWinOpensJob(t *testing.T) {
	s, u, c := acme(t)
	s.direct(t, u, c, "Önceki", 1, single)
	q := s.quote(t, u, c, "Depo Otomasyonu", 360_000)
	s.do(t, u, quotesPath+"/"+q+"/send", body(0, ""))
	s.do(t, u, quotesPath+"/"+q+"/revisions", body(1, `"amount_kurus":34000000,"valid_until":"2027-12-31","note":"indirim"`))
	s.do(t, u, quotesPath+"/"+q+"/send", body(2, ""))
	win := func() answer {
		return s.send(t, u, http.MethodPost, quotesPath+"/"+q+"/win", s.newKey(), body(3, installments("2027-02", 3)+`,"note":"sözlü onay"`))
	}

	// the quote is stored and the job is not, or the other way round: neither stays
	before := s.everything(t)
	for _, table := range []string{"jobs", "job_plans", "revenue_lines", "quote_changes", "event_log"} {
		s.exec(t, `revoke insert on `+table+` from scorecard_app`)
		if table == "revenue_lines" { // granted by column
			s.exec(t, `revoke insert (organization_id, job_id, plan_no, line_no, month, amount_kurus) on revenue_lines from scorecard_app`)
		}
		if a := win(); a.code != http.StatusInternalServerError {
			t.Errorf("without %s: %d %s", table, a.code, a.body)
		}
		s.unchanged(t, before, "a win that could not write "+table)
		if table == "revenue_lines" {
			s.exec(t, `grant insert (organization_id, job_id, plan_no, line_no, month, amount_kurus) on revenue_lines to scorecard_app`)
			continue
		}
		s.exec(t, `grant insert on `+table+` to scorecard_app`)
	}

	a := win()
	var got done
	a.json(t, &got)
	if a.code != http.StatusOK || got.Job == nil || got.Job.Number != "İŞ-002" || got.Quote == nil || got.Quote.Number != "TKF-2027-001" || got.Quote.ID != q {
		t.Fatalf("%d %s", a.code, a.body)
	}
	j := s.job(t, u, got.Job.ID)
	if j.Number != "İŞ-002" || j.Title != "Depo Otomasyonu" || j.Customer != "Aras" || j.Amount != 34_000_000 || j.Status != "active" || j.Version != 0 ||
		j.Quote == nil || j.Quote.ID != q || j.Quote.Number != "TKF-2027-001" || j.Quote.Rev != 1 || j.Plan.Template != "installments" ||
		j.lines() != "2027-02:113334 2027-03:113333 2027-04:113333" || j.OpenedBy != "Ad o@example.com" || j.OpenedOn != "2027-01-01" || j.Cancelled != nil {
		t.Errorf("%+v", j)
	}
	if d := s.quoteOf(t, u, q); d.Status != "won" || d.Version != 4 || d.Job == nil || d.Job.ID != j.ID || d.Job.Number != "İŞ-002" || d.Job.Version != 0 || d.Actions.OpenJob {
		t.Errorf("%+v", d)
	}
}

// AC-2
func TestIntegrationWinNeedsAPlan(t *testing.T) {
	s, u, c := acme(t)
	q := s.sent(t, u, c, "Depo", 10)
	path := quotesPath + "/" + q
	before := s.everything(t)
	s.refused(t, u, path+"/close", body(1, `"outcome":"won"`), http.StatusUnprocessableEntity, `{"field":"plan","code":"required"}`)
	for plan, want := range map[string]string{
		`"plan":{}`: `{"field":"plan.template","code":"required"}`, `"plan":null`: `{"field":"plan.template","code":"required"}`,
		`"note":""`: `{"field":"plan.template","code":"required"}`, `"plan":{"template":"weekly"}`: `{"field":"plan.template","code":"invalid"}`,
		installments("2027-01", 1): `{"field":"plan.count","code":"out_of_range"}`, manual("2027-01:9"): `{"field":"plan.lines","code":"below_total"}`,
		single + `,"reason":"price"`: `"field":"reason"`, single + `,"note":"` + strings.Repeat("ş", 501) + `"`: `"field":"note"`,
	} {
		s.refused(t, u, path+"/win", body(1, plan), http.StatusUnprocessableEntity, want)
	}
	s.refused(t, u, path+"/win", `{`+single+`}`, http.StatusBadRequest, "version")
	s.unchanged(t, before, "a win without a good plan")

	other := s.sent(t, u, c, "Panel", 10)
	s.do(t, u, path+"/close", body(1, `"outcome":"lost","reason":"price"`))
	s.do(t, u, quotesPath+"/"+other+"/close", body(1, `"outcome":"abandoned"`))
	if n := s.count(t, `select count(*) from jobs`); n != 0 {
		t.Errorf("%d jobs of a lost and an abandoned quote", n)
	}
}

// AC-4
func TestIntegrationOpenJobForWonQuote(t *testing.T) {
	s, u, c := acme(t)
	q := s.sent(t, u, c, "Depo", 360)
	path := quotesPath + "/" + q
	s.refused(t, u, path+"/job", body(1, single), http.StatusConflict, "transition-not-allowed")
	s.do(t, u, path+"/revisions", body(1, `"amount_kurus":34000,"valid_until":"2027-12-31","note":"indirim"`))
	s.do(t, u, path+"/send", body(2, ""))
	s.wonBefore(t, u, q)
	if d := s.quoteOf(t, u, q); d.Status != "won" || d.Job != nil || !d.Actions.OpenJob || s.count(t, `select count(*) from jobs`) != 0 {
		t.Fatalf("no job opens by itself: %+v", d)
	}
	before := s.everything(t)
	s.refused(t, u, path+"/job", body(4, installments("2027-01", 61)), http.StatusUnprocessableEntity, "plan.count")
	s.refused(t, u, path+"/job", body(3, single), http.StatusConflict, "quote-changed")
	s.unchanged(t, before, "a refused opening")

	got := s.do(t, u, path+"/job", body(4, single))
	if j := s.job(t, u, got.Job.ID); got.Job.Number != "İŞ-001" || got.Quote.Number != "TKF-2027-001" || j.Amount != 34_000 || j.Quote.Rev != 1 || j.lines() != "2027-01:340" {
		t.Errorf("%+v %+v", got, j)
	}
	if d := s.quoteOf(t, u, q); d.Job == nil || d.Actions.OpenJob || d.Version != 4 {
		t.Errorf("%+v", d)
	}
	before = s.everything(t)
	s.refused(t, u, path+"/job", body(4, single), http.StatusConflict, "quote-changed")
	s.unchanged(t, before, "a second job")
	// the database allows one active job too, whoever inserts
	_, err := s.admin.Exec(t.Context(), `insert into jobs select gen_random_uuid(), organization_id, 77, customer_id, title, quote_id, quote_rev, responsible_id, amount_kurus,
		status, plan_no, version, created_by, gen_random_uuid(), created_at from jobs`)
	if sqlState(err) != "23505" {
		t.Errorf("%v", err)
	}
}

// AC-5, AC-6, AC-8
func TestIntegrationDirectJob(t *testing.T) {
	s, u, c := acme(t)
	for _, good := range []struct {
		body, lines string
		lira        int64
	}{
		{directBody(c, "Tek", 100_000, single), "2027-01:100000", 100_000},
		{directBody(c, "Taksit", 100_000, installments("2027-01", 3)), "2027-01:33334 2027-02:33333 2027-03:33333", 100_000},
		{directBody(c, "Beş", 5, installments("2027-01", 3)), "2027-01:2 2027-02:2 2027-03:1", 5},
		{directBody(c, "Elle", 100, manual("2027-06:30", "2027-01:70")), "2027-01:70 2027-06:30", 100},
		{`{"customer_id":"` + c + `","title":"Bakım","monthly_amount_kurus":1500000,` + monthly("2026-11", "2027-02") + `}`,
			"2026-11:15000 2026-12:15000 2027-01:15000 2027-02:15000", 60_000},
		{directBody(c, "  En   çok ", 999_999_999, single), "2027-01:999999999", 999_999_999},
	} {
		a := s.send(t, u, http.MethodPost, jobsPath, s.newKey(), good.body)
		var got done
		a.json(t, &got)
		if a.code != http.StatusCreated || got.Job == nil || got.Quote != nil {
			t.Fatalf("%s: %d %s", good.body, a.code, a.body)
		}
		if j := s.job(t, u, got.Job.ID); j.lines() != good.lines || j.Amount != good.lira*100 || j.Quote != nil || j.Customer != "Aras" || strings.HasPrefix(j.Title, " ") {
			t.Errorf("%s: %+v", good.body, j)
		}
	}
	before := s.everything(t)
	for bad, want := range map[string]string{
		directBody("", "Depo", 1, single): `{"field":"customer_id","code":"required"}`, directBody(c, " ", 1, single): `{"field":"title","code":"required"}`,
		directBody(c, "Depo", 0, single): `"field":"amount_kurus"`, directBody(c, "Depo", 1_000_000_000, single): `{"field":"amount_kurus","code":"out_of_range"}`,
		strings.Replace(directBody(c, "Depo", 1, single), ":100,", ":150,", 1):                                            `{"field":"amount_kurus","code":"invalid"}`,
		`{"customer_id":"` + c + `","title":"x","monthly_amount_kurus":9000000000,` + monthly("2027-01", "2027-12") + `}`: `"field":"monthly_amount_kurus"`,
		directBody(c, strings.Repeat("x", 201), 1, single):                                                                `"field":"title"`, directBody(c, "Depo", 2, installments("2027-01", 3)): "too_many_months",
	} {
		s.refused(t, u, jobsPath, bad, http.StatusUnprocessableEntity, want)
	}
	s.refused(t, u, jobsPath, directBody(s.newKey(), "Depo", 1, single), http.StatusNotFound, "not-found")
	s.unchanged(t, before, "a refused job")
}

// AC-7: the database adds the lines up itself, whoever writes them.
func TestIntegrationPlanMustAddUp(t *testing.T) {
	s, u, c := acme(t)
	insert := func(lines ...int64) error {
		return tenant.WithTx(t.Context(), s.runtime, u.org, func(tx pgx.Tx) error {
			var id string
			if err := tx.QueryRow(t.Context(), `insert into jobs (id, organization_id, seq, customer_id, title, amount_kurus, created_by, request_key, created_at)
				values (gen_random_uuid(), $1, (select coalesce(max(seq), 0) + 1 from jobs), $2, 'x', 10000, $3, gen_random_uuid(), now()) returning id`, u.org, c, u.id).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.Exec(t.Context(), `insert into job_plans values ($1, $2, 1, 'manual')`, u.org, id); err != nil {
				return err
			}
			for i, kurus := range lines {
				if _, err := tx.Exec(t.Context(), `insert into revenue_lines (organization_id, job_id, plan_no, line_no, month, amount_kurus) values ($1, $2, 1, $3, '2027-01-01', $4)`, u.org, id, i+1, kurus); err != nil {
					return err
				}
			}
			return nil
		})
	}
	for name, lines := range map[string][]int64{"one lira short": {5_000, 4_900}, "one lira over": {5_000, 5_100}, "no line": nil} {
		if err := insert(lines...); sqlState(err) != "23514" || !strings.Contains(err.Error(), "add up to the contract amount") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := s.count(t, `select count(*) from jobs`); n != 0 {
		t.Fatalf("%d jobs stayed", n)
	}
	if err := insert(5_000, 5_000); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{`update revenue_lines set amount_kurus = 5100 where line_no = 1`, `delete from revenue_lines where line_no = 1`} {
		if _, err := s.admin.Exec(t.Context(), stmt); sqlState(err) != "23514" {
			t.Errorf("the owner, %s: %v", stmt, err)
		}
	}
	// a line moved to another plan would leave its old plan short, with the new one adding up
	if err := insert(5_000, 5_000); err != nil {
		t.Fatal(err)
	}
	err := tenant.WithTx(t.Context(), s.admin, u.org, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `update revenue_lines set amount_kurus = 100 where line_no = 2 and job_id = (select id from jobs where seq = 2)`); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), `update revenue_lines set job_id = (select id from jobs where seq = 2), line_no = 3, amount_kurus = 4900
			where line_no = 2 and job_id = (select id from jobs where seq = 1)`)
		return err
	})
	if sqlState(err) != "23514" || !strings.Contains(err.Error(), "stays in its plan") {
		t.Errorf("the owner, a moved line: %v", err)
	}
	if _, err := s.admin.Exec(t.Context(), `truncate revenue_lines`); err == nil || !strings.Contains(err.Error(), "revenue_lines cannot be truncated") {
		t.Errorf("the owner, truncate: %v", err)
	}
	// a temporary table of the same name does not stand in for the real one
	err = tenant.WithTx(t.Context(), s.runtime, u.org, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `create temp table revenue_lines on commit drop as select * from public.revenue_lines`); err != nil {
			t.Fatal(err)
		}
		_, err := tx.Exec(t.Context(), `insert into public.revenue_lines (organization_id, job_id, plan_no, line_no, month, amount_kurus)
			select organization_id, id, 1, 9, '2027-01-01', 100 from public.jobs where seq = 1`)
		return err
	})
	if sqlState(err) != "23514" || !strings.Contains(err.Error(), "add up to the contract amount") {
		t.Errorf("the runtime role behind a temporary table: %v", err)
	}
	for _, stmt := range []string{`update revenue_lines set status = 'collected', collected_on = now()`, `delete from revenue_lines`, `update jobs set amount_kurus = 100`, `delete from jobs`, `update job_plans set template = 'single'`, `delete from job_changes`,
		`insert into revenue_lines (organization_id, job_id, plan_no, line_no, month, amount_kurus, status) select organization_id, job_id, 1, 9, month, 100, 'pending' from revenue_lines`} {
		err := tenant.WithTx(t.Context(), s.runtime, u.org, func(tx pgx.Tx) error { _, err := tx.Exec(t.Context(), stmt); return err })
		if sqlState(err) != "42501" {
			t.Errorf("the runtime role, %s: %v", stmt, err)
		}
	}
	for _, stmt := range []string{`update job_plans set template = 'single'`, `delete from job_plans`} {
		if _, err := s.admin.Exec(t.Context(), stmt); err == nil || !strings.Contains(err.Error(), "job_plans is append-only") {
			t.Errorf("the owner, %s: %v", stmt, err)
		}
	}
}

// AC-11
func TestIntegrationReplan(t *testing.T) {
	s, u, c := acme(t)
	id := s.direct(t, u, c, "Bakım", 100, installments("2026-01", 4)) // the first month is twelve back
	path := jobsPath + "/" + id + "/plan"
	stored := func() (out string) {
		if err := s.admin.QueryRow(t.Context(), `select string_agg(l::text, ' ' order by line_no) from revenue_lines l where plan_no = 1`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := stored()
	s.do(t, u, path, body(0, installments("2027-03", 3)))
	j := s.job(t, u, id)
	if j.lines() != "2027-03:34 2027-04:33 2027-05:33" || j.Amount != 10_000 || j.Version != 1 || j.Plan.Template != "installments" || stored() != first {
		t.Errorf("%+v", j)
	}
	// the list reads the plan in force too, its months differ from the first one
	if l := s.jobs(t, u, "active"); l.Total != 10_000 || l.Jobs[0].First != "2027-03" || l.Jobs[0].Last != "2027-05" || l.Jobs[0].Lines != 3 || !strings.HasPrefix(l.months(), "2027-01:0 2027-02:0 2027-03:34 2027-04:33 2027-05:33 ") {
		t.Errorf("%+v", l)
	}
	if n := s.count(t, `select count(*) from revenue_lines`); n != 7 {
		t.Errorf("%d lines stored", n)
	}
	// the plan in force lets a month stay, the one before it does not
	s.refused(t, u, path, body(1, installments("2025-12", 2)), http.StatusUnprocessableEntity, "plan.start")
	s.do(t, u, path, body(1, installments("2026-01", 2)))
	s.clock.Advance(90 * 24 * time.Hour) // April: a year back is April 2026
	before := s.everything(t)
	s.refused(t, u, path, body(2, installments("2025-12", 3)), http.StatusUnprocessableEntity, `{"field":"plan.start","code":"out_of_range"}`)
	s.refused(t, u, path, body(2, manual("2027-01:99")), http.StatusUnprocessableEntity, "below_total")
	s.refused(t, u, path, body(1, single), http.StatusConflict, "job-changed")
	s.unchanged(t, before, "a refused plan")
	s.do(t, u, path, body(2, installments("2026-01", 4)))
	if j := s.job(t, u, id); j.lines() != "2026-01:25 2026-02:25 2026-03:25 2026-04:25" || j.Version != 3 {
		t.Errorf("%+v", j)
	}
	if l := s.jobs(t, u, "active"); l.Total != 10_000 || l.Jobs[0].First != "2026-01" || l.Jobs[0].Last != "2026-04" || l.Jobs[0].Lines != 4 {
		t.Errorf("%+v", l)
	}
}

// AC-12, AC-15
func TestIntegrationCancelJob(t *testing.T) {
	s, u, c := acme(t)
	first, second := s.direct(t, u, c, "Bir", 100, single), s.direct(t, u, c, "İki", 40, single)
	_, ofQuote := s.won(t, u, c, "Teklifli", 7, single)
	before := s.everything(t)
	for _, reason := range []string{"", "  \n ", strings.Repeat("ş", 501)} {
		quoted, _ := json.Marshal(reason)
		s.refused(t, u, jobsPath+"/"+first+"/cancel", body(0, `"reason":`+string(quoted)), http.StatusUnprocessableEntity, `"field":"reason"`)
	}
	s.refused(t, u, jobsPath+"/"+ofQuote+"/cancel", body(0, `"reason":"x"`), http.StatusConflict, "transition-not-allowed")
	s.unchanged(t, before, "a refused cancellation")

	s.clock.Advance(24 * time.Hour)
	s.do(t, u, jobsPath+"/"+first+"/cancel", body(0, `"reason":" müşteri\nvazgeçti "`))
	s.do(t, u, jobsPath+"/"+second+"/cancel", body(0, `"reason":"`+strings.Repeat("ş", 500)+`"`))
	if l := s.jobs(t, u, "active"); l.numbers() != "İŞ-003" || l.Total != 700 || !strings.HasPrefix(l.months(), "2027-01:7 ") {
		t.Errorf("%+v", l)
	}
	if l := s.jobs(t, u, "cancelled"); l.numbers() != "İŞ-002 İŞ-001" || l.Total != 0 || !strings.HasPrefix(l.months(), "2027-01:0 ") {
		t.Errorf("%+v", l)
	}
	j := s.job(t, u, first)
	if j.Status != "cancelled" || j.Cancelled == nil || j.Cancelled.On != "2027-01-02" || j.Cancelled.By != "Ad o@example.com" || j.Cancelled.Reason != "müşteri vazgeçti" || j.Actions.ChangePlan || j.Actions.Cancel || j.lines() != "2027-01:100" {
		t.Errorf("%+v", j)
	}
	before = s.everything(t)
	s.refused(t, u, jobsPath+"/"+first+"/cancel", body(1, `"reason":"x"`), http.StatusConflict, "transition-not-allowed")
	s.refused(t, u, jobsPath+"/"+first+"/plan", body(1, single), http.StatusConflict, "transition-not-allowed")
	s.unchanged(t, before, "a command on a cancelled job")
	if _, err := s.admin.Exec(t.Context(), `update jobs set status = 'active', version = version + 1 where id = $1`, first); err == nil || !strings.Contains(err.Error(), "a cancelled job cannot change") {
		t.Errorf("the owner: %v", err)
	}
	if j := s.job(t, u, s.direct(t, u, c, "Dört", 1, single)); j.Number != "İŞ-004" {
		t.Errorf("a number is not used again: %s", j.Number)
	}
}

func (s *stack) collect(t *testing.T, job string) {
	t.Helper()
	s.exec(t, `update revenue_lines set status = 'collected', collected_on = '2027-01-01' where job_id = $1 and line_no = 1`, job)
}

// AC-16
func TestIntegrationCollectedJobIsFrozen(t *testing.T) {
	s, u, c := acme(t)
	direct := s.direct(t, u, c, "Bir", 100, installments("2027-01", 2))
	quote, ofQuote := s.won(t, u, c, "İki", 100, installments("2027-01", 2))
	// collected in a plan that has been replaced since: the money came in all the same
	s.collect(t, direct)
	s.collect(t, ofQuote)
	before := s.everything(t)
	s.refused(t, u, jobsPath+"/"+direct+"/plan", body(0, single), http.StatusConflict, "has-collections")
	s.refused(t, u, jobsPath+"/"+direct+"/cancel", body(0, `"reason":"x"`), http.StatusConflict, "has-collections")
	s.refused(t, u, jobsPath+"/"+ofQuote+"/plan", body(0, single), http.StatusConflict, "has-collections")
	s.refused(t, u, quotesPath+"/"+quote+"/undo-win", body(2, `"job":{"id":"`+ofQuote+`","version":0},"reason":"x"`), http.StatusConflict, "has-collections")
	for _, stmt := range []string{`update jobs set status = 'cancelled', version = 1`, `update jobs set version = 1`} {
		if _, err := s.admin.Exec(t.Context(), stmt); err == nil || !strings.Contains(err.Error(), "a job with a collected line cannot change") {
			t.Errorf("%s: %v", stmt, err)
		}
	}
	// nor does an empty temporary table hide the collected line
	err := tenant.WithTx(t.Context(), s.runtime, u.org, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `create temp table revenue_lines (like public.revenue_lines) on commit drop`); err != nil {
			t.Fatal(err)
		}
		_, err := tx.Exec(t.Context(), `update public.jobs set status = 'cancelled', version = 1 where id = $1`, direct)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "a job with a collected line cannot change") {
		t.Errorf("the runtime role behind a temporary table: %v", err)
	}
	s.unchanged(t, before, "a command on a job with a collected line")
}

// AC-17: what a partial collection will leave behind already fits.
func TestIntegrationSplitLineFits(t *testing.T) {
	s, u, c := acme(t)
	id := s.direct(t, u, c, "Bir", 100, installments("2027-01", 2))
	before := s.jobs(t, u, "active")
	tx, err := s.admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }() // a failed step must not leave the pool waiting for it
	for _, stmt := range []string{`update revenue_lines set amount_kurus = 2000, status = 'collected', collected_on = '2027-01-05' where line_no = 1`,
		`insert into revenue_lines select organization_id, job_id, plan_no, 3, month, 3000 from revenue_lines where line_no = 1`} {
		if _, err := tx.Exec(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	after := s.jobs(t, u, "active")
	if after.Total != before.Total || after.months() != before.months() || !strings.HasPrefix(after.months(), "2027-01:50 2027-02:50 ") {
		t.Errorf("%+v, was %+v", after, before)
	}
	if j := s.job(t, u, id); j.lines() != "2027-01:20 2027-01:30 2027-02:50" || j.Amount != 10_000 {
		t.Errorf("%+v", j)
	}
}

// AC-18: every role on every endpoint.
func TestIntegrationJobRoles(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	users := map[domain.Role]user{}
	for _, r := range domain.Roles {
		users[r] = s.user(t, org, string(r)+"@example.com", r)
	}
	c := s.customer(t, users[domain.RoleOwner], "Gizli Müşteri")
	mine := users[domain.RoleSales]                  // the quotes are the sales user's own, so only the role decides
	for role, want := range map[domain.Role][8]bool{ // list, detail, win, open for a quote, direct, plan, cancel, undo
		domain.RoleOwner: {true, true, true, true, true, true, true, true}, domain.RoleSales: {true, true, true, true},
		domain.RoleFinance: {true, true}, domain.RoleViewer: {},
	} {
		u := users[role]
		q, job := s.won(t, mine, c, "Gizli iş", 10, single)
		open := s.sent(t, mine, c, "Gizli teklif", 10)
		old := s.sent(t, mine, c, "Gizli eski", 10)
		s.wonBefore(t, mine, old)
		direct := s.direct(t, users[domain.RoleOwner], c, "Gizli doğrudan", 10, single)
		for i, r := range []struct{ method, path, body string }{
			{http.MethodGet, jobsPath, ""}, {http.MethodGet, jobsPath + "/" + job, ""},
			{http.MethodPost, quotesPath + "/" + open + "/win", body(1, single)}, {http.MethodPost, quotesPath + "/" + old + "/job", body(2, single)},
			{http.MethodPost, jobsPath, directBody(c, "Gizli yeni", 10, single)}, {http.MethodPost, jobsPath + "/" + direct + "/plan", body(0, installments("2027-01", 2))},
			{http.MethodPost, jobsPath + "/" + direct + "/cancel", body(1, `"reason":"x"`)},
			{http.MethodPost, quotesPath + "/" + q + "/undo-win", body(2, `"job":{"id":"`+job+`","version":0},"reason":"x"`)},
		} {
			before := s.everything(t)
			a := s.send(t, u, r.method, r.path, s.newKey(), r.body)
			if want[i] {
				if a.code/100 != 2 {
					t.Errorf("%s, %s %s: %d %s", role, r.method, r.path, a.code, a.body)
				}
				continue
			}
			if a.code != http.StatusForbidden || strings.Contains(a.body, "Gizli") || strings.Contains(a.body, "İŞ-") {
				t.Errorf("%s, %s %s must be refused without data: %d %s", role, r.method, r.path, a.code, a.body)
			}
			s.unchanged(t, before, string(role)+" "+r.path)
		}
	}
	for role, may := range map[domain.Role]bool{domain.RoleOwner: true, domain.RoleSales: false, domain.RoleFinance: false} {
		if l := s.jobs(t, users[role], "active"); l.MayOpen != may || l.OwnOnly != (role == domain.RoleSales) {
			t.Errorf("%s: %+v", role, l)
		}
		_, job := s.won(t, mine, c, "x", 10, single)
		if j := s.job(t, users[role], job); j.Actions.ChangePlan != may || j.Actions.Cancel {
			t.Errorf("%s: %+v", role, j)
		}
	}
}

// AC-19
func TestIntegrationSalesSeesOwnJobs(t *testing.T) {
	s, owner, c := acme(t)
	sales, other := s.user(t, owner.org, "s@example.com", domain.RoleSales), s.user(t, owner.org, "s2@example.com", domain.RoleSales)
	_, mine := s.won(t, sales, c, "Benim", 100, installments("2027-01", 2))
	theirQuote, theirs := s.won(t, other, c, "Onun", 40, single)
	direct := s.direct(t, owner, c, "Teklifsiz", 7, single)
	// who wins it does not matter, who is responsible for the quote does
	byOwner := s.sent(t, sales, c, "Sahibin kapattığı", 1)
	s.do(t, owner, quotesPath+"/"+byOwner+"/win", body(1, single))
	if l := s.jobs(t, sales, "active"); l.numbers() != "İŞ-004 İŞ-001" || l.Total != 10_100 || !strings.HasPrefix(l.months(), "2027-01:51 2027-02:50 2027-03:0") || !l.OwnOnly {
		t.Errorf("%+v", l)
	}
	if l := s.jobs(t, owner, "active"); len(l.Jobs) != 4 || l.Total != 14_800 || l.OwnOnly {
		t.Errorf("%+v", l)
	}
	s.job(t, sales, mine)
	missing := s.get(t, sales, jobsPath+"/"+s.newKey())
	for _, id := range []string{theirs, direct} {
		if a := s.get(t, sales, jobsPath+"/"+id); a != missing || a.code != http.StatusNotFound {
			t.Errorf("%+v, a missing one %+v", a, missing)
		}
	}
	s.refused(t, sales, quotesPath+"/"+theirQuote+"/job", body(2, single), http.StatusNotFound, "not-found")
	s.do(t, owner, jobsPath+"/"+direct+"/cancel", body(0, `"reason":"x"`))
	if l := s.jobs(t, sales, "cancelled"); len(l.Jobs) != 0 {
		t.Errorf("%+v", l)
	}
}

// AC-20
func TestIntegrationJobsNeverCrossTenants(t *testing.T) {
	s := start(t)
	a, b := s.org(t, "Alfa", ""), s.org(t, "Beta", "")
	ua, ub := s.user(t, a, "a@example.com", domain.RoleOwner), s.user(t, b, "b@example.com", domain.RoleOwner)
	ca, cb := s.customer(t, ua, "A müşterisi"), s.customer(t, ub, "B müşterisi")
	wonB, jobB := s.won(t, ub, cb, "Betanın işi", 777, single)
	sentB := s.sent(t, ub, cb, "Betanın teklifi", 777)
	oldB := s.sent(t, ub, cb, "Betanın eskisi", 777)
	s.wonBefore(t, ub, oldB)
	directB := s.direct(t, ub, cb, "Betanın doğrudan işi", 777, single)
	seen := func(u user) string {
		return s.get(t, u, jobsPath).body + s.get(t, u, jobsPath+"?view=cancelled").body + s.get(t, u, cardPath).body
	}
	ofB, ofA := seen(ub), seen(ua)
	if strings.Contains(ofA, "Beta") || strings.Contains(ofA, "77700") {
		t.Errorf("B shows in %s", ofA)
	}
	before, missing := s.everything(t), s.newKey()
	claims := map[string]string{"X-Tenant-Id": b, "X-Organization-Id": b, "X-User-Id": ub.id}
	seenJob := func(id string) string {
		return `"organization_id":"` + b + `","job":{"id":"` + id + `","version":0},"reason":"x"`
	}
	for _, r := range []struct{ method, before, id, after, body, other string }{
		{http.MethodGet, jobsPath + "/", jobB, "?organization_id=" + b, "", ""},
		{http.MethodPost, jobsPath + "/", directB, "/plan", body(0, single), ""},
		{http.MethodPost, jobsPath + "/", directB, "/cancel", body(0, `"reason":"x"`), ""},
		{http.MethodPost, quotesPath + "/", sentB, "/win", body(1, single), ""},
		{http.MethodPost, quotesPath + "/", oldB, "/job", body(2, single), ""},
		{http.MethodPost, quotesPath + "/", wonB, "/undo-win", body(2, seenJob(jobB)), ""},
		{http.MethodPost, jobsPath, "", "", directBody(cb, "Deneme", 1, single), directBody(missing, "Deneme", 1, single)},
	} {
		none := missing
		if r.id == "" {
			none = ""
		} else {
			r.other = r.body
		}
		foreign, err := s.request(t.Context(), ua, r.method, r.before+r.id+r.after, s.newKey(), r.body, claims)
		if err != nil {
			t.Fatal(err)
		}
		if absent := s.send(t, ua, r.method, r.before+none+r.after, s.newKey(), r.other); foreign != absent || absent.code != http.StatusNotFound {
			t.Errorf("%s %s%s: B's %+v, a missing one %+v", r.method, r.before, r.after, foreign, absent)
		}
	}
	s.unchanged(t, before, "A's requests on B's records")

	// A's own work moves neither B's list nor its numbers
	own := s.direct(t, ua, ca, "Alfa işi", 5, single)
	if j := s.job(t, ua, own); j.Number != "İŞ-001" {
		t.Errorf("A's first is %s", j.Number)
	}
	if got := seen(ub); got != ofB {
		t.Errorf("A's work shows in B:\n%s\n%s", ofB, got)
	}
	if j := s.job(t, ub, s.direct(t, ub, cb, "x", 1, single)); j.Number != "İŞ-003" {
		t.Errorf("B's third is %s", j.Number)
	}
}

// AC-20: row-level security alone, with no condition in the query, and the composite keys.
func TestIntegrationJobTablesAreTenantBound(t *testing.T) {
	s := start(t)
	a, b := s.org(t, "Alfa", ""), s.org(t, "Beta", "")
	ua, ub := s.user(t, a, "a@example.com", domain.RoleOwner), s.user(t, b, "b@example.com", domain.RoleOwner)
	ca, cb := s.customer(t, ua, "A müşterisi"), s.customer(t, ub, "B müşterisi")
	qb := s.sent(t, ub, cb, "x", 1)
	qa := s.sent(t, ua, ca, "x", 1)
	ja := s.direct(t, ua, ca, "a", 1, single)
	jb := s.direct(t, ub, cb, "b", 1, single)
	s.direct(t, ub, cb, "b", 1, single)
	s.do(t, ua, jobsPath+"/"+ja+"/cancel", body(0, `"reason":"x"`))
	s.do(t, ub, jobsPath+"/"+jb+"/plan", body(0, single))
	ctx := t.Context()
	for table, want := range map[string][2]int{"jobs": {1, 2}, "job_plans": {1, 3}, "revenue_lines": {1, 3}, "job_changes": {1, 1}, "job_counters": {1, 1}} {
		var n int
		if err := s.runtime.QueryRow(ctx, `select count(*) from `+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s without a tenant: %d rows, %v", table, n, err)
		}
		for i, org := range []string{a, b} {
			var total, own int
			err := tenant.WithTx(ctx, s.runtime, org, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `select count(*), count(*) filter (where organization_id = $1) from `+table, org).Scan(&total, &own)
			})
			if err != nil || total != want[i] || own != want[i] {
				t.Errorf("%s in %s: %d rows, %d its own, want %d; %v", table, org, total, own, want[i], err)
			}
		}
	}
	insertJob := `insert into jobs (id, organization_id, seq, customer_id, title, quote_id, quote_rev, responsible_id, amount_kurus, created_by, request_key, created_at)
		values (gen_random_uuid(), $1, 900, $2, 'x', $3, 0, $4, 100, $5, gen_random_uuid(), now())`
	insertChange := `insert into job_changes values ($1, $2, 9, 'cancel', $4, 'x', $3, gen_random_uuid(), now())`
	for name, c := range map[string]struct {
		sql              string
		args             []any
		want, constraint string
	}{
		"a job for B":          {insertJob, []any{b, cb, qb, ub.id, ub.id}, "42501", ""},
		"B's customer":         {insertJob, []any{a, cb, qa, ua.id, ua.id}, "23503", "jobs_customer_fk"},
		"B's quote":            {insertJob, []any{a, ca, qb, ua.id, ua.id}, "23503", "jobs_quote_fk"},
		"B's user responsible": {insertJob, []any{a, ca, qa, ub.id, ua.id}, "23503", "jobs_responsible_fk"},
		"a job by B's user":    {insertJob, []any{a, ca, qa, ua.id, ub.id}, "23503", "jobs_created_by_fk"},
		"a plan of B's job":    {`insert into job_plans values ($1, $2, 9, 'single')`, []any{a, jb}, "23503", "job_plans_job_fk"},
		"a line for B":         {`insert into revenue_lines (organization_id, job_id, plan_no, line_no, month, amount_kurus) values ($1, $2, 1, 9, '2027-01-01', 100)`, []any{b, jb}, "42501", ""},
		"a line in B's plan":   {`insert into revenue_lines (organization_id, job_id, plan_no, line_no, month, amount_kurus) values ($1, $2, 1, 9, '2027-01-01', 100)`, []any{a, jb}, "23503", "revenue_lines_plan_fk"},
		"a change of B's job":  {insertChange, []any{a, jb, ua.id, 1}, "23503", "job_changes_plan_fk"},
		"a change by B's user": {insertChange, []any{a, ja, ub.id, 1}, "23503", "job_changes_actor_fk"},
		"B's counter":          {`insert into job_counters values ($1, 1)`, []any{b}, "42501", ""},
	} {
		err := tenant.WithTx(ctx, s.runtime, a, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, c.sql, c.args...); return err })
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.Code != c.want || pe.ConstraintName != c.constraint {
			t.Errorf("inside A, %s: want %s %s, got %v", name, c.want, c.constraint, err)
		}
	}
	for _, stmt := range []string{`update jobs set status = 'cancelled', version = version + 1 where id = '` + jb + `'`, `update job_counters set last_seq = 500 where organization_id = '` + b + `'`} {
		err := tenant.WithTx(ctx, s.runtime, a, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, stmt)
			if err == nil && tag.RowsAffected() != 0 {
				err = errors.New("A changed B's row")
			}
			return err
		})
		if err != nil {
			t.Errorf("%s: %v", stmt, err)
		}
	}
}

// AC-23
func TestIntegrationJobEvents(t *testing.T) {
	s, u, c := acme(t)
	q, ofQuote := s.won(t, u, c, "Gizli", 10, single)
	s.clock.Advance(time.Hour)
	direct := s.direct(t, u, c, "Gizli", 10, single)
	s.do(t, u, jobsPath+"/"+direct+"/plan", body(0, installments("2027-01", 2)))
	s.do(t, u, jobsPath+"/"+direct+"/cancel", body(1, `"reason":"gizli"`))
	s.do(t, u, jobsPath+"/"+ofQuote+"/plan", body(0, installments("2027-01", 2)))
	s.do(t, u, quotesPath+"/"+q+"/undo-win", body(2, `"job":{"id":"`+ofQuote+`","version":1},"reason":"gizli"`))
	s.do(t, u, quotesPath+"/"+q+"/win", body(3, single))
	got := s.events(t, `actor_id = $1 and tenant_id = $2 and occurred_at = $3`, u.id, u.org, newYear.Add(time.Hour))
	want := []string{"job_opened İŞ-002", "job_replanned İŞ-002", "job_cancelled İŞ-002", "job_replanned İŞ-001 TKF-2027-001",
		"quote_win_undone TKF-2027-001 R0 won>sent", "job_cancelled İŞ-001 TKF-2027-001", "quote_closed TKF-2027-001 R0 sent>won", "job_opened İŞ-003 TKF-2027-001 R0"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}

	// no event, no change
	id := s.direct(t, u, c, "x", 10, single)
	before := s.everything(t)
	s.exec(t, `revoke insert on event_log from scorecard_app`)
	s.refused(t, u, jobsPath, directBody(c, "x", 1, single), http.StatusInternalServerError, "")
	s.refused(t, u, jobsPath+"/"+id+"/plan", body(0, single), http.StatusInternalServerError, "")
	s.refused(t, u, jobsPath+"/"+id+"/cancel", body(0, `"reason":"x"`), http.StatusInternalServerError, "")
	s.unchanged(t, before, "a command without its event")
}

// AC-23: another organization's job, a colleague's and none at all leave the same event. Past the
// allowance of a minute a request is refused and leaves none.
func TestIntegrationUnseenJobAnswersAsMissing(t *testing.T) {
	s := startWith(t, options{limited: 4})
	owner := s.user(t, s.org(t, "Alfa", ""), "o@example.com", domain.RoleOwner)
	sales := s.user(t, owner.org, "s@example.com", domain.RoleSales)
	stranger := s.user(t, s.org(t, "Beta", ""), "b@example.com", domain.RoleOwner)
	colleagues := s.direct(t, owner, s.customer(t, owner, "A"), "x", 1, single)
	foreign := s.direct(t, stranger, s.customer(t, stranger, "B"), "x", 1, single)
	missing := s.newKey()
	for _, id := range []string{colleagues, foreign, missing} {
		if a := s.get(t, sales, jobsPath+"/"+id); a.code != http.StatusNotFound {
			t.Errorf("%d %s", a.code, a.body)
		}
		if n := s.count(t, `select count(*) from event_log where kind = 'unknown_job_ref' and subject = $1 and actor_id = $2 and tenant_id = $3 and occurred_at = $4`, id, sales.id, owner.org, newYear); n != 1 {
			t.Errorf("%d events for %s", n, id)
		}
	}
	s.get(t, sales, jobsPath+"/not-an-id")
	events := s.count(t, `select count(*) from event_log`)
	if a := s.get(t, sales, jobsPath+"/"+missing); a.code != http.StatusTooManyRequests {
		t.Errorf("the fifth in a minute: %d %s", a.code, a.body)
	}
	for i := range 4 { // the owner has opened one job already
		a := s.send(t, owner, http.MethodPost, jobsPath+"/"+foreign+"/cancel", s.newKey(), body(0, `"reason":"x"`))
		if want := map[bool]int{true: http.StatusNotFound, false: http.StatusTooManyRequests}[i < 3]; a.code != want {
			t.Errorf("write %d: %d %s", i, a.code, a.body)
		}
	}
	if n := s.count(t, `select count(*) from event_log`); n != events+3 {
		t.Errorf("%d events, want three more than %d", n, events)
	}
}

// AC-23
func TestIntegrationJobLogsHoldNoAmounts(t *testing.T) {
	s, u, c := acme(t)
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(s.logs, nil))) // the request log line
	t.Cleanup(func() { slog.SetDefault(old) })
	plan := manual("2027-01:7654321")
	id := s.direct(t, u, c, "Gizli iş", 7_654_321, plan)
	s.refused(t, u, jobsPath, directBody(c, "Gizli iş", 7_654_322, plan), http.StatusUnprocessableEntity, "")
	s.do(t, u, jobsPath+"/"+id+"/plan", body(0, plan))
	// checks that refuse the row: PostgreSQL's own message would quote the whole row in its detail
	for constraint, r := range map[string][3]string{
		"alter table jobs add constraint broken_job check (title <> 'Gizli yeni') not valid":               {jobsPath, directBody(c, "Gizli yeni", 7_654_321, plan), "broken_job"},
		"alter table revenue_lines add constraint broken_line check (amount_kurus <> 765432100) not valid": {jobsPath + "/" + id + "/plan", body(1, plan), "broken_line"},
		"alter table job_changes add constraint broken_reason check (reason <> 'gizli gerekçe') not valid": {jobsPath + "/" + id + "/cancel", body(1, `"reason":"gizli gerekçe"`), "broken_reason"},
	} {
		s.exec(t, constraint)
		s.refused(t, u, r[0], r[1], http.StatusInternalServerError, "")
		if !strings.Contains(s.logs.String(), r[2]) {
			t.Fatalf("the failed write was not captured: %s", s.logs)
		}
	}
	s.exec(t, `alter table job_changes drop constraint broken_reason`)
	s.do(t, u, jobsPath+"/"+id+"/cancel", body(1, `"reason":"gizli gerekçe"`))
	logs, events := s.logs.String(), strings.Join(s.events(t, `true`), " ")
	if !strings.Contains(logs, "jobs request failed") || !strings.Contains(logs, "tenant_id="+u.org) || !strings.Contains(logs, "POST /api/v1/jobs/{id}/cancel") || !strings.Contains(events, "job_cancelled") {
		t.Fatalf("the log was not captured: %s\n%s", logs, events)
	}
	for _, secret := range []string{"Gizli", "gizli", "7654321", "7.654.321"} {
		if strings.Contains(logs, secret) || strings.Contains(events, secret) {
			t.Errorf("%q was logged", secret)
		}
	}
}

// AC-24
func TestIntegrationJobList(t *testing.T) {
	s, u, c := acme(t)
	if a := s.get(t, u, jobsPath); a.code != http.StatusOK || !strings.Contains(a.body, `"jobs":[]`) || !strings.Contains(a.body, `"view":"active"`) || strings.Count(a.body, `"total_kurus":0`) != 7 {
		t.Fatalf("%d %s", a.code, a.body)
	}
	card := s.get(t, u, cardPath).body
	s.clock.Advance(-60 * 24 * time.Hour) // 2 November 2026 in Istanbul
	s.direct(t, u, c, "Geçmiş", 40, installments("2026-08", 4))
	s.direct(t, u, c, "Yıl geçişi", 600, installments("2026-12", 3))
	s.direct(t, u, c, "Uzak", 9, `"plan":{"template":"single","start":"2027-06"}`)
	s.clock.Advance(time.Hour)
	_, ofQuote := s.won(t, u, c, "Teklifli", 100, manual("2026-11:1", "2027-04:2", "2027-05:97"))
	l := s.jobs(t, u, "active")
	if l.numbers() != "İŞ-004 İŞ-003 İŞ-002 İŞ-001" || l.Total != 74_900 || l.Today != "2026-11-02" || l.View != "active" || !l.MayOpen ||
		l.months() != "2026-11:11 2026-12:200 2027-01:200 2027-02:200 2027-03:0 2027-04:2" {
		t.Errorf("%+v", l)
	}
	if j := l.Jobs[0]; j.ID != ofQuote || j.Title != "Teklifli" || j.Customer != "Aras" || j.Amount != 10_000 || j.First != "2026-11" || j.Last != "2027-05" || j.Lines != 3 || j.Quote == nil || j.Quote.Number != "TKF-2026-001" {
		t.Errorf("%+v", j)
	}
	if j := l.Jobs[2]; j.Quote != nil || j.First != "2026-12" || j.Last != "2027-02" || j.Lines != 3 {
		t.Errorf("%+v", j)
	}
	s.do(t, u, jobsPath+"/"+l.Jobs[2].ID+"/cancel", body(0, `"reason":"x"`))
	if l := s.jobs(t, u, "active"); l.numbers() != "İŞ-004 İŞ-003 İŞ-001" || l.Total != 14_900 || l.months() != "2026-11:11 2026-12:0 2027-01:0 2027-02:0 2027-03:0 2027-04:2" {
		t.Errorf("%+v", l)
	}
	if l := s.jobs(t, u, "cancelled"); l.numbers() != "İŞ-002" {
		t.Errorf("%+v", l)
	}
	if a := s.get(t, u, jobsPath+"?view=all"); a.code != http.StatusBadRequest {
		t.Errorf("%d %s", a.code, a.body)
	}
	s.clock.Advance(60*24*time.Hour - time.Hour)
	if got := s.get(t, u, cardPath).body; got != card {
		t.Errorf("jobs show on the scorecard:\n%s\n%s", card, got)
	}
}
