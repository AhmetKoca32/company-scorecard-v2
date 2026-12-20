package domain

import "unicode/utf8"

// Password length limits in characters (spec 0002).
const (
	MinPasswordLen = 12
	MaxPasswordLen = 128
)

// ValidateLoginPassword checks a password presented at login: not empty, not longer than
// MaxPasswordLen. Its strength is not judged here, only its size.
func ValidateLoginPassword(p string) error {
	if p == "" || utf8.RuneCountInString(p) > MaxPasswordLen {
		return ErrInvalidPassword
	}
	return nil
}

// ValidateNewPassword checks a password chosen for a new account: MinPasswordLen to MaxPasswordLen.
func ValidateNewPassword(p string) error {
	n := utf8.RuneCountInString(p)
	if n < MinPasswordLen || n > MaxPasswordLen {
		return ErrInvalidPassword
	}
	return nil
}
