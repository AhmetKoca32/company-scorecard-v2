package jhttp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
)

// stub answers as it is told and keeps what it was asked.
type stub struct {
	err    error
	calls  int
	got    []any
	opened app.Opened
	undone app.Undone
	list   app.List
	detail app.Detail
}

func (s *stub) call(got ...any) { s.calls++; s.got = got }

func (s *stub) Jobs(ctx context.Context, _ app.Actor, view app.JobStatus) (app.List, error) {
	s.call(view)
	if _, ok := ctx.Deadline(); !ok {
		return app.List{}, errors.New("no deadline")
	}
	return s.list, s.err
}
func (s *stub) JobDetail(_ context.Context, _ app.Actor, id string) (app.Detail, error) {
	s.call(id)
	return s.detail, s.err
}
func (s *stub) OpenDirect(_ context.Context, _ app.Actor, in app.DirectInput) (app.Opened, error) {
	s.call(in)
	return s.opened, s.err
}
func (s *stub) ChangePlan(_ context.Context, _ app.Actor, in app.ChangeInput, f app.PlanFields) (app.Ref, error) {
	s.call(in, f)
	return s.opened.Job, s.err
}
func (s *stub) CancelJob(_ context.Context, _ app.Actor, in app.ChangeInput, reason string) (app.Ref, error) {
	s.call(in, reason)
	return s.opened.Job, s.err
}
func (s *stub) WinQuote(_ context.Context, _ app.Actor, in app.SeenQuote, reason, note string, f app.PlanFields) (app.Opened, error) {
	s.call(in, reason, note, f)
	return s.opened, s.err
}
func (s *stub) OpenForQuote(_ context.Context, _ app.Actor, in app.SeenQuote, f app.PlanFields) (app.Opened, error) {
	s.call(in, f)
	return s.opened, s.err
}
func (s *stub) UndoWin(_ context.Context, _ app.Actor, in app.SeenQuote, seen *app.SeenJob, reason string) (app.Undone, error) {
	s.call(in, seen, reason)
	return s.undone, s.err
}

func handler(t *testing.T, s Service, logs *bytes.Buffer, perMinute int) http.Handler {
	t.Helper()
	clk := clock.NewFake(time.Now())
	h, err := New(Options{Service: s, Log: slog.New(slog.NewTextHandler(logs, nil)),
		Auth: func(next http.Handler) http.Handler { return next },
		Actor: func(ctx context.Context) (app.Actor, bool) {
			u, _ := ctx.Value(userKey{}).(string)
			return app.Actor{UserID: u, OrganizationID: "o1"}, u != ""
		},
		Writes: ratelimit.New(clk, perMinute, time.Minute, 10), Details: ratelimit.New(clk, perMinute, time.Minute, 10)})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	h.Routes(mux)
	return mux
}

type userKey struct{}

func send(t *testing.T, h http.Handler, user, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.WithValue(t.Context(), userKey{}, user), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "key-1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const planBody = `"plan":{"template":"manual","start":"2027-01","count":3,"end":"2027-03","lines":[{"month":"2027-01","amount_kurus":100}]}`

// commands are the six writing endpoints, each with a body it takes.
var commands = []struct{ path, body string }{
	{"/api/v1/jobs", `{"customer_id":"c1","title":"Depo","amount_kurus":100,"monthly_amount_kurus":200,` + planBody + `}`},
	{"/api/v1/jobs/j1/plan", `{"version":0,` + planBody + `}`},
	{"/api/v1/jobs/j1/cancel", `{"version":3,"reason":"r"}`},
	{"/api/v1/quotes/q1/win", `{"version":3,"note":"n","reason":"r",` + planBody + `}`},
	{"/api/v1/quotes/q1/job", `{"version":3,` + planBody + `}`},
	{"/api/v1/quotes/q1/undo-win", `{"version":3,"job":{"id":"j1","version":0},"reason":"r"}`},
}

func TestNewNeedsItsParts(t *testing.T) {
	if _, err := New(Options{Service: &stub{}}); err == nil {
		t.Error("a handler without a session check or a limit was built")
	}
}

func TestCommandsOnTheWire(t *testing.T) {
	quote := app.Ref{ID: "q1", Number: "TKF-2027-001"}
	job := app.Ref{ID: "j1", Number: "İŞ-001"}
	s := &stub{opened: app.Opened{Job: job, Quote: &quote}, undone: app.Undone{Quote: quote, Job: &job}}
	h := handler(t, s, &bytes.Buffer{}, 100)
	plan := app.PlanFields{Template: "manual", Start: "2027-01", Count: 3, End: "2027-03", Lines: []app.LineFields{{Month: "2027-01", Amount: 100}}}
	seen := app.SeenQuote{QuoteID: "q1", Version: 3, RequestKey: "key-1"}
	const both = `{"job":{"id":"j1","number":"İŞ-001"},"quote":{"id":"q1","number":"TKF-2027-001"}}`
	const jobOnly = `{"job":{"id":"j1","number":"İŞ-001"},"quote":null}`
	for i, want := range []struct {
		code int
		body string
		got  []any
	}{
		{http.StatusCreated, jobOnly, []any{app.DirectInput{CustomerID: "c1", Title: "Depo", Amount: 100, Monthly: 200, Plan: plan, RequestKey: "key-1"}}},
		{http.StatusOK, jobOnly, []any{app.ChangeInput{JobID: "j1", RequestKey: "key-1"}, plan}},
		{http.StatusOK, jobOnly, []any{app.ChangeInput{JobID: "j1", Version: 3, RequestKey: "key-1"}, "r"}},
		{http.StatusOK, both, []any{seen, "r", "n", plan}},
		{http.StatusOK, both, []any{seen, plan}},
		{http.StatusOK, both, []any{seen, &app.SeenJob{ID: "j1"}, "r"}},
	} {
		rec := send(t, h, "u1", http.MethodPost, commands[i].path, commands[i].body)
		if rec.Code != want.code || strings.TrimSpace(rec.Body.String()) != want.body || !reflect.DeepEqual(s.got, want.got) {
			t.Errorf("%s: %d %s, the service got %+v", commands[i].path, rec.Code, rec.Body, s.got)
		}
	}
	s.opened.Repeated = true
	if rec := send(t, h, "u1", http.MethodPost, commands[0].path, commands[0].body); rec.Code != http.StatusOK {
		t.Errorf("a repeat creates nothing: %d", rec.Code)
	}
	s.undone.Job = nil
	if rec := send(t, h, "u1", http.MethodPost, commands[5].path, `{"version":3,"job":null,"reason":"r"}`); !strings.Contains(rec.Body.String(), `{"job":null,"quote":{`) || s.got[1] != (*app.SeenJob)(nil) {
		t.Errorf("%s %+v", rec.Body, s.got)
	}
}

func TestBodiesWithoutWhatWasSeen(t *testing.T) {
	s := &stub{}
	h := handler(t, s, &bytes.Buffer{}, 100)
	for i, c := range commands {
		bodies := []string{`{`}
		if i > 0 {
			bodies = append(bodies, `{}`, `{"version":null}`, `{"version":"1"}`)
		}
		if strings.HasSuffix(c.path, "undo-win") {
			bodies = append(bodies, `{"version":1,"reason":"r"}`, `{"version":1,"job":{"id":"j1"},"reason":"r"}`, `{"version":1,"job":"j1","reason":"r"}`)
		}
		for _, body := range bodies {
			if rec := send(t, h, "u1", http.MethodPost, c.path, body); rec.Code != http.StatusBadRequest {
				t.Errorf("%s %s: %d", c.path, body, rec.Code)
			}
		}
	}
	if s.calls != 0 {
		t.Errorf("%d requests reached the service", s.calls)
	}
}

func TestErrorsOnTheWire(t *testing.T) {
	for err, want := range map[error]string{
		app.ErrActorUnknown: "401 unauthorized", app.ErrForbidden: "403 forbidden", app.ErrBadRequestKey: "400 invalid-input", app.ErrBadView: "400 invalid-input",
		app.ErrJobNotFound: "404 not-found", app.ErrQuoteNotFound: "404 not-found", app.ErrCustomerNotFound: "404 not-found",
		app.ErrJobChanged: "409 job-changed", app.ErrQuoteChanged: "409 quote-changed", app.ErrSavedEarlier: "409 already-saved",
		app.ErrNotAllowed: "409 transition-not-allowed", app.ErrCollected: "409 has-collections", errors.New("gizli"): "500 internal",
	} {
		var logs bytes.Buffer
		h := handler(t, &stub{err: fmt.Errorf("wrapped: %w", err)}, &logs, 100)
		code, slug, _ := strings.Cut(want, " ")
		for _, c := range commands {
			rec := send(t, h, "u1", http.MethodPost, c.path, c.body)
			if fmt.Sprint(rec.Code) != code || !strings.Contains(rec.Body.String(), `"/problems/`+slug+`"`) || strings.Contains(rec.Body.String(), "gizli") {
				t.Errorf("%v, %s: %d %s", err, c.path, rec.Code, rec.Body)
			}
		}
		if logged := strings.Contains(logs.String(), "jobs request failed"); logged != (code == "500") {
			t.Errorf("%v: %s", err, logs.String())
		}
	}
	var refused app.ValidationError
	refused.Add("plan.lines.0.month", "repeated")
	rec := send(t, handler(t, &stub{err: refused}, &bytes.Buffer{}, 100), "u1", http.MethodPost, commands[0].path, commands[0].body)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"errors":[{"field":"plan.lines.0.month","code":"repeated"}]`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// A new job whose key opened another one before: the answer names that job.
func TestSavedEarlierNamesTheJob(t *testing.T) {
	s := &stub{opened: app.Opened{Job: app.Ref{ID: "j1", Number: "İŞ-001"}}, err: app.ErrSavedEarlier}
	rec := send(t, handler(t, s, &bytes.Buffer{}, 100), "u1", http.MethodPost, "/api/v1/jobs", `{}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"job":{"id":"j1","number":"İŞ-001"}`) || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestReadsOnTheWire(t *testing.T) {
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	quote := app.Ref{ID: "q1", Number: "TKF-2027-001"}
	job := app.Job{ID: "j1", Seq: 1, Title: "Depo", Amount: 200, Status: "active", PlanNo: 2, Version: 1, QuoteRev: 3}
	jan := app.Month(2027 * 12)
	cal := app.Calendar{Today: day, Present: jan, DayEndsIn: 90*time.Second + time.Millisecond}
	s := &stub{list: app.List{View: "active", Calendar: cal, MayOpen: true, Total: 200, Months: []app.MonthTotal{{Month: jan, Total: 200}},
		Rows: []app.Row{{ListedJob: app.ListedJob{Job: job, First: jan, Last: jan + 1, Lines: 2}, Customer: "Aras", Quote: &quote}, {ListedJob: app.ListedJob{Job: job, First: jan, Last: jan, Lines: 1}, Customer: "Aras"}}},
		detail: app.Detail{Job: job, Customer: "Aras", Quote: &quote, Plan: app.Plan{Template: "installments", Lines: []app.Line{{Month: jan, Amount: 200}}}, Opener: "Ayşe", OpenedOn: day, Calendar: cal, MayChangePlan: true}}
	h := handler(t, s, &bytes.Buffer{}, 100)
	expect := func(path string, wants ...string) {
		t.Helper()
		rec := send(t, h, "u1", http.MethodGet, path, "")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%d %v", rec.Code, rec.Header())
		}
		for _, want := range wants {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("want %s in %s", want, rec.Body)
			}
		}
	}
	expect("/api/v1/jobs", `"today":"2027-01-01","day_ends_in_seconds":91`, `"own_only":false,"may_open":true,"view":"active","total_kurus":200,"months":[{"month":"2027-01","total_kurus":200}]`,
		`{"id":"j1","number":"İŞ-001","title":"Depo","customer":"Aras","amount_kurus":200,"first_month":"2027-01","last_month":"2027-02","lines":2,"quote":{"id":"q1","number":"TKF-2027-001"}}`, `"lines":1,"quote":null}`)
	if s.got[0] != app.JobStatus("active") {
		t.Errorf("%v", s.got)
	}
	expect("/api/v1/jobs/j1", `"id":"j1","number":"İŞ-001","version":1,"title":"Depo","customer":"Aras","amount_kurus":200,"status":"active","quote":{"id":"q1","number":"TKF-2027-001","rev":3}`,
		`"plan":{"template":"installments","lines":[{"month":"2027-01","amount_kurus":200}]},"opened_by":"Ayşe","opened_on":"2027-01-01","cancelled":null,"actions":{"change_plan":true,"cancel":false}`)
	s.detail.Quote, s.detail.Cancelled = nil, &app.Cancellation{On: day, By: "Can", Reason: "r"}
	expect("/api/v1/jobs/j1", `"quote":null`, `"cancelled":{"on":"2027-01-01","by":"Can","reason":"r"}`)
	s.list = app.List{}
	expect("/api/v1/jobs?view=cancelled", `"months":[],"jobs":[]`)
	if s.got[0] != app.JobStatus("cancelled") {
		t.Errorf("%v", s.got)
	}
}

func TestSessionAndLimits(t *testing.T) {
	s := &stub{}
	h := handler(t, s, &bytes.Buffer{}, 2)
	for _, c := range commands {
		if rec := send(t, h, "", http.MethodPost, c.path, c.body); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d", c.path, rec.Code)
		}
	}
	if s.calls != 0 {
		t.Error("a request without a session reached the service")
	}
	for i := range 4 { // the commands share one allowance, whichever they are
		rec := send(t, h, "u1", http.MethodPost, commands[i].path, commands[i].body)
		if (rec.Code == http.StatusTooManyRequests) != (i >= 2) || i >= 2 && rec.Header().Get("Retry-After") == "" {
			t.Errorf("command %d: %d", i, rec.Code)
		}
		if rec := send(t, h, "u1", http.MethodGet, "/api/v1/jobs/j1", ""); (rec.Code == http.StatusTooManyRequests) != (i >= 2) {
			t.Errorf("detail %d: %d", i, rec.Code)
		}
	}
	if s.calls != 4 {
		t.Errorf("%d calls", s.calls)
	}
	if rec := send(t, h, "u2", http.MethodPost, commands[2].path, commands[2].body); rec.Code != http.StatusOK {
		t.Errorf("another user has an allowance of their own: %d", rec.Code)
	}
}
