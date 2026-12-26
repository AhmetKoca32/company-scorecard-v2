// Package domain holds the scorecard's read model: the period it covers and what it shows.
package domain

import (
	"fmt"
	"time"
)

// DefaultTimeZone applies to an organization that has none set (docs/conventions.md, Data rules).
const DefaultTimeZone = "Europe/Istanbul"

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

// LocationOrDefault loads an IANA time zone. An empty name gives the default. A name that cannot be
// used gives the default too, with ok false so the caller can report it. "Local" is such a name: Go
// would load it as the machine's own zone.
func LocationOrDefault(name string) (loc *time.Location, ok bool) {
	if name == "" {
		return defaultLocation(), true
	}
	if name != "Local" {
		if l, err := time.LoadLocation(name); err == nil {
			return l, true
		}
	}
	return defaultLocation(), false
}

func defaultLocation() *time.Location {
	if l, err := time.LoadLocation(DefaultTimeZone); err == nil {
		return l
	}
	// No time zone database at all (cmd/api embeds one). Istanbul has been on UTC+3 since 2016.
	return time.FixedZone(DefaultTimeZone, 3*60*60)
}
