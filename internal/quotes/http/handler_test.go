package qhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

var today = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

// stub validates like the real service and answers as it is told.
type stub struct {
	err      error
	outcome  app.Outcome
	calls    int
	quote    app.OpenQuoteInput
	customer app.AddCustomerInput
	list     app.List
	change   app.ChangeInput
	revision app.RevisionFields
	closing  app.CloseFields
	quarter  string
	result   app.ChangeResult
	closed   app.ClosedList
}

func (s *stub) Customers(context.Context, app.Actor) ([]app.Customer, error) {
	s.calls++
	return nil, s.err
}

func (s *stub) AddCustomer(_ context.Context, _ app.Actor, in app.AddCustomerInput) (app.CustomerResult, error) {
	s.calls++
	s.customer = in
	if s.err != nil {
		return app.CustomerResult{}, s.err
	}
	return app.CustomerResult{Customer: app.Customer{ID: "c1", CustomerFields: app.CustomerFields{Title: "Aras"}}, Outcome: s.outcome},
		in.Normalized().Validate()
}

func (s *stub) Quotes(ctx context.Context, _ app.Actor) (app.List, error) {
	s.calls++
	if _, ok := ctx.Deadline(); !ok {
		return app.List{}, errors.New("no deadline")
	}
	return s.list, s.err
}

func (s *stub) OpenQuote(_ context.Context, _ app.Actor, in app.OpenQuoteInput) (app.QuoteResult, error) {
	s.calls++
	s.quote = in
	if s.err != nil {
		return app.QuoteResult{}, s.err
	}
	return app.QuoteResult{Quote: app.Quote{ID: "q1", Year: 2027, Seq: 1}, Outcome: s.outcome}, in.Normalized().Validate(today)
}

type ready struct{}

func (ready) Ping(context.Context) error { return nil }

type userKey struct{}

// asUser takes the acting user from a test header, as Auth takes it from a session.
func asUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, r.Header.Get("X-Test-User"))))
	})
}

func actorOf(ctx context.Context) (app.Actor, bool) {
	u, _ := ctx.Value(userKey{}).(string)
	return app.Actor{UserID: u, OrganizationID: "org-1"}, u != ""
}

func handler(t *testing.T, s *stub, logs *bytes.Buffer) http.Handler {
	t.Helper()
	h, err := New(Options{Service: s, Auth: asUser, Actor: actorOf, Writes: ratelimit.New(clock.NewFake(today), 30, time.Minute, 100),
		Details: ratelimit.New(clock.NewFake(today), 60, time.Minute, 100),
		Log:     slog.New(slog.NewTextHandler(logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	return server.New(ready{}, h.Routes)
}

func send(t *testing.T, h http.Handler, user, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Id", "req-0a1b2c3d")
	req.Header.Set("Idempotency-Key", "key-1")
	req.Header.Set("X-Test-User", user)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const goodQuote = `{"customer_id":"c1","title":"Depo","amount_kurus":39500000,"valid_until":"2027-01-31"}`

var endpoints = [][3]string{
	{http.MethodGet, "/api/v1/customers", ""}, {http.MethodPost, "/api/v1/customers", `{"title":"Aras"}`},
	{http.MethodGet, "/api/v1/quotes", ""}, {http.MethodPost, "/api/v1/quotes", goodQuote},
	{http.MethodGet, "/api/v1/quotes/closed", ""}, {http.MethodGet, "/api/v1/quotes/q1", ""},
	{http.MethodPost, "/api/v1/quotes/q1/send", `{"version":0}`}, {http.MethodPost, "/api/v1/quotes/q1/revisions", goodRevision},
	{http.MethodPost, "/api/v1/quotes/q1/close", `{"version":0,"outcome":"won"}`},
}

func TestQuoteFieldErrors(t *testing.T) {
	s := &stub{}
	h := handler(t, s, &bytes.Buffer{})
	for body, want := range map[string]string{
		`{}`: `[{"field":"customer_id","code":"required"},{"field":"title","code":"required"},{"field":"amount_kurus","code":"out_of_range"},{"field":"valid_until","code":"required"}]`,
		strings.Replace(goodQuote, "39500000", "39550", 1):                        `[{"field":"amount_kurus","code":"invalid"}]`,
		strings.Replace(goodQuote, "39500000", "100000000000", 1):                 `[{"field":"amount_kurus","code":"out_of_range"}]`,
		strings.Replace(goodQuote, "2027-01-31", "2026-12-31", 1):                 `[{"field":"valid_until","code":"past"}]`,
		strings.Replace(goodQuote, "2027-01-31", "2029-01-02", 1):                 `[{"field":"valid_until","code":"too_far"}]`,
		strings.Replace(goodQuote, "Depo", `a\u0000b`, 1):                         `[{"field":"title","code":"invalid"}]`,
		strings.Replace(goodQuote, `"Depo"`, `"`+strings.Repeat("ş", 201)+`"`, 1): `[{"field":"title","code":"too_long"}]`,
	} {
		rec := send(t, h, "u1", http.MethodPost, "/api/v1/quotes", body)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"errors":`+want) || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%.80s: %d %s, want %s", body, rec.Code, rec.Body, want)
		}
	}
	rec := send(t, h, "u1", http.MethodPost, "/api/v1/customers", `{"title":" ","email":"x"}`)
	if want := `"errors":[{"field":"title","code":"required"},{"field":"email","code":"invalid"}]`; rec.Code != 422 || !strings.Contains(rec.Body.String(), want) {
		t.Errorf("customer: %d %s", rec.Code, rec.Body)
	}
	for _, body := range []string{`{`, `[]`, `{"amount_kurus":1.5}`, `{"amount_kurus":"1"}`, `{"title":"` + strings.Repeat("x", 70<<10) + `"}`} {
		if rec := send(t, h, "u1", http.MethodPost, "/api/v1/quotes", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%.40s: want 400, got %d", body, rec.Code)
		}
	}
}

func TestOutcomesOnTheWire(t *testing.T) {
	for _, c := range []struct {
		outcome                 app.Outcome
		status                  int
		wantCustomer, wantQuote string
	}{
		{app.Created, 201, `{"id":"c1","title":"Aras"`, `{"id":"q1","number":"TKF-2027-001"}`},
		{app.Repeated, 200, `{"id":"c1","title":"Aras"`, `{"id":"q1","number":"TKF-2027-001"}`},
		{app.SavedEarlier, 409, `"type":"/problems/already-saved"`, `"quote":{"id":"q1","number":"TKF-2027-001"}`},
		{app.TitleTaken, 409, `"type":"/problems/title-taken"`, ""},
	} {
		s := &stub{outcome: c.outcome}
		h := handler(t, s, &bytes.Buffer{})
		rec := send(t, h, "u1", http.MethodPost, "/api/v1/customers", `{"title":"Aras","tags":["a"]}`)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.wantCustomer) || !strings.Contains(rec.Body.String(), `"title":"Aras"`) {
			t.Errorf("customer %d: %d %s", c.outcome, rec.Code, rec.Body)
		}
		if s.customer.RequestKey != "key-1" || len(s.customer.Tags) != 1 {
			t.Errorf("the service got %+v", s.customer)
		}
		if c.wantQuote == "" {
			continue
		}
		rec = send(t, h, "u1", http.MethodPost, "/api/v1/quotes", goodQuote)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.wantQuote) || s.quote.RequestKey != "key-1" || s.quote.Amount != 39_500_000 {
			t.Errorf("quote %d: %d %s for %+v", c.outcome, rec.Code, rec.Body, s.quote)
		}
	}
}

func TestEmptyListsAreNotNull(t *testing.T) {
	h := handler(t, &stub{}, &bytes.Buffer{})
	for path, want := range map[string]string{"/api/v1/customers": `{"customers":[]}`, "/api/v1/quotes": `"quotes":[]`} {
		rec := send(t, h, "u1", http.MethodGet, path, "")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) || rec.Header().Get("Cache-Control") != "no-store" || !json.Valid(rec.Body.Bytes()) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestErrorsOnTheWire(t *testing.T) {
	for err, want := range map[error]int{
		app.ErrForbidden: 403, app.ErrActorUnknown: 401, app.ErrBadRequestKey: 400, app.ErrCustomerNotFound: 404,
		app.ErrQuoteNotFound: 404, app.ErrQuoteChanged: 409, app.ErrInvalidTransition: 409, app.ErrBadQuarter: 400,
		errors.New("dial tcp 10.0.0.5"): 500,
	} {
		var logs bytes.Buffer
		h := handler(t, &stub{err: err}, &logs)
		for _, e := range endpoints {
			rec := send(t, h, "u1", e[0], e[1], e[2])
			if rec.Code != want || rec.Header().Get("Content-Type") != "application/problem+json" || strings.Contains(rec.Body.String(), "10.0.0.5") {
				t.Errorf("%s %s with %v: %d %s", e[0], e[1], err, rec.Code, rec.Body)
			}
		}
		for _, part := range []string{"request_id=req-0a1b2c3d", "tenant_id=org-1"} {
			if want == 500 && strings.Count(logs.String(), part) != len(endpoints) {
				t.Errorf("each failure is logged with %s: %s", part, logs.String())
			}
		}
	}
}

func TestEveryEndpointNeedsASession(t *testing.T) {
	s := &stub{}
	h := handler(t, s, &bytes.Buffer{})
	for _, e := range endpoints {
		if rec := send(t, h, "", e[0], e[1], e[2]); rec.Code != http.StatusUnauthorized || s.calls != 0 {
			t.Errorf("%s %s: %d after %d calls", e[0], e[1], rec.Code, s.calls)
		}
	}
	good := Options{Service: s, Auth: asUser, Actor: actorOf, Writes: ratelimit.New(clock.Real{}, 1, time.Minute, 1), Details: ratelimit.New(clock.Real{}, 1, time.Minute, 1)}
	if _, err := New(good); err != nil {
		t.Fatal(err)
	}
	for name, cut := range map[string]func(*Options){
		"service": func(o *Options) { o.Service = nil }, "auth": func(o *Options) { o.Auth = nil },
		"actor": func(o *Options) { o.Actor = nil }, "limiter": func(o *Options) { o.Writes = nil }, "detail limiter": func(o *Options) { o.Details = nil },
	} {
		o := good
		cut(&o)
		if _, err := New(o); err == nil {
			t.Errorf("a handler without its %s must not be built", name)
		}
	}
}

func TestWriteRateLimit(t *testing.T) {
	s := &stub{}
	h := handler(t, s, &bytes.Buffer{})
	for i := range 30 {
		if rec := send(t, h, "u1", http.MethodPost, "/api/v1/quotes", goodQuote); rec.Code != http.StatusCreated {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
	rec := send(t, h, "u1", http.MethodPost, "/api/v1/quotes", goodQuote)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || s.calls != 30 {
		t.Fatalf("the 31st: %d after %d calls", rec.Code, s.calls)
	}
	if rec := send(t, h, "u2", http.MethodPost, "/api/v1/quotes", goodQuote); rec.Code != http.StatusCreated {
		t.Errorf("another user is not affected: %d", rec.Code)
	}
	if rec := send(t, h, "u1", http.MethodPost, "/api/v1/customers", `{"title":"Aras"}`); rec.Code != http.StatusCreated {
		t.Errorf("each endpoint has its own allowance: %d", rec.Code)
	}
	if rec := send(t, h, "u1", http.MethodGet, "/api/v1/quotes", ""); rec.Code != http.StatusOK {
		t.Errorf("reading is not limited: %d", rec.Code)
	}
}
