// Package infra implements the ports of the quotes module: storage, the actor's profile from the
// identity module, the form titles are compared in, and the record of refused attempts.
package infra

import (
	"crypto/sha256"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// TitleKeys folds customer titles so that two spellings of one title give one key.
// Characters that draw nothing do not count: nobody could tell the two customers apart.
type TitleKeys struct{}

// dotless puts the four Turkish i letters on one: Unicode case folding alone keeps "IŞIK" and "ışık",
// or "İZMİR" and "izmir", apart, and people type LIMITED for Limited too. The price is that two titles
// that differ only in ı and i count as one (plan 0005, Q-3).
var dotless = strings.NewReplacer("I", "i", "ı", "i", "İ", "i")

func fold(title string) string {
	seen := strings.Map(func(r rune) rune {
		if domain.Invisible(r) {
			return -1
		}
		return r
	}, title)
	s := strings.Join(strings.Fields(norm.NFKC.String(seen)), " ")
	s = strings.ReplaceAll(dotless.Replace(s), "i\u0307", "i") // a combining dot changes nothing on an i
	return cases.Fold().String(s)
}

// Key returns the SHA-256 of the folded title. NFKC can make a title many times longer; a digest
// keeps the index entry at a fixed size.
func (TitleKeys) Key(title string) []byte {
	sum := sha256.Sum256([]byte(fold(title)))
	return sum[:]
}
