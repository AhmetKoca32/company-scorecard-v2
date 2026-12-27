package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// Quarter is a calendar quarter; N is 1 to 4.
type Quarter struct{ Year, N int }

var quarterForm = regexp.MustCompile(`^[2-9][0-9]{3}-Q[1-4]$`)

// ParseQuarter reads the form 2026-Q4; false for anything else.
func ParseQuarter(s string) (Quarter, bool) {
	if !quarterForm.MatchString(s) {
		return Quarter{}, false
	}
	y, err := strconv.Atoi(s[:4])
	return Quarter{y, int(s[6] - '0')}, err == nil
}

// String gives the form ParseQuarter reads.
func (q Quarter) String() string { return fmt.Sprintf("%04d-Q%d", q.Year, q.N) }

// QuarterOf is the quarter an instant falls in on loc's calendar.
func QuarterOf(t time.Time, loc *time.Location) Quarter {
	y, m, _ := t.In(loc).Date()
	return Quarter{y, (int(m)-1)/3 + 1}
}

// Bounds are the first instant of the quarter on loc's calendar and the first one after it.
func (q Quarter) Bounds(loc *time.Location) (from, to time.Time) {
	first := time.Month(3*(q.N-1) + 1)
	return time.Date(q.Year, first, 1, 0, 0, 0, 0, loc), time.Date(q.Year, first+3, 1, 0, 0, 0, 0, loc)
}

// QuartersBack lists the quarters from q back to first, both included. A first after q gives q alone.
func (q Quarter) QuartersBack(first Quarter) []Quarter {
	out := []Quarter{q}
	for q.Year > first.Year || (q.Year == first.Year && q.N > first.N) {
		if q.N--; q.N == 0 {
			q = Quarter{q.Year - 1, 4}
		}
		out = append(out, q)
	}
	return out
}
