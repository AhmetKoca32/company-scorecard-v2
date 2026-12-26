package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// captureLog sends the default logger to a buffer until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&b, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &b
}

func TestRequestIDIsKeptWhenValidAndReplacedWhenNot(t *testing.T) {
	captureLog(t)
	var seen string
	h := New(fakePinger{}, func(mux *http.ServeMux) {
		mux.HandleFunc("GET /x", func(_ http.ResponseWriter, r *http.Request) { seen = RequestID(r.Context()) })
	})
	send := func(id string) string {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil)
		if id != "" {
			req.Header.Set("X-Request-Id", id)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		got := rec.Header().Get("X-Request-Id")
		if got != seen {
			t.Errorf("the response says %q, the handler saw %q", got, seen)
		}
		return got
	}
	if got := send("req-0a1b2c3d"); got != "req-0a1b2c3d" {
		t.Errorf("a valid id is kept, got %q", got)
	}
	shape := regexp.MustCompile(`^req-[0-9a-f]{8}$`)
	made := map[string]bool{}
	for _, bad := range []string{"", "req-0A1B2C3D", "req-0a1b2c3", "req-0a1b2c3d4", "0a1b2c3d", "req-0a1b2c3d\n", "req-0a1b2c3d evil=1", "<script>"} {
		got := send(bad)
		if got == bad || !shape.MatchString(got) {
			t.Errorf("%q must be replaced by a fresh id, got %q", bad, got)
		}
		if made[got] {
			t.Errorf("the id %q was given out twice", got)
		}
		made[got] = true
	}
	if RequestID(t.Context()) != "" {
		t.Error("outside a request there is no id")
	}
}

func TestRequestLogCarriesTheResponseID(t *testing.T) {
	logs := captureLog(t)
	h := New(fakePinger{}, func(mux *http.ServeMux) {
		mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
			switch r.PathValue("id") {
			case "secret-500":
				w.WriteHeader(http.StatusInternalServerError)
			case "secret-503":
				w.WriteHeader(http.StatusServiceUnavailable)
			case "secret-body":
				_, _ = w.Write([]byte("ok"))
			}
		})
	})
	for _, c := range []struct {
		path, route string
		status      int
	}{
		{"/items/secret-500?token=secret", "GET /items/{id}", 500},
		{"/items/secret-503", "GET /items/{id}", 503},
		{"/items/secret-body", "GET /items/{id}", 200},
		{"/items/secret-silent", "GET /items/{id}", 200},
		{"/nowhere/secret", "unmatched", 404},
	} {
		logs.Reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, c.path, nil))
		var line struct {
			RequestID string `json:"request_id"`
			Method    string `json:"method"`
			Route     string `json:"route"`
			Status    int    `json:"status"`
		}
		if n := strings.Count(logs.String(), "\n"); n != 1 {
			t.Fatalf("%s: want one log line, got %d: %s", c.path, n, logs)
		}
		if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		if id := rec.Header().Get("X-Request-Id"); id == "" || line.RequestID != id {
			t.Errorf("%s: the log says %q, the response %q", c.path, line.RequestID, id)
		}
		if line.Route != c.route || line.Status != c.status || rec.Code != c.status || line.Method != "GET" {
			t.Errorf("%s: logged %+v, answered %d", c.path, line, rec.Code)
		}
		if strings.Contains(logs.String(), "secret") {
			t.Errorf("the raw path or query reached the log: %s", logs)
		}
	}
	logs.Reset()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil))
	if logs.Len() != 0 {
		t.Errorf("probes are not logged: %s", logs)
	}
}

func TestRequestLogSurvivesAPanic(t *testing.T) {
	logs := captureLog(t)
	h := New(fakePinger{}, func(mux *http.ServeMux) {
		mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/boom", nil)
	req.Header.Set("X-Request-Id", "req-0a1b2c3d")
	func() {
		defer func() {
			if got := recover(); got != "boom" {
				t.Errorf("the panic must go on to net/http, got %v", got)
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), req)
	}()
	for _, want := range []string{`"request_id":"req-0a1b2c3d"`, `"route":"GET /boom"`, `"status":500`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("the line of a panicking request must carry %s: %s", want, logs)
		}
	}
}
