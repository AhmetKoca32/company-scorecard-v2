package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// This file is what the jobs module calls. A win, its undoing and the opening of a job change a quote and
// a job together: the methods that say so run inside tenant.Atomically, whose transaction they join, and
// use no other connection.

// QuoteForJob is a quote as the jobs module works with it.
type QuoteForJob struct {
	Quote
	Won bool
	// Repeated: this very request changed the quote before, and nothing was written now.
	Repeated bool
}

// SeeQuote tells whether the actor may see a quote, and records an attempt on any other. It is asked
// before the transaction, so that the record stays when nothing else does.
func (s *Service) SeeQuote(ctx context.Context, a Actor, id string) error {
	p, err := s.authorize(ctx, a, domain.ReadQuotes)
	if err != nil {
		return err
	}
	_, err = s.visibleQuote(ctx, a, p, id)
	return err
}

// LockQuote reads a quote the actor may change and keeps every other change of it out until the
// transaction ends. Inside tenant.Atomically only.
func (s *Service) LockQuote(ctx context.Context, a Actor, id string) (QuoteForJob, error) {
	q, _, err := s.locked(ctx, a, domain.ChangeQuote, id)
	return QuoteForJob{Quote: q, Won: q.Status == domain.StatusWon}, err
}

func (s *Service) locked(ctx context.Context, a Actor, action domain.Action, id string) (Quote, Profile, error) {
	p, err := s.authorize(ctx, a, action)
	if err != nil {
		return Quote{}, Profile{}, err
	}
	if !tenant.ValidID(id) {
		return Quote{}, Profile{}, ErrQuoteNotFound
	}
	q, err := s.d.Store.LockQuote(ctx, a.OrganizationID, onlyOf(a, p), id)
	if errors.Is(err, ErrNoRow) {
		return Quote{}, Profile{}, ErrQuoteNotFound
	}
	if err != nil {
		return Quote{}, Profile{}, fmt.Errorf("quotes: lock: %w", err)
	}
	return q, p, nil
}

// WinQuote concludes a quote as won; the caller stores its job in the same transaction. reason is there
// to be refused: it belongs to a loss. Inside tenant.Atomically only.
func (s *Service) WinQuote(ctx context.Context, a Actor, in ChangeInput, reason, note string) (QuoteForJob, error) {
	if err := checkRequestKey(in.RequestKey); err != nil {
		return QuoteForJob{}, err
	}
	q, p, err := s.locked(ctx, a, domain.ChangeQuote, in.QuoteID)
	if err != nil {
		return QuoteForJob{}, err
	}
	f := CloseFields{Outcome: domain.StatusWon, Reason: LossReason(reason), Note: note}.Normalized()
	_, repeated, err := s.apply(ctx, a, p, q, in, closing(f), checks{fields: func(time.Time) error { return f.Validate() }})
	return QuoteForJob{Quote: q, Won: true, Repeated: repeated}, err
}

// UndoWin takes a win back; the caller cancels the job in the same transaction, unless the request is a
// repeated one. seen and state are the caller's checks of that job, run in their place among this
// module's. Inside tenant.Atomically only.
func (s *Service) UndoWin(ctx context.Context, a Actor, in ChangeInput, reason string, seen, state func(context.Context) error) (QuoteForJob, error) {
	if err := checkRequestKey(in.RequestKey); err != nil {
		return QuoteForJob{}, err
	}
	q, p, err := s.locked(ctx, a, domain.UndoWin, in.QuoteID)
	if err != nil {
		return QuoteForJob{}, err
	}
	reason, code := domain.ReasonOf(reason)
	_, repeated, err := s.apply(ctx, a, p, q, in, wanted{op: domain.OpUndo, note: reason}, checks{seen: seen, state: state, fields: func(time.Time) error {
		if code != "" {
			return ValidationError{{Field: "reason", Code: code}}
		}
		return nil
	}})
	return QuoteForJob{Quote: q, Repeated: repeated}, err
}

// SeeCustomer tells whether the organization has a customer, and records an attempt on any other. Not
// inside tenant.Atomically.
func (s *Service) SeeCustomer(ctx context.Context, a Actor, id string) error {
	if !tenant.ValidID(id) {
		return ErrCustomerNotFound
	}
	titles, err := s.CustomerTitles(ctx, a, []string{id})
	if err != nil {
		return err
	}
	if len(titles) == 0 {
		s.reportUnknownCustomer(ctx, a, id)
		return ErrCustomerNotFound
	}
	return nil
}

// CustomerTitles gives the titles of the organization's customers among ids.
func (s *Service) CustomerTitles(ctx context.Context, a Actor, ids []string) (map[string]string, error) {
	if _, err := s.authorize(ctx, a, domain.ReadCustomers); err != nil {
		return nil, err
	}
	titles, err := s.d.Store.CustomerTitles(ctx, a.OrganizationID, ids)
	if err != nil {
		return nil, fmt.Errorf("quotes: customer titles: %w", err)
	}
	return titles, nil
}

// QuoteNumbers gives the visible ids of the organization's quotes among ids. The caller asks for the
// quotes of jobs its actor sees.
func (s *Service) QuoteNumbers(ctx context.Context, a Actor, ids []string) (map[string]string, error) {
	if _, err := s.authorize(ctx, a, domain.ReadQuotes); err != nil {
		return nil, err
	}
	numbers, err := s.d.Store.QuoteNumbers(ctx, a.OrganizationID, ids)
	if err != nil {
		return nil, fmt.Errorf("quotes: numbers: %w", err)
	}
	return numbers, nil
}

// TitleOf gives a title as it is stored and the code of the first rule it breaks, or "": a job's title
// follows the rules of a quote's.
func TitleOf(s string) (title, code string) { return domain.TitleOf(s) }

// ReasonOf does the same for the reason of a cancellation, which follows the rules of an undone win's.
func ReasonOf(s string) (reason, code string) { return domain.ReasonOf(s) }
