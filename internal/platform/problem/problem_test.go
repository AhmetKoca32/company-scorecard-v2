package problem

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteShape(t *testing.T) {
	rec := httptest.NewRecorder()
	Write(rec, http.StatusTooManyRequests, "rate-limited", "Too many requests", "slow down", 30)
	if rec.Code != 429 || rec.Header().Get("Content-Type") != "application/problem+json" || rec.Header().Get("Retry-After") != "30" {
		t.Fatalf("bad headers/status: %d %v", rec.Code, rec.Header())
	}
	var b Body
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if b.Type != "/problems/rate-limited" || b.Status != 429 || b.RetryAfterSeconds != 30 {
		t.Fatalf("unexpected body: %+v", b)
	}
}

func TestWriteNoRetryAfter(t *testing.T) {
	rec := httptest.NewRecorder()
	Write(rec, http.StatusUnauthorized, "invalid-credentials", "Unauthorized", "", 0)
	if rec.Header().Get("Retry-After") != "" {
		t.Fatal("unexpected Retry-After")
	}
}
