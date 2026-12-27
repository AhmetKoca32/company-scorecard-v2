package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// ErrBadQuarter: the request names no quarter.
var ErrBadQuarter = errors.New("quotes: bad quarter")

// ClosedRow is a concluded quote with the day it was concluded.
type ClosedRow struct {
	Quote
	ClosedOn time.Time
}

// ClosedList is what was concluded in one quarter, as one actor sees it. The record and the rate add up
// exactly the rows.
type ClosedList struct {
	Profile Profile
	OwnOnly bool
	Quarter Quarter
	// Quarters are the ones to choose from, the present one first, back to the actor's first conclusion.
	Quarters []Quarter
	Rows     []ClosedRow
	Record   Record
	Rate     *WinRate // nil when nothing was won or lost
}

// ClosedQuotes lists the quotes concluded in a quarter written as 2026-Q4, or in the present one when
// quarter is empty. A quote belongs to the quarter of the day it was concluded, on the organization's
// calendar.
func (s *Service) ClosedQuotes(ctx context.Context, a Actor, quarter string) (ClosedList, error) {
	p, err := s.authorize(ctx, a, domain.ReadQuotes)
	if err != nil {
		return ClosedList{}, err
	}
	now, _, loc := s.calendar(ctx, a, p)
	present := domain.QuarterOf(now, loc)
	asked := present
	if quarter != "" {
		var ok bool
		if asked, ok = domain.ParseQuarter(quarter); !ok {
			return ClosedList{}, ErrBadQuarter
		}
	}
	responsible := onlyOf(a, p)
	first := present
	switch at, err := s.d.Store.FirstClosed(ctx, a.OrganizationID, responsible); {
	case err == nil:
		first = domain.QuarterOf(at, loc)
	case !errors.Is(err, ErrNoRow):
		return ClosedList{}, fmt.Errorf("quotes: first closed: %w", err)
	}
	from, to := asked.Bounds(loc)
	closed, err := s.d.Store.ClosedQuotes(ctx, a.OrganizationID, responsible, from, to)
	if err != nil {
		return ClosedList{}, fmt.Errorf("quotes: closed: %w", err)
	}
	l := ClosedList{Profile: p, OwnOnly: responsible != "", Quarter: asked, Quarters: present.QuartersBack(first), Rows: make([]ClosedRow, len(closed))}
	quotes := make([]Quote, len(closed))
	for i, c := range closed {
		l.Rows[i], quotes[i] = ClosedRow{Quote: c.Quote, ClosedOn: domain.DayOf(c.ClosedAt, loc)}, c.Quote
	}
	l.Record = domain.RecordOf(quotes)
	if r, ok := l.Record.WinRate(); ok {
		l.Rate = &r
	}
	return l, nil
}
