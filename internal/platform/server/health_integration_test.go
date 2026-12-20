//go:build integration

package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
)

func readyz(t *testing.T, srv *httptest.Server) (int, string, http.Header) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/readyz", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

// TestIntegrationReadyz: 200 with a live database, 503 after it is stopped,
// and neither response leaks version, address or error text.
func TestIntegrationReadyz(t *testing.T) {
	inst := pg.Start(t)
	pool, err := db.Open(t.Context(), inst.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	srv := httptest.NewServer(server.New(pool))
	defer srv.Close()

	if code, body, _ := readyz(t, srv); code != http.StatusOK || body != "ready" {
		t.Fatalf("want 200 ready, got %d %q", code, body)
	}
	inst.Stop(t)
	code, body, hdr := readyz(t, srv)
	if code != http.StatusServiceUnavailable || body != "not ready" {
		t.Fatalf("want 503 not ready, got %d %q", code, body)
	}
	all := body + hdr.Get("Content-Type") + hdr.Get("Server")
	for _, leak := range []string{"postgres", "PostgreSQL", "127.0.0.1", "localhost", "refused", "5432", "16"} {
		if strings.Contains(all, leak) {
			t.Fatalf("response leaks %q: %q", leak, all)
		}
	}
}
