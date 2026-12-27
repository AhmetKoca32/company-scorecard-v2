package domain

import (
	"fmt"
	"time"
)

// QuoteStatus is the state of a quote.
type QuoteStatus string

// StatusDraft is the state a quote opens in. The quote life cycle adds the others.
const StatusDraft QuoteStatus = "draft"

// OpenStatuses are the states of a quote that is not concluded: they make up the open pipeline.
var OpenStatuses = []QuoteStatus{StatusDraft}

// DefaultValidDays is how far ahead the form offers the last valid day.
const DefaultValidDays = 30

// DateLayout is how a day is written on the wire.
const DateLayout = time.DateOnly

// Number is the id people see: TKF-2027-001, and TKF-2027-1000 after 999.
func Number(year, seq int) string { return fmt.Sprintf("TKF-%04d-%03d", year, seq) }

// QuoteFields is what a user enters to open a quote. ValidUntil is a day as YYYY-MM-DD.
type QuoteFields struct {
	CustomerID string
	Title      string
	Amount     Money
	ValidUntil string
}

// Normalized returns the fields as they are stored.
func (q QuoteFields) Normalized() QuoteFields {
	q.Title = clean(q.Title)
	return q
}

// Validate checks normalized fields against today, the organization's own date (DayOf).
func (q QuoteFields) Validate(today time.Time) error {
	var v ValidationError
	if q.CustomerID == "" {
		v.add("customer_id", CodeRequired)
	}
	v.add("title", checkText(q.Title, true, MaxTitleLen))
	v.add("amount_kurus", checkAmount(q.Amount))
	v.add("valid_until", checkValidUntil(q.ValidUntil, today))
	return v.orNil()
}

func checkValidUntil(s string, today time.Time) string {
	if s == "" {
		return CodeRequired
	}
	d, err := time.Parse(DateLayout, s)
	switch {
	case err != nil:
		return CodeInvalid
	case d.Before(today):
		return CodePast
	case d.After(LastValidUntil(today)):
		return CodeTooFar
	}
	return ""
}

// DayOf is the calendar date of an instant in loc, held as midnight UTC so that days subtract evenly.
func DayOf(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// LastValidUntil is the latest last-valid day a quote opened today may have: the same date two years
// on. 29 February has no such date and gives the 28th (AddDate alone would give 1 March).
func LastValidUntil(today time.Time) time.Time {
	d := today.AddDate(2, 0, 0)
	if d.Month() != today.Month() {
		d = d.AddDate(0, 0, -d.Day())
	}
	return d
}

// DaysBetween counts whole days from a to b, both from DayOf or a parsed date.
func DaysBetween(a, b time.Time) int { return int(b.Sub(a) / (24 * time.Hour)) }
