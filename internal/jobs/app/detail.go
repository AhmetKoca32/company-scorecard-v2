package app

import (
	"context"
	"fmt"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
)

// Cancellation is how a job was cancelled.
type Cancellation struct {
	On         time.Time
	By, Reason string
}

// Detail is one job as one actor sees it. Every date is a day on the organization's calendar.
type Detail struct {
	Profile Profile
	Job
	Customer  string
	Quote     *Ref // nil for a job without one
	Plan      Plan
	Opener    string
	OpenedOn  time.Time
	Cancelled *Cancellation // nil while the job is active
	// What the actor may do to the job now.
	MayChangePlan, MayCancel bool
	Calendar
}

// JobDetail reads one job the actor may see. Any other id gives ErrJobNotFound.
func (s *Service) JobDetail(ctx context.Context, a Actor, id string) (Detail, error) {
	p, err := s.authorize(ctx, a, domain.ReadJobs)
	if err != nil {
		return Detail{}, err
	}
	j, err := s.visibleJob(ctx, a, p, id)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Profile: p, Job: j}
	if d.Plan, err = s.d.Store.Plan(ctx, a.OrganizationID, j.ID, j.PlanNo); err != nil {
		return Detail{}, fmt.Errorf("jobs: plan: %w", err)
	}
	ids := []string{j.OpenedBy}
	var last Change
	if j.Status == domain.StatusCancelled { // nothing follows a cancellation
		if last, err = s.d.Store.LastChange(ctx, a.OrganizationID, j.ID); err != nil {
			return Detail{}, fmt.Errorf("jobs: cancellation: %w", err)
		}
		ids = append(ids, last.ActorID)
	}
	names, err := s.d.Actors.Names(ctx, a, ids)
	if err != nil {
		return Detail{}, fmt.Errorf("jobs: names: %w", err)
	}
	var quotes []string
	if !j.Direct() {
		quotes = []string{j.QuoteID}
	}
	titles, numbers, err := s.texts(ctx, a, []string{j.CustomerID}, quotes)
	if err != nil {
		return Detail{}, err
	}
	now, _, loc := s.calendar(ctx, a, p)
	dayOf := func(t time.Time) time.Time { return calendarOf(t, loc).Today }
	d.Customer, d.Quote, d.Opener, d.OpenedOn, d.Calendar = titles[j.CustomerID], sourceOf(j, numbers), names[j.OpenedBy], dayOf(j.CreatedAt), calendarOf(now, loc)
	if j.Status == domain.StatusCancelled {
		d.Cancelled = &Cancellation{On: dayOf(last.At), By: names[last.ActorID], Reason: last.Reason}
		return d, nil
	}
	d.MayChangePlan = p.Role.May(domain.ChangePlan)
	d.MayCancel = p.Role.May(domain.CancelJob) && j.Direct()
	return d, nil
}
