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

// CloseQuote concludes a quote as lost or abandoned. A win is refused last, when nothing else is wrong:
// it is stored with a revenue plan or not at all, and that is the jobs module's command (WinQuote).
func (s *Service) CloseQuote(ctx context.Context, a Actor, in ChangeInput, f CloseFields) (ChangeResult, error) {
	f = f.Normalized()
	return s.change(ctx, a, in, closing(f), func(time.Time) error {
		if err := f.Validate(); err != nil || f.Outcome != domain.StatusWon {
			return err
		}
		return ValidationError{{Field: "plan", Code: domain.CodeRequired}}
	})
}

func closing(f CloseFields) wanted {
	return wanted{op: domain.Operation(f.Outcome), reason: f.Reason, note: f.Note}
}

// wanted is the content of a request, in the form it is compared with a stored change.
type wanted struct {
	op       domain.Operation
	revision RevisionFields
	reason   LossReason
	note     string
}

// change runs a command of this module and answers with the quote as it is afterwards.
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
	c, _, err := s.apply(ctx, a, p, q, in, w, checks{fields: validate})
	if err != nil {
		return ChangeResult{}, err
	}
	return s.changed(ctx, a, p, in.QuoteID, c)
}

// checks are what a command adds to the common ones, each run in its place; seen and state may be nil.
type checks struct {
	// seen: the user saw the rest of what the change touches as it is.
	seen func(context.Context) error
	// state: the rest of what the change touches allows it.
	state  func(context.Context) error
	fields func(today time.Time) error
}

// apply stores a change of a quote that was read as q. The order of the checks is part of the contract
// (plans 0007 and 0010); before these come the role, the key and whether the quote is visible: whether
// this request was stored before, whether the user saw the present version (and the rest), whether the
// state allows it, and the fields last. repeated: the change is an earlier one of this very request.
func (s *Service) apply(ctx context.Context, a Actor, p Profile, q Quote, in ChangeInput, w wanted, extra checks) (c Change, repeated bool, err error) {
	if c, err := s.earlier(ctx, a, in, w); !errors.Is(err, ErrNoRow) {
		return c, true, err
	}
	if q.Version != in.Version {
		return Change{}, false, ErrQuoteChanged
	}
	if extra.seen != nil {
		if err := extra.seen(ctx); err != nil {
			return Change{}, false, err
		}
	}
	now, today, _ := s.calendar(ctx, a, p)
	invalid := extra.fields(today)
	to, ok := q.Status.After(w.op)
	if !ok {
		// An outcome that does not exist is a wrong field, unless nothing could be done anyway.
		if invalid != nil && !q.Status.Concluded() && !knownOperation(w.op) {
			return Change{}, false, invalid
		}
		return Change{}, false, ErrInvalidTransition
	}
	if extra.state != nil {
		if err := extra.state(ctx); err != nil {
			return Change{}, false, err
		}
	}
	if invalid != nil {
		return Change{}, false, invalid
	}
	c = Change{Version: q.Version + 1, Operation: w.op, From: q.Status, To: to, Rev: q.Rev, Reason: w.reason, Note: w.note, ActorID: a.UserID, At: now}
	if w.op == domain.OpRevise {
		c.Rev++
	}
	err = s.d.Store.ChangeQuote(ctx, NewChange{Change: c, QuoteID: q.ID, Number: q.Number(), Revision: w.revision, RequestKey: in.RequestKey, Actor: a})
	if errors.Is(err, ErrTaken) {
		// Either this very request won the race, or another change did. The request comes first.
		c, err := s.earlier(ctx, a, in, w)
		if errors.Is(err, ErrNoRow) {
			err = ErrQuoteChanged
		}
		return c, true, err
	}
	if err != nil {
		return Change{}, false, fmt.Errorf("quotes: change: %w", err)
	}
	return c, false, nil
}

func knownOperation(op domain.Operation) bool {
	for _, s := range domain.OpenStatuses {
		if _, ok := s.After(op); ok {
			return true
		}
	}
	return false
}

// earlier finds what a request did whose key the quote already holds: with the same content it is a
// success again; with another, the first one was stored and the user's screen is out of date. ErrNoRow
// when the key is new.
func (s *Service) earlier(ctx context.Context, a Actor, in ChangeInput, w wanted) (Change, error) {
	c, r, err := s.d.Store.ChangeByRequest(ctx, a, in.QuoteID, in.RequestKey)
	if err != nil {
		return Change{}, fmt.Errorf("quotes: change by request: %w", err)
	}
	if c.Version != in.Version+1 || w != (wanted{op: c.Operation, revision: r, reason: c.Reason, note: c.Note}) {
		return Change{}, ErrQuoteChanged
	}
	return c, nil
}

func (s *Service) changed(ctx context.Context, a Actor, p Profile, id string, c Change) (ChangeResult, error) {
	q, err := s.visibleQuote(ctx, a, p, id)
	if err != nil {
		return ChangeResult{}, err
	}
	d, err := s.detailOf(ctx, a, p, q)
	return ChangeResult{Change: c, Detail: d}, err
}
