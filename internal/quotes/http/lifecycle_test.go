package qhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

func (s *stub) QuoteDetail(context.Context, app.Actor, string) (app.Detail, error) {
	s.calls++
	return s.result.Detail, s.err
}

func (s *stub) SendQuote(_ context.Context, _ app.Actor, in app.ChangeInput) (app.ChangeResult, error) {
	s.calls++
	s.change = in
	return s.result, s.err
}

func (s *stub) ReviseQuote(_ context.Context, _ app.Actor, in app.ChangeInput, f app.RevisionFields) (app.ChangeResult, error) {
	s.calls++
	s.change, s.revision = in, f
	if s.err != nil {
		return app.ChangeResult{}, s.err
	}
	return s.result, f.Normalized().Validate(today)
}

func (s *stub) CloseQuote(_ context.Context, _ app.Actor, in app.ChangeInput, f app.CloseFields) (app.ChangeResult, error) {
	s.calls++
	s.change, s.closing = in, f
	if s.err != nil {
		return app.ChangeResult{}, s.err
	}
	return s.result, f.Normalized().Validate()
}

func (s *stub) ClosedQuotes(_ context.Context, _ app.Actor, quarter string) (app.ClosedList, error) {
	s.calls++
	s.quarter = quarter
	return s.closed, s.err
}

const (
	goodRevision = `{"version":2,"amount_kurus":35000000,"valid_until":"2027-02-10","note":"indirim"}`
	revisions    = "/api/v1/quotes/q1/revisions"
	closing      = "/api/v1/quotes/q1/close"
)

func TestLifecycleFieldErrors(t *testing.T) {
	s := &stub{}
	h := handler(t, s, &bytes.Buffer{})
	long := strings.Repeat("ş", 501)
	for _, c := range []struct{ path, body, want string }{
		{revisions, `{"version":0}`, `[{"field":"amount_kurus","code":"out_of_range"},{"field":"valid_until","code":"required"},{"field":"note","code":"required"}]`},
		{revisions, strings.Replace(goodRevision, "35000000", "35050", 1), `[{"field":"amount_kurus","code":"invalid"}]`},
		{revisions, strings.Replace(goodRevision, "35000000", "100000000000", 1), `[{"field":"amount_kurus","code":"out_of_range"}]`},
		{revisions, strings.Replace(goodRevision, "2027-02-10", "2026-12-31", 1), `[{"field":"valid_until","code":"past"}]`},
		{revisions, strings.Replace(goodRevision, "2027-02-10", "2029-01-02", 1), `[{"field":"valid_until","code":"too_far"}]`},
		{revisions, strings.Replace(goodRevision, "indirim", long, 1), `[{"field":"note","code":"too_long"}]`},
		{closing, `{"version":0}`, `[{"field":"outcome","code":"required"}]`},
		{closing, `{"version":0,"outcome":"lost"}`, `[{"field":"reason","code":"required"}]`},
		{closing, `{"version":0,"outcome":"lost","reason":"weather"}`, `[{"field":"reason","code":"invalid"}]`},
		{closing, `{"version":0,"outcome":"lost","reason":"other","note":" "}`, `[{"field":"note","code":"required"}]`},
		{closing, `{"version":0,"outcome":"won","reason":"price"}`, `[{"field":"reason","code":"invalid"}]`},
		{closing, `{"version":0,"outcome":"abandoned","reason":"price"}`, `[{"field":"reason","code":"invalid"}]`},
		{closing, `{"version":0,"outcome":"won","note":"` + long + `"}`, `[{"field":"note","code":"too_long"}]`},
	} {
		rec := send(t, h, "u1", http.MethodPost, c.path, c.body)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"errors":`+c.want) {
			t.Errorf("%.90s: %d %s, want %s", c.body, rec.Code, rec.Body, c.want)
		}
	}
	before := s.calls
	for _, path := range []string{"/api/v1/quotes/q1/send", revisions, closing} {
		for _, body := range []string{`{}`, `{"version":null}`, `{"version":"1"}`, `{`} {
			if rec := send(t, h, "u1", http.MethodPost, path, body); rec.Code != http.StatusBadRequest {
				t.Errorf("%s %s: want 400, got %d", path, body, rec.Code)
			}
		}
	}
	if s.calls != before {
		t.Error("a request without the version it acts on must not reach the service")
	}
}

func TestChangesOnTheWire(t *testing.T) {
	on := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	quote := app.Quote{ID: "q1", Title: "Depo", Year: 2027, Seq: 1, Rev: 2, CustomerTitle: "Aras", Amount: 35_000_000, Status: "lost", Version: 5, ValidUntil: on}
	s := &stub{result: app.ChangeResult{Change: app.Change{Operation: "revise", Rev: 1}, Detail: app.Detail{Quote: quote, OpenedOn: today, StatusSince: on,
		Responsible: "Ayşe", DaysLeft: 4,
		Revisions: []app.RevisionRow{{Revision: app.Revision{Rev: 2, Amount: 35_000_000, ValidUntil: on, Note: "indirim"}, Author: "Can", On: on}, {Revision: app.Revision{Amount: 1, ValidUntil: on}, Author: "Ayşe", On: today}},
		Closing:   &app.Closing{Change: app.Change{To: "lost", Reason: "price"}, By: "Can", On: on}}}}
	h := handler(t, s, &bytes.Buffer{})
	rec := send(t, h, "u1", http.MethodPost, revisions, goodRevision)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), `{"change":{"operation":"revise","rev":1},"quote":{`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if s.change != (app.ChangeInput{QuoteID: "q1", Version: 2, RequestKey: "key-1"}) || s.revision != (app.RevisionFields{Amount: 35_000_000, ValidUntil: "2027-02-10", Note: "indirim"}) {
		t.Errorf("the service got %+v %+v", s.change, s.revision)
	}
	for _, want := range []string{`"id":"q1","number":"TKF-2027-001","version":5,"rev":2`, `"status":"lost","days_left":null,"responsible":"Ayşe","opened_on":"2027-01-01","status_since":"2027-01-05"`,
		`{"rev":2,"amount_kurus":35000000,"valid_until":"2027-01-05","note":"indirim","author":"Can","added_on":"2027-01-05"}`, `"note":null,"author":"Ayşe"`,
		`"closing":{"outcome":"lost","on":"2027-01-05","reason":"price","note":null,"by":"Can"}`, `"undone":null,"job":null,"actions":{"send":false,"revise":false,"outcomes":[],"open_job":false,"undo_win":false}`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("want %s in %s", want, rec.Body)
		}
	}
	send(t, h, "u1", http.MethodPost, closing, `{"version":0,"outcome":"lost","reason":"price","note":"n"}`)
	if s.closing != (app.CloseFields{Outcome: "lost", Reason: "price", Note: "n"}) || s.change.Version != 0 {
		t.Errorf("the service got %+v %+v", s.change, s.closing)
	}
	s.result.Detail.Status, s.result.Detail.Outcomes, s.result.Detail.MaySend = "revising", []app.QuoteStatus{"lost"}, true
	if rec := send(t, h, "u1", http.MethodGet, "/api/v1/quotes/q1", ""); !strings.Contains(rec.Body.String(), `"days_left":4`) || !strings.Contains(rec.Body.String(), `"closing":null,"undone":null,"job":null,"actions":{"send":true,"revise":false,"outcomes":["lost"],"open_job":false,"undo_win":false}`) {
		t.Errorf("an open quote: %s", rec.Body)
	}
}

func TestClosedListOnTheWire(t *testing.T) {
	s := &stub{closed: app.ClosedList{Quarter: app.Quarter{Year: 2027, N: 1}, Quarters: []app.Quarter{{Year: 2027, N: 1}, {Year: 2026, N: 4}}}}
	h := handler(t, s, &bytes.Buffer{})
	rec := send(t, h, "u1", http.MethodGet, "/api/v1/quotes/closed?quarter=2026-Q4", "")
	if rec.Code != 200 || s.quarter != "2026-Q4" || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("%d, asked for %q", rec.Code, s.quarter)
	}
	for _, want := range []string{`"quarter":"2027-Q1","quarters":["2027-Q1","2026-Q4"]`, `"win_rate":null,"quotes":[]`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("want %s in %s", want, rec.Body)
		}
	}
	s.closed.Rate = &app.WinRate{ByCount: 75}
	if rec := send(t, h, "u1", http.MethodGet, "/api/v1/quotes/closed", ""); s.quarter != "" || !strings.Contains(rec.Body.String(), `"win_rate":{"by_count":75,"by_amount":0}`) {
		t.Errorf("asked for %q: %s", s.quarter, rec.Body)
	}
}

// AC-21: past the allowance a request does not reach the service, so it writes no event.
func TestDetailRateLimit(t *testing.T) {
	s := &stub{err: app.ErrQuoteNotFound}
	h := handler(t, s, &bytes.Buffer{})
	for i := range 60 {
		if rec := send(t, h, "u1", http.MethodGet, "/api/v1/quotes/q1", ""); rec.Code != http.StatusNotFound {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
	if rec := send(t, h, "u1", http.MethodGet, "/api/v1/quotes/q2", ""); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || s.calls != 60 {
		t.Fatalf("the 61st: %d after %d calls", rec.Code, s.calls)
	}
	if rec := send(t, h, "u2", http.MethodGet, "/api/v1/quotes/q1", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another user is not affected: %d", rec.Code)
	}
	s.err = nil
	if rec := send(t, h, "u1", http.MethodPost, "/api/v1/quotes/q1/send", `{"version":0}`); rec.Code != http.StatusOK {
		t.Errorf("the changes have an allowance of their own: %d", rec.Code)
	}
}

func TestChangeRateLimit(t *testing.T) {
	s := &stub{}
	h := handler(t, s, &bytes.Buffer{})
	paths := []struct{ path, body string }{{"/api/v1/quotes/q1/send", `{"version":0}`}, {revisions, goodRevision}, {closing, `{"version":0,"outcome":"won"}`}}
	for i := range 30 { // the three together
		if rec := send(t, h, "u1", http.MethodPost, paths[i%3].path, paths[i%3].body); rec.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
	for _, p := range paths {
		if rec := send(t, h, "u1", http.MethodPost, p.path, p.body); rec.Code != http.StatusTooManyRequests || s.calls != 30 {
			t.Errorf("%s past the allowance: %d after %d calls", p.path, rec.Code, s.calls)
		}
	}
	if rec := send(t, h, "u2", http.MethodPost, paths[0].path, paths[0].body); rec.Code != http.StatusOK {
		t.Errorf("another user is not affected: %d", rec.Code)
	}
	if rec := send(t, h, "u1", http.MethodPost, "/api/v1/quotes", goodQuote); rec.Code != http.StatusCreated {
		t.Errorf("opening a quote has an allowance of its own: %d", rec.Code)
	}
}

// 0010/AC-15
func TestJobAndUndoOnTheWire(t *testing.T) {
	s := &stub{result: app.ChangeResult{Detail: app.Detail{Undone: &app.Closing{Change: app.Change{Note: "yanlış"}, By: "Can", On: today},
		Job: &app.JobRef{ID: "j1", Number: "İŞ-001", Version: 3}, MayOpenJob: true, MayUndoWin: true}}}
	rec := send(t, handler(t, s, &bytes.Buffer{}), "u1", http.MethodGet, "/api/v1/quotes/q1", "")
	for _, want := range []string{`"undone":{"on":"2027-01-01","by":"Can","reason":"yanlış"}`, `"job":{"id":"j1","number":"İŞ-001","version":3}`, `"open_job":true,"undo_win":true`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("want %s in %s", want, rec.Body)
		}
	}
}
