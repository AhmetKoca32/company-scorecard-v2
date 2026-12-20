// Package infra implements the identity ports: hashing, e-mail normalization, storage, tokens.
package infra

import (
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// EmailNormalizer folds an address to the form it is stored and compared in: NFKC, then
// language-independent Unicode case folding. The golang.org/x/text version is pinned in go.mod;
// a new Unicode table can change stored forms (docs/conventions.md, Known traps).
type EmailNormalizer struct{}

// Normalize returns the canonical form of an e-mail address.
func (EmailNormalizer) Normalize(email string) string {
	return cases.Fold().String(norm.NFKC.String(strings.TrimSpace(email)))
}
