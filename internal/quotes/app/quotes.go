package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// OpenQuoteInput is a request to open a quote. RequestKey is the client's idempotency key.
type OpenQuoteInput struct {
	QuoteFields
	RequestKey string
}

// QuoteResult is the quote a request ended with.
type QuoteResult struct {
	Quote   Quote
	Outcome Outcome
}

// OpenQuote opens a quote for a customer of the actor's organization; the actor becomes responsible
// for it. A repeated request is recognized before its content is judged, so a retry after midnight
// does not trip over a date that was good when it was first sent.
func (s *Service) OpenQuote(ctx context.Context, a Actor, in OpenQuoteInput) (QuoteResult, error) {
	p, err := s.authorize(ctx, a, domain.OpenQuote)
	if err != nil {
		return QuoteResult{}, err
	}
	if err := checkRequestKey(in.RequestKey); err != nil {
		return QuoteResult{}, err
	}
	fields := in.Normalized()
	if res, err := s.repeatedQuote(ctx, a, in.RequestKey, fields); !errors.Is(err, ErrNoRow) {
		return res, err
	}
	now, today, _ := s.calendar(ctx, a, p)
	if err := fields.Validate(today); err != nil {
		return QuoteResult{}, err
	}
	if !tenant.ValidID(fields.CustomerID) {
		return QuoteResult{}, ErrCustomerNotFound
	}
	id, err := s.d.IDs.New(now)
	if err != nil {
		return QuoteResult{}, err
	}
	err = s.d.Store.OpenQuote(ctx, NewQuote{ID: id, QuoteFields: fields, Year: today.Year(), RequestKey: in.RequestKey, Actor: a, At: now})
	switch {
	case err == nil, errors.Is(err, ErrTaken): // taken: the same request won the race
	case errors.Is(err, ErrCustomerNotFound):
		s.reportUnknownCustomer(ctx, a, fields.CustomerID)
		return QuoteResult{}, ErrCustomerNotFound
	default:
		return QuoteResult{}, fmt.Errorf("quotes: open: %w", err)
	}
	res, rerr := s.repeatedQuote(ctx, a, in.RequestKey, fields)
	if rerr != nil {
		return QuoteResult{}, rerr
	}
	if err == nil {
		res.Outcome = Created
	}
	return res, nil
}

// reportUnknownCustomer records a request for a customer the organization does not have. Whether it is
// another organization's is not asked: missing and foreign take the same path and get the same event.
func (s *Service) reportUnknownCustomer(ctx context.Context, a Actor, customerID string) {
	if err := s.d.Attempts.UnknownCustomer(ctx, a, customerID); err != nil {
		s.d.Log.ErrorContext(ctx, "unknown customer event not written", "tenant_id", a.OrganizationID, "err", err)
	}
}

func (s *Service) repeatedQuote(ctx context.Context, a Actor, key string, fields QuoteFields) (QuoteResult, error) {
	q, err := s.d.Store.QuoteByRequest(ctx, a, key)
	if err != nil {
		return QuoteResult{}, fmt.Errorf("quotes: by request: %w", err)
	}
	if q.Fields() == fields {
		return QuoteResult{Quote: q, Outcome: Repeated}, nil
	}
	return QuoteResult{Quote: q, Outcome: SavedEarlier}, nil
}

// Row is a listed quote with what the screen says about its time.
type Row struct {
	Quote
	DaysLeft int // on the last valid day 0, the day after -1
	AgeDays  int
}

// List is the pipeline as one actor sees it. The summary adds up exactly the rows.
type List struct {
	Profile Profile
	// OwnOnly: the list holds only the quotes the actor is responsible for.
	OwnOnly bool
	// MayOpen: the actor may open a quote (and add a customer).
	MayOpen bool
	// HasClosed: there is a concluded quote the actor may see.
	HasClosed bool
	Rows      []Row
	Summary   Summary
	Dates
}

// Dates are what a form with a last valid day works with, on the organization's calendar.
type Dates struct {
	Today, DefaultValidUntil, LastValidUntil time.Time
	// DayEndsIn is how long Today still holds.
	DayEndsIn time.Duration
}

func datesOf(now, today time.Time, loc *time.Location) Dates {
	return Dates{Today: today, DefaultValidUntil: today.AddDate(0, 0, domain.DefaultValidDays), LastValidUntil: domain.LastValidUntil(today),
		DayEndsIn: domain.DayEndsIn(now, loc)}
}

// onlyOf is the user whose quotes the actor's view is limited to, or "" for all of them.
func onlyOf(a Actor, p Profile) string {
	if p.Role.SeesEveryQuote() {
		return ""
	}
	return a.UserID
}

// Quotes lists the open quotes the actor may see, newest first.
func (s *Service) Quotes(ctx context.Context, a Actor) (List, error) {
	p, err := s.authorize(ctx, a, domain.ReadQuotes)
	if err != nil {
		return List{}, err
	}
	responsible := onlyOf(a, p)
	quotes, err := s.d.Store.OpenQuotes(ctx, a.OrganizationID, responsible)
	if err != nil {
		return List{}, fmt.Errorf("quotes: list: %w", err)
	}
	hasClosed := true
	if _, err := s.d.Store.FirstClosed(ctx, a.OrganizationID, responsible); errors.Is(err, ErrNoRow) {
		hasClosed = false
	} else if err != nil {
		return List{}, fmt.Errorf("quotes: first closed: %w", err)
	}
	now, today, loc := s.calendar(ctx, a, p)
	l := List{HasClosed: hasClosed, Dates: datesOf(now, today, loc), Profile: p, OwnOnly: responsible != "", MayOpen: p.Role.May(domain.OpenQuote), Rows: make([]Row, len(quotes)),
		Summary: domain.Summarize(quotes, today)}
	for i, q := range quotes {
		l.Rows[i] = Row{Quote: q, DaysLeft: domain.DaysBetween(today, q.ValidUntil), AgeDays: domain.DaysBetween(domain.DayOf(q.CreatedAt, loc), today)}
	}
	return l, nil
}
