// Package domain holds jobs and their revenue plan: how a contract amount spreads over months, what may
// happen to a job, and which role may do what (spec 0010).
package domain

import "strings"

// Codes of a refused field. The screen turns them into its own sentences.
const (
	CodeRequired  = "required"
	CodeInvalid   = "invalid"
	CodeRange     = "out_of_range"
	CodeTwice     = "repeated"        // the month is in the plan already
	CodeTooThin   = "too_many_months" // less than one lira for a month
	CodeTooLittle = "below_total"     // the lines give less than the contract amount
	CodeTooMuch   = "above_total"
	CodeTooMany   = "too_many"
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

// OrNil gives nil when nothing was refused.
func (v ValidationError) OrNil() error {
	if len(v) == 0 {
		return nil
	}
	return v
}

// Add notes a refused field; an empty code refuses nothing.
func (v *ValidationError) Add(field, code string) {
	if code != "" {
		*v = append(*v, FieldError{field, code})
	}
}
