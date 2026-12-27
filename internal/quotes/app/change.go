package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// ChangeInput names the quote to change, the version of it the user was looking at, and the client's
// idempotency key.
type ChangeInput struct {
	QuoteID    string
	Version    int
	RequestKey string
}

// ChangeResult is what a request did to the quote, and the quote as it is now. When the same request
// comes again the two can differ: another change may have followed.
type ChangeResult struct {
	Change Change
	Detail Detail
}

// SendQuote marks a quote as sent. Nothing goes to the customer.
func (s *Service) SendQuote(ctx context.Context, a Actor, in ChangeInput) (ChangeResult, error) {
	return s.change(ctx, a, in, wanted{op: domain.OpSend}, func(time.Time) error { return nil })
}

// ReviseQuote adds the next revision; it is the one in force from then on.
func (s *Service) ReviseQuote(ctx context.Context, a Actor, in ChangeInput, f RevisionFields) (ChangeResult, error) {
	f = f.Normalized()
	return s.change(ctx, a, in, wanted{op: domain.OpRevise, revision: f}, f.Validate)
}

// CloseQuote concludes a quote. It cannot be undone.
func (s *Service) CloseQuote(ctx context.Context, a Actor, in ChangeInput, f CloseFields) (ChangeResult, error) {
	f = f.Normalized()
	return s.change(ctx, a, in, wanted{op: domain.Operation(f.Outcome), reason: f.Reason, note: f.Note},
		func(time.Time) error { return f.Validate() })
}

// wanted is the content of a request, in the form it is compared with a stored change.
type wanted struct {
	op       domain.Operation
	revision RevisionFields
	reason   LossReason
	note     string
}

// change runs the three commands. The order of the checks is part of the contract (plan 0007): the
// role, the key, whether the quote is visible, whether this request was stored before, whether the
// user saw the present version, whether the state allows it, and the fields last.
func (s *Service) change(ctx context.Context, a Actor, in ChangeInput, w wanted, validate func(today time.Time) error) (ChangeResult, error) {
	p, err := s.authorize(ctx, a, domain.ChangeQuote)
	if err != nil {
		return ChangeResult{}, err
	}
	if err := checkRequestKey(in.RequestKey); err != nil {
		return ChangeResult{}, err
	}
	q, err := s.visibleQuote(ctx, a, p, in.QuoteID)
	if err != nil {
		return ChangeResult{}, err
	}
	if res, err := s.repeatedChange(ctx, a, p, in, w); !errors.Is(err, ErrNoRow) {
		return res, err
	}
	if q.Version != in.Version {
		return ChangeResult{}, ErrQuoteChanged
	}
	now, today, _ := s.calendar(ctx, a, p)
	invalid := validate(today)
	to, ok := q.Status.After(w.op)
	if !ok {
		// An outcome that does not exist is a wrong field, unless nothing could be done anyway.
		if invalid != nil && !q.Status.Concluded() && !knownOperation(w.op) {
			return ChangeResult{}, invalid
		}
		return ChangeResult{}, ErrInvalidTransition
	}
	if invalid != nil {
		return ChangeResult{}, invalid
	}
	c := Change{Version: q.Version + 1, Operation: w.op, From: q.Status, To: to, Rev: q.Rev, Reason: w.reason, Note: w.note, ActorID: a.UserID, At: now}
	if w.op == domain.OpRevise {
		c.Rev++
	}
	err = s.d.Store.ChangeQuote(ctx, NewChange{Change: c, QuoteID: q.ID, Number: q.Number(), Revision: w.revision, RequestKey: in.RequestKey, Actor: a})
	if errors.Is(err, ErrTaken) {
		// Either this very request won the race, or another change did. The request comes first.
		res, err := s.repeatedChange(ctx, a, p, in, w)
		if errors.Is(err, ErrNoRow) {
			err = ErrQuoteChanged
		}
		return res, err
	}
	if err != nil {
		return ChangeResult{}, fmt.Errorf("quotes: change: %w", err)
	}
	return s.changed(ctx, a, p, in.QuoteID, c)
}

func knownOperation(op domain.Operation) bool {
	for _, s := range domain.OpenStatuses {
		if _, ok := s.After(op); ok {
			return true
		}
	}
	return false
}

// repeatedChange answers a request whose key the quote already holds: with the same content it is a
// success again; with another, the first one was stored and the user's screen is out of date. ErrNoRow
// when the key is new.
func (s *Service) repeatedChange(ctx context.Context, a Actor, p Profile, in ChangeInput, w wanted) (ChangeResult, error) {
	c, r, err := s.d.Store.ChangeByRequest(ctx, a, in.QuoteID, in.RequestKey)
	if err != nil {
		return ChangeResult{}, fmt.Errorf("quotes: change by request: %w", err)
	}
	if c.Version != in.Version+1 || w != (wanted{op: c.Operation, revision: r, reason: c.Reason, note: c.Note}) {
		return ChangeResult{}, ErrQuoteChanged
	}
	return s.changed(ctx, a, p, in.QuoteID, c)
}

func (s *Service) changed(ctx context.Context, a Actor, p Profile, id string, c Change) (ChangeResult, error) {
	q, err := s.visibleQuote(ctx, a, p, id)
	if err != nil {
		return ChangeResult{}, err
	}
	d, err := s.detailOf(ctx, a, p, q)
	return ChangeResult{Change: c, Detail: d}, err
}
