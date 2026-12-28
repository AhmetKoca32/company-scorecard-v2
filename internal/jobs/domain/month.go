package domain

import (
	"fmt"
	"regexp"
	"time"
)

// Month is a calendar month, counted from January of the year 0, so that months subtract evenly.
type Month int

var monthForm = regexp.MustCompile(`^[2-9][0-9]{3}-(0[1-9]|1[0-2])$`)

// ParseMonth reads the form 2026-11; false for anything else.
func ParseMonth(s string) (Month, bool) {
	if !monthForm.MatchString(s) {
		return 0, false
	}
	d, err := time.Parse("2006-01", s)
	return MonthOf(d, time.UTC), err == nil
}

// MonthOf is the month an instant falls in on loc's calendar.
func MonthOf(t time.Time, loc *time.Location) Month {
	y, m, _ := t.In(loc).Date()
	return Month(y*12 + int(m) - 1)
}

// String gives the form ParseMonth reads.
func (m Month) String() string { return fmt.Sprintf("%04d-%02d", int(m)/12, int(m)%12+1) }

// First is the month's first day, as midnight UTC.
func (m Month) First() time.Time {
	return time.Date(int(m)/12, time.Month(int(m)%12+1), 1, 0, 0, 0, 0, time.UTC)
}
