package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
)

// onQuote runs a command that changes a quote and its job together. The quote is looked for before the
// transaction: the record of an attempt on a quote the actor does not see must stay, and writing it takes
// a connection of its own. Inside, fn locks the quote first and the job after it, always in this order.
func (s *Service) onQuote(ctx context.Context, a Actor, action domain.Action, in SeenQuote, fn func(ctx context.Context, p Profile) error) error {
	p, err := s.command(ctx, a, action, in.RequestKey)
	if err != nil {
		return err
	}
	if err := s.d.Quotes.See(ctx, a, in.QuoteID); err != nil {
		return err
	}
	return s.d.Transactions.Atomically(ctx, a.OrganizationID, func(ctx context.Context) error { return fn(ctx, p) })
}

// WinQuote concludes a quote as won and opens its job with a revenue plan: both or neither.
func (s *Service) WinQuote(ctx context.Context, a Actor, in SeenQuote, reason, note string, f PlanFields) (Opened, error) {
	var out Opened
	err := s.onQuote(ctx, a, domain.OpenFromQuote, in, func(ctx context.Context, p Profile) error {
		q, repeated, err := s.d.Quotes.Win(ctx, a, in, reason, note)
		if err != nil {
			return err
		}
		out, err = s.openFor(ctx, a, p, q, in.RequestKey, f, repeated)
		if errors.Is(err, ErrNoRow) { // won by this request before wins opened jobs
			err = ErrQuoteChanged
		}
		return err
	})
	return out, err
}

// OpenForQuote opens the job of a quote that was won without one.
func (s *Service) OpenForQuote(ctx context.Context, a Actor, in SeenQuote, f PlanFields) (Opened, error) {
	var out Opened
	err := s.onQuote(ctx, a, domain.OpenFromQuote, in, func(ctx context.Context, p Profile) error {
		q, err := s.d.Quotes.Lock(ctx, a, in.QuoteID)
		if err != nil {
			return err
		}
		out, err = s.openFor(ctx, a, p, q, in.RequestKey, f, true)
		if !errors.Is(err, ErrNoRow) {
			return err
		}
		if q.Version != in.Version {
			return ErrQuoteChanged
		}
		if !q.Won {
			return ErrNotAllowed
		}
		// The screen offers this only while there is no job, so one was opened since.
		if _, err := s.d.Store.ActiveOf(ctx, a.OrganizationID, q.ID); err == nil {
			return ErrQuoteChanged
		} else if !errors.Is(err, ErrNoRow) {
			return fmt.Errorf("jobs: of the quote: %w", err)
		}
		out, err = s.openFor(ctx, a, p, q, in.RequestKey, f, false)
		return err
	})
	return out, err
}

// openFor opens the job of a quote. With repeated it only looks for the one this request opened before.
func (s *Service) openFor(ctx context.Context, a Actor, p Profile, q Quote, key string, f PlanFields, repeated bool) (Opened, error) {
	n := NewJob{CustomerID: q.CustomerID, Title: q.Title, Quote: &q, Amount: q.Amount, RequestKey: key, Actor: a}
	out := Opened{Quote: &Ref{q.ID, q.Number}, Repeated: repeated}
	var err error
	if repeated {
		out.Job, err = s.openedBefore(ctx, n, f)
	} else {
		now, present, _ := s.calendar(ctx, a, p)
		if n.Plan, err = planOf(f, n.Amount, domain.WindowOf(present, nil), &ValidationError{}); err != nil {
			return Opened{}, err
		}
		n.At = now
		out.Job, out.Repeated, err = s.store(ctx, n, f)
	}
	if errors.Is(err, ErrSavedEarlier) { // here the screen shows a quote, and that is what is out of date
		err = ErrQuoteChanged
	}
	return out, err
}

// SeenJob is the job a screen showed, and the version of it.
type SeenJob struct {
	ID      string
	Version int
}

// Undone is what undoing a win did. Job is nil when the quote had none.
type Undone struct {
	Quote Ref
	Job   *Ref
}

// UndoWin takes a win back and cancels the job, if the quote has one: both or neither. seen is the job
// the screen showed, nil for none. Opening a job and changing its plan leave the quote's version as it
// was, so without it a job the user never saw could be cancelled.
func (s *Service) UndoWin(ctx context.Context, a Actor, in SeenQuote, seen *SeenJob, reason string) (Undone, error) {
	var out Undone
	err := s.onQuote(ctx, a, domain.UndoWin, in, func(ctx context.Context, _ Profile) error {
		var job *Job
		sameJob := func(ctx context.Context) error {
			j, err := s.d.Store.ActiveOf(ctx, a.OrganizationID, in.QuoteID)
			if err == nil {
				if j, err = s.d.Store.LockJob(ctx, a.OrganizationID, j.ID); err == nil && j.Status == domain.StatusActive {
					job = &j
				}
			}
			if err != nil && !errors.Is(err, ErrNoRow) {
				return fmt.Errorf("jobs: of the quote: %w", err)
			}
			if (job == nil) != (seen == nil) || (job != nil && (job.ID != seen.ID || job.Version != seen.Version)) {
				return ErrQuoteChanged
			}
			return nil
		}
		uncollected := func(ctx context.Context) error {
			if job == nil {
				return nil
			}
			return s.uncollected(ctx, a, job.ID)
		}
		q, repeated, err := s.d.Quotes.UndoWin(ctx, a, in, reason, sameJob, uncollected)
		if err != nil {
			return err
		}
		out.Quote = Ref{q.ID, q.Number}
		if repeated {
			// The job this request cancelled, if any. The quote may have been won again since: its new job
			// is not this request's business.
			j, err := s.d.Store.CancelledBy(ctx, a, q.ID, in.RequestKey)
			if errors.Is(err, ErrNoRow) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("jobs: cancelled by: %w", err)
			}
			out.Job = &Ref{j.ID, j.Number()}
			return nil
		}
		if job == nil {
			return nil
		}
		out.Job = &Ref{job.ID, job.Number()}
		reason, _ := s.d.Quotes.Reason(reason) // the quote took it, so it is good
		err = s.d.Store.Change(ctx, NewChange{Job: *job, QuoteNumber: q.Number, Operation: domain.OpCancel, Reason: reason,
			RequestKey: in.RequestKey, Actor: a, At: s.d.Clock.Now()})
		if errors.Is(err, ErrTaken) {
			return ErrQuoteChanged
		}
		if err != nil {
			return fmt.Errorf("jobs: cancel: %w", err)
		}
		return nil
	})
	if err != nil {
		return Undone{}, err
	}
	return out, nil
}

func (s *Service) uncollected(ctx context.Context, a Actor, jobID string) error {
	collected, err := s.d.Store.Collected(ctx, a.OrganizationID, jobID)
	if err != nil {
		return fmt.Errorf("jobs: collected: %w", err)
	}
	if collected {
		return ErrCollected
	}
	return nil
}
