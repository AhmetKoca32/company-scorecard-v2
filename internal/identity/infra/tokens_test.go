package infra

import (
	"bytes"
	"encoding/hex"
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

// TestDigestIsSHA256 pins the stored form against an independent vector (FIPS 180 "abc"), so the
// digest cannot quietly become something weaker or the token itself (ADR 0003).
func TestDigestIsSHA256(t *testing.T) {
	got := hex.EncodeToString(Tokens{}.Digest("abc"))
	if want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; got != want {
		t.Fatalf("Digest(\"abc\") = %s, want %s", got, want)
	}
}
