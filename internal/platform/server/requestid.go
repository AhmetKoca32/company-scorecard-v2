package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
)

// RequestIDHeader carries the request id both ways.
const RequestIDHeader = "X-Request-Id"

// The id doubles as the support code a user reads out, so a client may choose it (it can then show
// one even when no answer arrives). Only this exact shape is accepted: anything else would let a
// client write text of its own into the log.
var requestIDShape = regexp.MustCompile(`\Areq-[0-9a-f]{8}\z`)

type requestIDKey struct{}

// RequestID returns the id of the request ctx belongs to, or "" outside a request.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func newRequestID() string {
	var b [4]byte
	_, _ = rand.Read(b[:]) // never fails (crypto/rand)
	return "req-" + hex.EncodeToString(b[:])
}

// statusRecorder remembers the status code a handler sent.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the real writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// requestID gives every request an id, returns it in the response header, keeps it in the context
// and writes one log line per request with it. The line names the matched route, never the raw path
// or the query: a path may carry a user id or, later, a public quote token (docs/security.md). It
// runs outside authentication, so it cannot name the tenant.
func requestID(clk clock.Clock, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !requestIDShape.MatchString(id) {
			id = newRequestID()
		}
		w.Header().Set(RequestIDHeader, id)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		rec := &statusRecorder{ResponseWriter: w}
		start := clk.Now()
		returned := false
		// Deferred, so a panicking handler leaves its line too: the user is shown this id. The panic
		// itself goes on to net/http, which logs it and drops the connection.
		defer func() {
			route := r.Pattern // the mux sets it on the request it was given
			if route == "GET /readyz" {
				return // probes would drown the log
			}
			if route == "" {
				route = "unmatched"
			}
			if rec.status == 0 {
				rec.status = http.StatusOK
				if !returned {
					rec.status = http.StatusInternalServerError
				}
			}
			slog.InfoContext(r.Context(), "request", "request_id", id, "method", r.Method, "route", route,
				"status", rec.status, "duration_ms", clk.Now().Sub(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
		returned = true
	})
}
