// Package domain holds the scorecard's read model: the period it covers and what it shows.
package domain

import (
	"fmt"
	"time"
)

// Period is the quarter and the month a scorecard is about.
type Period struct {
	Year    int
	Quarter int // 1 to 4
	Month   time.Month
}

// PeriodOf returns the period the instant now falls in, on the calendar of loc.
func PeriodOf(now time.Time, loc *time.Location) Period {
	t := now.In(loc)
	return Period{Year: t.Year(), Quarter: (int(t.Month())-1)/3 + 1, Month: t.Month()}
}

// MonthKey is the month as YYYY-MM.
func (p Period) MonthKey() string { return fmt.Sprintf("%04d-%02d", p.Year, int(p.Month)) }
