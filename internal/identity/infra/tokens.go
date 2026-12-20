package infra

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/id"
)

const tokenBytes = 32 // 256 bits

// Tokens makes opaque session tokens: random secret out, SHA-256 digest stored.
type Tokens struct{}

// New returns a fresh token (URL-safe, no padding) and its digest.
func (Tokens) New() (string, []byte, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("tokens: random: %w", err)
	}
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, Tokens{}.Digest(t), nil
}

// Digest returns the SHA-256 of a token.
func (Tokens) Digest(token string) []byte {
	d := sha256.Sum256([]byte(token))
	return d[:]
}

// IDs generates UUID v7 identifiers.
type IDs struct{}

// New returns a UUID v7 for now.
func (IDs) New(now time.Time) (string, error) { return id.New(now) }
