package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
)

// ChangeInput names the job to change, the version of it the user was looking at, and the client's
// idempotency key.
type ChangeInput struct {
	JobID      string
	Version    int
	RequestKey string
}

// ChangePlan spreads the contract amount of an active job anew. The amount stays, and so does the old
// plan, out of force.
func (s *Service) ChangePlan(ctx context.Context, a Actor, in ChangeInput, f PlanFields) (Ref, error) {
	return s.change(ctx, a, domain.ChangePlan, in, wanted{
		op: domain.OpReplan,
		same: func(ctx context.Context, j Job, c Change) (bool, error) {
			return s.samePlan(ctx, a.OrganizationID, j, c.PlanNo, f)
		},
		fill: func(ctx context.Context, p Profile, j Job, c *NewChange) error {
			inForce, err := s.d.Store.Plan(ctx, a.OrganizationID, j.ID, j.PlanNo)
			if err != nil {
				return fmt.Errorf("jobs: plan in force: %w", err)
			}
			_, present, _ := s.calendar(ctx, a, p)
			c.Plan, err = planOf(f, j.Amount, domain.WindowOf(present, inForce.Lines), &ValidationError{})
			return err
		},
	})
}

// CancelJob cancels a job without a quote. The job of a quote is cancelled by undoing the win.
func (s *Service) CancelJob(ctx context.Context, a Actor, in ChangeInput, reason string) (Ref, error) {
	reason, code := s.d.Quotes.Reason(reason)
	return s.change(ctx, a, domain.CancelJob, in, wanted{
		op:   domain.OpCancel,
		same: func(_ context.Context, _ Job, c Change) (bool, error) { return c.Reason == reason, nil },
		fill: func(_ context.Context, _ Profile, _ Job, c *NewChange) error {
			c.Reason = reason
			var invalid ValidationError
			invalid.Add("reason", code)
			return invalid.OrNil()
		},
	})
}

// wanted is what the two commands on a job differ in.
type wanted struct {
	op Operation
	// same reports whether a stored change is what the request asks for.
	same func(context.Context, Job, Change) (bool, error)
	// fill checks the fields and puts them in the change.
	fill func(context.Context, Profile, Job, *NewChange) error
}

// change runs the two commands, with the order of checks of every change (quotes/app/change.go).
func (s *Service) change(ctx context.Context, a Actor, action domain.Action, in ChangeInput, w wanted) (Ref, error) {
	p, err := s.command(ctx, a, action, in.RequestKey)
	if err != nil {
		return Ref{}, err
	}
	j, err := s.visibleJob(ctx, a, p, in.JobID)
	if err != nil {
		return Ref{}, err
	}
	err = s.d.Transactions.Atomically(ctx, a.OrganizationID, func(ctx context.Context) error {
		if j, err = s.d.Store.LockJob(ctx, a.OrganizationID, in.JobID); err != nil {
			return fmt.Errorf("jobs: lock: %w", err)
		}
		switch c, err := s.d.Store.ChangeByRequest(ctx, a, j.ID, in.RequestKey); {
		case err == nil:
			same, err := w.same(ctx, j, c)
			if err != nil {
				return err
			}
			if !same || c.Operation != w.op || c.Version != in.Version+1 {
				return ErrJobChanged
			}
			return nil
		case !errors.Is(err, ErrNoRow):
			return fmt.Errorf("jobs: change by request: %w", err)
		}
		if j.Version != in.Version {
			return ErrJobChanged
		}
		if j.Status != domain.StatusActive || (w.op == domain.OpCancel && !j.Direct()) {
			return ErrNotAllowed
		}
		if err := s.uncollected(ctx, a, j.ID); err != nil {
			return err
		}
		c := NewChange{Job: j, Operation: w.op, RequestKey: in.RequestKey, Actor: a, At: s.d.Clock.Now()}
		if err := w.fill(ctx, p, j, &c); err != nil {
			return err
		}
		if !j.Direct() {
			numbers, err := s.d.Quotes.Numbers(ctx, a, []string{j.QuoteID})
			if err != nil {
				return fmt.Errorf("jobs: quote number: %w", err)
			}
			c.QuoteNumber = numbers[j.QuoteID]
		}
		err := s.d.Store.Change(ctx, c)
		if errors.Is(err, ErrTaken) {
			return ErrJobChanged
		}
		if err != nil {
			return fmt.Errorf("jobs: change: %w", err)
		}
		return nil
	})
	if err != nil {
		return Ref{}, err
	}
	return Ref{j.ID, j.Number()}, nil
}
