package domain

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxEmailLen is the longest accepted e-mail address, in characters (RFC 5321).
const MaxEmailLen = 254

// ValidateEmail checks the raw input of a login or a new account: not empty, not longer than
// MaxEmailLen, one address and nothing else. Normalization is a port (the app layer), not here.
func ValidateEmail(s string) error {
	if s == "" || utf8.RuneCountInString(s) > MaxEmailLen {
		return ErrInvalidEmail
	}
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return ErrInvalidEmail
		}
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || addr.Name != "" {
		return ErrInvalidEmail
	}
	at := strings.LastIndex(s, "@")
	if at <= 0 || !strings.Contains(s[at+1:], ".") {
		return ErrInvalidEmail
	}
	return nil
}
