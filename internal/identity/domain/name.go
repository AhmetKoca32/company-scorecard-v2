package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxNameLen is the longest user name in characters (migration 0002 enforces the same).
const MaxNameLen = 200

// ValidateName trims a user's display name and checks it: 1 to MaxNameLen characters, no control
// characters. The trimmed name is returned.
func ValidateName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > MaxNameLen {
		return "", ErrInvalidName
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", ErrInvalidName
		}
	}
	return s, nil
}
