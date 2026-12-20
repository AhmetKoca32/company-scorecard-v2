package infra

import (
	"bytes"
	"testing"
)

func TestTokensAre256BitUniqueAndDigested(t *testing.T) {
	var tk Tokens
	a, da, err := tk.New()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := tk.New()
	if len(a) != 43 || a == b {
		t.Fatalf("want 43-char unique tokens, got %q %q", a, b)
	}
	if len(da) != 32 || !bytes.Equal(da, tk.Digest(a)) || bytes.Equal(da, tk.Digest(b)) {
		t.Fatal("digest must be the SHA-256 of the token")
	}
}
