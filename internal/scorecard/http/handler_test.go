package schttp

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
)

type fakeService struct {
	res   app.Result
	err   error
	calls int
}

func (f *fakeService) Get(ctx context.Context, _ app.Viewer) (app.Result, error) {
	f.calls++
	if _, ok := ctx.Deadline(); !ok {
		return app.Result{}, errors.New("no deadline")
	}
	return f.res, f.err
}

type fixedHeader app.Header

func (f fixedHeader) Header(context.Context, app.Viewer) (app.Header, error) {
	return app.Header(f), nil
}

type pipeline app.OpenQuotes

func (p pipeline) OpenQuotes(context.Context, string) (app.OpenQuotes, error) {
	return app.OpenQuotes(p), nil
}

type ready struct{}

func (ready) Ping(context.Context) error { return nil }

func pass(h http.Handler) http.Handler { return h }

func signedIn(context.Context) (app.Viewer, bool) {
	return app.Viewer{UserID: "u1", OrganizationID: "org-1"}, true
}

func serve(t *testing.T, o Options) *httptest.ResponseRecorder {
	t.Helper()
	h, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/scorecard", nil)
	req.Header.Set("X-Request-Id", "req-0a1b2c3d")
	rec := httptest.NewRecorder()
	server.New(ready{}, h.Routes).ServeHTTP(rec, req)
	return rec
}

func TestScorecardBody(t *testing.T) {
	// the real query over a fixed header and clock
	svc := app.NewService(fixedHeader{UserName: "Ayşe", Role: "sales", OrganizationName: "Acme"}, pipeline{},
		clock.NewFake(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)), nil)
	rec := serve(t, Options{Service: svc, Auth: pass, Viewer: signedIn})
	want := `{"user":{"name":"Ayşe","role":"sales"},"organization":{"name":"Acme"},` +
		`"period":{"year":2027,"quarter":1,"month":"2027-01"},` +
		`"heroes":{"quarter_target":null,"open_quotes":null,"month_net":null,"overdue":null},` +
		`"target_chart":[],"overdue_collections":[],"expense_breakdown":[]}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Fatalf("got %d %s\nwant %s", rec.Code, got, want)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("headers = %v", rec.Header())
	}
}

func TestScorecardBodyWithOpenQuotes(t *testing.T) {
	svc := app.NewService(fixedHeader{Role: "sales"}, pipeline{TotalKurus: 185_500_000, Count: 3}, clock.NewFake(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)), nil)
	rec := serve(t, Options{Service: svc, Auth: pass, Viewer: signedIn})
	want := `"heroes":{"quarter_target":null,"open_quotes":{"total_kurus":185500000,"count":3},"month_net":null,"overdue":null}`
	if !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("want %s in %s", want, rec.Body)
	}
}

func TestScorecardWithoutViewerIs401(t *testing.T) {
	svc := &fakeService{}
	none := func(context.Context) (app.Viewer, bool) { return app.Viewer{}, false }
	if rec := serve(t, Options{Service: svc, Auth: pass, Viewer: none}); rec.Code != http.StatusUnauthorized || svc.calls != 0 {
		t.Fatalf("no session: got %d after %d calls, want 401 and none", rec.Code, svc.calls)
	}
	stop := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	}
	if rec := serve(t, Options{Service: svc, Auth: stop, Viewer: signedIn}); rec.Code != http.StatusUnauthorized || svc.calls != 0 {
		t.Fatalf("the route must sit behind Auth: got %d after %d calls", rec.Code, svc.calls)
	}
	for _, o := range []Options{{Auth: pass, Viewer: signedIn}, {Service: svc, Viewer: signedIn}, {Service: svc, Auth: pass}} {
		if _, err := New(o); err == nil {
			t.Error("a handler with a missing part must not be built")
		}
	}
}

func TestScorecardErrors(t *testing.T) {
	for err, want := range map[error]int{
		app.ErrForbidden: http.StatusForbidden, app.ErrViewerUnknown: http.StatusUnauthorized,
		errors.New("dial tcp 10.0.0.5"): http.StatusInternalServerError,
	} {
		rec := serve(t, Options{Service: &fakeService{err: err}, Auth: pass, Viewer: signedIn, Log: slog.New(slog.DiscardHandler)})
		if rec.Code != want || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%v: got %d, want %d", err, rec.Code, want)
		}
		if strings.Contains(rec.Body.String(), "10.0.0.5") {
			t.Errorf("the answer leaks the cause: %s", rec.Body)
		}
	}
}

func TestScorecardErrorLogCarriesRequestAndTenant(t *testing.T) {
	var logs bytes.Buffer
	rec := serve(t, Options{Service: &fakeService{err: errors.New("boom")}, Auth: pass, Viewer: signedIn,
		Log: slog.New(slog.NewTextHandler(&logs, nil))})
	if rec.Header().Get("X-Request-Id") != "req-0a1b2c3d" {
		t.Fatalf("response id = %q", rec.Header().Get("X-Request-Id"))
	}
	for _, want := range []string{"request_id=req-0a1b2c3d", "tenant_id=org-1", "err=boom"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("the error line must carry %s: %s", want, logs.String())
		}
	}
}

func TestScorecardDeadlineCoversAuth(t *testing.T) {
	var left time.Duration
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if d, ok := r.Context().Deadline(); ok {
				left = time.Until(d)
			}
			next.ServeHTTP(w, r)
		})
	}
	serve(t, Options{Service: &fakeService{}, Auth: auth, Viewer: signedIn})
	if left <= 0 || left > timeout {
		t.Fatalf("the session lookup must run under the request's deadline, had %v left", left)
	}
}
