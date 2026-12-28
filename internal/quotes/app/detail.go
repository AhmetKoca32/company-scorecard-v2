package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// RevisionRow is a revision as the detail shows it.
type RevisionRow struct {
	Revision
	Author string
	On     time.Time // the day it was added
}

// Closing is how a quote was concluded.
type Closing struct {
	Change
	By string
	On time.Time
}

// Detail is one quote as one actor sees it. Every date is a day on the organization's calendar.
type Detail struct {
	Profile Profile
	Quote
	DaysLeft    int // means nothing once the quote is concluded
	Responsible string
	OpenedOn    time.Time
	StatusSince time.Time
	Revisions   []RevisionRow // the last first
	Closing     *Closing      // nil while the quote is open
	// Undone is how the quote's last win was taken back; nil when none was, or it is won again.
	Undone *Closing
	Job    *JobRef // the active job, nil when there is none
	// What the actor may do to the quote now.
	MaySend, MayRevise bool
	Outcomes           []QuoteStatus
	// MayOpenJob: the quote is won and has no active job.
	MayOpenJob, MayUndoWin bool
	Dates
}

// QuoteDetail reads one quote the actor may see. Any other id gives ErrQuoteNotFound.
func (s *Service) QuoteDetail(ctx context.Context, a Actor, id string) (Detail, error) {
	p, err := s.authorize(ctx, a, domain.ReadQuotes)
	if err != nil {
		return Detail{}, err
	}
	q, err := s.visibleQuote(ctx, a, p, id)
	if err != nil {
		return Detail{}, err
	}
	return s.detailOf(ctx, a, p, q)
}

// visibleQuote reads a quote the actor may see. Why it is not visible is not asked: a missing quote,
// another organization's and a colleague's take the same path and get the same event.
func (s *Service) visibleQuote(ctx context.Context, a Actor, p Profile, id string) (Quote, error) {
	if !tenant.ValidID(id) {
		return Quote{}, ErrQuoteNotFound
	}
	q, err := s.d.Store.Quote(ctx, a.OrganizationID, onlyOf(a, p), id)
	if errors.Is(err, ErrNoRow) {
		if err := s.d.Attempts.UnknownQuote(ctx, a, id); err != nil {
			s.d.Log.ErrorContext(ctx, "unknown quote event not written", "tenant_id", a.OrganizationID, "err", err)
		}
		return Quote{}, ErrQuoteNotFound
	}
	if err != nil {
		return Quote{}, fmt.Errorf("quotes: read: %w", err)
	}
	return q, nil
}

func (s *Service) detailOf(ctx context.Context, a Actor, p Profile, q Quote) (Detail, error) {
	h, err := s.d.Store.History(ctx, a.OrganizationID, q)
	if err != nil {
		return Detail{}, fmt.Errorf("quotes: history: %w", err)
	}
	ids := []string{q.ResponsibleID}
	for _, r := range h.Revisions {
		ids = append(ids, r.AuthorID)
	}
	for _, c := range h.Changes {
		ids = append(ids, c.ActorID)
	}
	names, err := s.d.Actors.Names(ctx, a, ids)
	if err != nil {
		return Detail{}, fmt.Errorf("quotes: names: %w", err)
	}
	now, today, loc := s.calendar(ctx, a, p)
	d := Detail{Profile: p, Quote: q, DaysLeft: domain.DaysBetween(today, q.ValidUntil), Responsible: names[q.ResponsibleID],
		OpenedOn: domain.DayOf(q.CreatedAt, loc), StatusSince: domain.DayOf(domain.StatusSince(q.CreatedAt, h.Changes), loc),
		Revisions: make([]RevisionRow, len(h.Revisions)), Outcomes: []QuoteStatus{}, Dates: datesOf(now, today, loc)}
	for i, r := range h.Revisions {
		d.Revisions[len(h.Revisions)-1-i] = RevisionRow{Revision: r, Author: names[r.AuthorID], On: domain.DayOf(r.CreatedAt, loc)}
	}
	if n := len(h.Changes); q.Status.Concluded() && n > 0 {
		last := h.Changes[n-1]
		d.Closing = &Closing{Change: last, By: names[last.ActorID], On: domain.DayOf(last.At, loc)}
	}
	won := q.Status == domain.StatusWon
	if u, ok := domain.LastUndo(h.Changes); ok && !won {
		d.Undone = &Closing{Change: u, By: names[u.ActorID], On: domain.DayOf(u.At, loc)}
	}
	if won { // no other state has an active job
		switch j, ok, err := s.d.Jobs.ActiveJob(ctx, a, q.ID); {
		case err != nil:
			return Detail{}, fmt.Errorf("quotes: job: %w", err)
		case ok:
			d.Job = &j
		}
	}
	d.MayUndoWin = won && p.Role.May(domain.UndoWin)
	if p.Role.May(domain.ChangeQuote) {
		_, d.MaySend = q.Status.After(domain.OpSend)
		_, d.MayRevise = q.Status.After(domain.OpRevise)
		d.Outcomes = q.Status.OutcomesFrom()
		d.MayOpenJob = won && d.Job == nil
	}
	return d, nil
}
