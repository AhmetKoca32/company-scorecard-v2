// Package domain holds customers and quotes: their limits, the quote's visible id, how long it is
// valid, how a list splits by the time left, and which role may do what (spec 0005).
package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Codes of a refused field. The screen turns them into its own sentences.
const (
	CodeRequired = "required"
	CodeTooLong  = "too_long"
	CodeInvalid  = "invalid"
	CodeRange    = "out_of_range"
	CodePast     = "past"
	CodeTooFar   = "too_far"
)

// FieldError says which field was refused and why. It never carries the value.
type FieldError struct{ Field, Code string }

// ValidationError lists every refused field, in the order of the form.
type ValidationError []FieldError

func (v ValidationError) Error() string {
	parts := make([]string, len(v))
	for i, f := range v {
		parts[i] = f.Field + ": " + f.Code
	}
	return "invalid input: " + strings.Join(parts, ", ")
}

func (v ValidationError) orNil() error {
	if len(v) == 0 {
		return nil
	}
	return v
}

func (v *ValidationError) add(field, code string) {
	if code != "" {
		*v = append(*v, FieldError{field, code})
	}
}

// pasted turns tabs and line breaks, which a paste from a spreadsheet brings, into spaces and drops the
// zero-width characters a paste from the web brings. The joiners stay: some scripts and emoji need them.
var pasted = strings.NewReplacer("\r\n", " ", "\t", " ", "\n", " ", "\r", " ", "\u200b", "", "\u2060", "", "\ufeff", "")

// clean returns a text as it is stored: without what a paste brings, and trimmed.
func clean(s string) string { return strings.TrimSpace(pasted.Replace(s)) }

// Invisible reports whether a character draws nothing by itself. strings.TrimSpace and
// unicode.IsControl know none of these; U+2800 is the empty braille pattern.
func Invisible(r rune) bool {
	return r == '\u2800' || unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// blank reports whether a text shows nothing.
func blank(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsSpace(r) && !Invisible(r) })
}

// checkText returns the code of the first rule a cleaned text breaks, or "".
func checkText(s string, required bool, maxLen int) string {
	switch {
	case required && blank(s):
		return CodeRequired
	case strings.ContainsFunc(s, unicode.IsControl) || !utf8.ValidString(s):
		return CodeInvalid
	case utf8.RuneCountInString(s) > maxLen:
		return CodeTooLong
	}
	return ""
}
