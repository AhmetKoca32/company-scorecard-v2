package app

import (
	"context"
	"fmt"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
)

// Row is a listed job with the texts of the other module.
type Row struct {
	ListedJob
	Customer string
	Quote    *Ref // nil for a job without one
}

// List is one view of the jobs as one actor sees them.
type List struct {
	Profile Profile
	// OwnOnly: the list holds only jobs of the quotes the actor is responsible for.
	OwnOnly bool
	// MayOpen: the actor may open a job without a quote.
	MayOpen bool
	View    JobStatus
	Rows    []Row
	// Total and Months add up exactly the rows of the active view. A cancelled job counts nowhere.
	Total  Money
	Months []MonthTotal
	Calendar
}

// Calendar is what a plan form works with, on the organization's calendar.
type Calendar struct {
	Today   time.Time
	Present Month
	// DayEndsIn is how long Today still holds.
	DayEndsIn time.Duration
}

func calendarOf(now time.Time, loc *time.Location) Calendar {
	y, m, d := now.In(loc).Date()
	return Calendar{Today: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Present: domain.MonthOf(now, loc), DayEndsIn: time.Date(y, m, d+1, 0, 0, 0, 0, loc).Sub(now)}
}

// Jobs lists the active or the cancelled jobs the actor may see, the last opened first.
func (s *Service) Jobs(ctx context.Context, a Actor, view JobStatus) (List, error) {
	p, err := s.authorize(ctx, a, domain.ReadJobs)
	if err != nil {
		return List{}, err
	}
	if view != domain.StatusActive && view != domain.StatusCancelled {
		return List{}, ErrBadView
	}
	now, present, loc := s.calendar(ctx, a, p)
	responsible := onlyOf(a, p)
	jobs, err := s.d.Store.List(ctx, a.OrganizationID, responsible, view, present, present+domain.MonthsShown-1)
	if err != nil {
		return List{}, fmt.Errorf("jobs: list: %w", err)
	}
	l := List{Profile: p, OwnOnly: responsible != "", MayOpen: p.Role.May(domain.OpenDirect), View: view, Rows: make([]Row, len(jobs)), Calendar: calendarOf(now, loc)}
	var customers, quotes []string
	var near []Line
	for _, j := range jobs {
		customers = append(customers, j.CustomerID)
		if !j.Direct() {
			quotes = append(quotes, j.QuoteID)
		}
		if view == domain.StatusActive {
			l.Total += j.Amount
			near = append(near, j.Near...)
		}
	}
	l.Months = domain.ByMonth(present, near)
	titles, numbers, err := s.texts(ctx, a, customers, quotes)
	if err != nil {
		return List{}, err
	}
	for i, j := range jobs {
		l.Rows[i] = Row{ListedJob: j, Customer: titles[j.CustomerID], Quote: sourceOf(j.Job, numbers)}
	}
	return l, nil
}

func sourceOf(j Job, numbers map[string]string) *Ref {
	if j.Direct() {
		return nil
	}
	return &Ref{j.QuoteID, numbers[j.QuoteID]}
}

func (s *Service) texts(ctx context.Context, a Actor, customers, quotes []string) (titles, numbers map[string]string, err error) {
	if len(customers) > 0 {
		if titles, err = s.d.Quotes.CustomerTitles(ctx, a, customers); err != nil {
			return nil, nil, fmt.Errorf("jobs: customers: %w", err)
		}
	}
	if len(quotes) > 0 {
		if numbers, err = s.d.Quotes.Numbers(ctx, a, quotes); err != nil {
			return nil, nil, fmt.Errorf("jobs: quote numbers: %w", err)
		}
	}
	return titles, numbers, nil
}
