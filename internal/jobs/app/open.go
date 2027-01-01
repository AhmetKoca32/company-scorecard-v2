package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
)

// Ref names a job or a quote on a screen.
type Ref struct{ ID, Number string }

// Opened is what a command that opens a job did. Quote is nil for a job without one. Repeated: an earlier
// request with the same key did it, and nothing was written.
type Opened struct {
	Job      Ref
	Quote    *Ref
	Repeated bool
}

// DirectInput is a job without a quote. Of a monthly plan the user enters the amount of one month, in
// Monthly; of the others the contract amount, in Amount.
type DirectInput struct {
	CustomerID, Title string
	Amount, Monthly   Money
	Plan              PlanFields
	RequestKey        string
}

// OpenDirect opens a job without a quote.
func (s *Service) OpenDirect(ctx context.Context, a Actor, in DirectInput) (Opened, error) {
	p, err := s.command(ctx, a, domain.OpenDirect, in.RequestKey)
	if err != nil {
		return Opened{}, err
	}
	n := NewJob{CustomerID: in.CustomerID, RequestKey: in.RequestKey, Actor: a}
	var code string
	n.Title, code = s.d.Quotes.Title(in.Title)
	var invalid ValidationError
	if in.CustomerID == "" {
		invalid.Add("customer_id", domain.CodeRequired)
	}
	invalid.Add("title", code)
	field := "amount_kurus"
	if n.Amount, code = in.Amount, domain.CheckAmount(in.Amount); in.Plan.Template == domain.Monthly {
		field = "monthly_amount_kurus"
		n.Amount, code = in.Plan.ContractOf(in.Monthly)
	}
	invalid.Add(field, code)

	if job, err := s.openedBefore(ctx, n, in.Plan); !errors.Is(err, ErrNoRow) {
		return Opened{Job: job, Repeated: true}, err
	}
	now, present, _ := s.calendar(ctx, a, p)
	if n.Plan, err = planOf(in.Plan, n.Amount, domain.WindowOf(present, nil), &invalid); err != nil {
		return Opened{}, err
	}
	if err := s.d.Quotes.SeeCustomer(ctx, a, in.CustomerID); err != nil {
		return Opened{}, err
	}
	n.At = now
	job, repeated, err := s.store(ctx, n, in.Plan)
	return Opened{Job: job, Repeated: repeated}, err
}

// planOf gives the plan the fields describe, or every refused field, after those refused already.
func planOf(f PlanFields, amount Money, w domain.Window, invalid *ValidationError) (Plan, error) {
	lines, err := f.Spread(amount, &w)
	var more ValidationError
	if errors.As(err, &more) {
		*invalid = append(*invalid, more...)
	}
	return Plan{f.Template, lines}, invalid.OrNil()
}

// store gives n an id and stores it. A request that lost the race against itself gets the winner's job.
func (s *Service) store(ctx context.Context, n NewJob, f PlanFields) (job Ref, repeated bool, err error) {
	if n.ID, err = s.d.IDs.New(n.At); err != nil {
		return Ref{}, false, err
	}
	j, err := s.d.Store.Open(ctx, n)
	if errors.Is(err, ErrTaken) {
		job, err = s.openedBefore(ctx, n, f)
		return job, true, err
	}
	if err != nil {
		return Ref{}, false, fmt.Errorf("jobs: open: %w", err)
	}
	return Ref{j.ID, j.Number()}, false, nil
}

// openedBefore answers a request whose key opened a job before. It is compared with the job as it was
// opened: its first plan, whatever plans came after, and no month is judged again, so a retry after
// midnight does not trip over one that was good when it was first sent. ErrNoRow when the key is new;
// with ErrSavedEarlier comes the job that was opened.
func (s *Service) openedBefore(ctx context.Context, n NewJob, f PlanFields) (Ref, error) {
	org := n.Actor.OrganizationID
	j, err := s.d.Store.ByRequest(ctx, n.Actor, n.RequestKey)
	if err != nil {
		return Ref{}, fmt.Errorf("jobs: by request: %w", err)
	}
	quoteID := ""
	if n.Quote != nil {
		quoteID = n.Quote.ID
	}
	same, err := s.samePlan(ctx, org, j, 1, f)
	if err != nil {
		return Ref{}, err
	}
	if !same || j.QuoteID != quoteID || j.CustomerID != n.CustomerID || j.Title != n.Title || j.Amount != n.Amount {
		return Ref{j.ID, j.Number()}, ErrSavedEarlier
	}
	return Ref{j.ID, j.Number()}, nil
}

// samePlan reports whether the fields describe one of the job's stored plans.
func (s *Service) samePlan(ctx context.Context, orgID string, j Job, planNo int, f PlanFields) (bool, error) {
	stored, err := s.d.Store.Plan(ctx, orgID, j.ID, planNo)
	if err != nil {
		return false, fmt.Errorf("jobs: stored plan: %w", err)
	}
	lines, err := f.Spread(j.Amount, nil)
	return err == nil && f.Template == stored.Template && slices.Equal(lines, stored.Lines), nil
}
