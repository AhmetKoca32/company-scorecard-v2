package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func get(t *testing.T, p Pinger) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	New(p).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil))
	return rec
}

func TestReadyz(t *testing.T) {
	ok := get(t, fakePinger{})
	if ok.Code != http.StatusOK || ok.Body.String() != "ready" {
		t.Fatalf("want 200 ready, got %d %q", ok.Code, ok.Body.String())
	}
	bad := get(t, fakePinger{err: errors.New("dial tcp 10.0.0.5:5432: connection refused (PostgreSQL 16.2)")})
	if bad.Code != http.StatusServiceUnavailable || bad.Body.String() != "not ready" {
		t.Fatalf("want 503 not ready, got %d %q", bad.Code, bad.Body.String())
	}
	for _, leak := range []string{"10.0.0.5", "5432", "refused", "PostgreSQL", "16.2"} {
		if strings.Contains(bad.Body.String(), leak) || strings.Contains(bad.Header().Get("Content-Type")+bad.Header().Get("Server"), leak) {
			t.Fatalf("response leaks %q", leak)
		}
	}
}
