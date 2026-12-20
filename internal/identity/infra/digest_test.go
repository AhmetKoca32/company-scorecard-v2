package infra

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"testing"
)

var digestForm = regexp.MustCompile(`^[0-9a-f]{32}$`)

func TestDigesterIsKeyedStableAndShort(t *testing.T) {
	a := NewDigester([]byte("0123456789abcdef0123456789abcdef"))
	b := NewDigester([]byte("fedcba9876543210fedcba9876543210"))
	got := a.Digest("ali@example.com")
	if !digestForm.MatchString(got) {
		t.Fatalf("want 32 hex characters, got %q", got)
	}
	if got != a.Digest("ali@example.com") {
		t.Fatal("the digest must be stable")
	}
	if got == a.Digest("veli@example.com") {
		t.Fatal("different addresses must differ")
	}
	if got == b.Digest("ali@example.com") {
		t.Fatal("the digest must depend on the key: a plain hash falls to a dictionary of addresses")
	}
	// Independent reference: first 16 bytes of HMAC-SHA256.
	m := hmac.New(sha256.New, []byte("0123456789abcdef0123456789abcdef"))
	m.Write([]byte("ali@example.com"))
	if want := hex.EncodeToString(m.Sum(nil)[:16]); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
