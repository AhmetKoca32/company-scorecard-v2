package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/orgtime"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
)

// Deps are the parts Service works with; all but Log are required.
type Deps struct {
	Store        Store
	Transactions Transactions
	Quotes       Quotes
	Actors       Actors
	Attempts     Attempts
	Clock        Clock
	IDs          IDs
	Log          *slog.Logger
}

// Service runs the commands and queries.
type Service struct{ d Deps }

// NewService builds a Service.
func NewService(d Deps) (*Service, error) {
	if d.Store == nil || d.Transactions == nil || d.Quotes == nil || d.Actors == nil || d.Attempts == nil || d.Clock == nil || d.IDs == nil {
		return nil, errors.New("jobs: service needs Store, Transactions, Quotes, Actors, Attempts, Clock and IDs")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{d}, nil
}

// authorize is the first step of every command and query: the role is the user record's of this
// moment, not the session's.
func (s *Service) authorize(ctx context.Context, a Actor, action domain.Action) (Profile, error) {
	p, err := s.d.Actors.Profile(ctx, a)
	if err != nil {
		return Profile{}, fmt.Errorf("jobs: actor: %w", err)
	}
	if !p.Role.May(action) {
		return Profile{}, ErrForbidden
	}
	return p, nil
}

// command is authorize and the check of the request key, the first two steps of every command.
func (s *Service) command(ctx context.Context, a Actor, action domain.Action, key string) (Profile, error) {
	p, err := s.authorize(ctx, a, action)
	if err != nil {
		return Profile{}, err
	}
	if !tenant.ValidID(key) {
		return Profile{}, ErrBadRequestKey
	}
	return p, nil
}

// calendar returns the present instant and month and the organization's time zone.
func (s *Service) calendar(ctx context.Context, a Actor, p Profile) (now time.Time, present Month, loc *time.Location) {
	loc, ok := orgtime.LocationOrDefault(p.TimeZone)
	if !ok {
		s.d.Log.WarnContext(ctx, "organization time zone unusable, default applied", "tenant_id", a.OrganizationID, "timezone", p.TimeZone)
	}
	now = s.d.Clock.Now()
	return now, domain.MonthOf(now, loc), loc
}

// onlyOf is the user whose jobs the actor's view is limited to, or "" for all of them.
func onlyOf(a Actor, p Profile) string {
	if p.Role.SeesEveryJob() {
		return ""
	}
	return a.UserID
}

// visibleJob reads a job the actor may see. Why it is not visible is not asked: a missing job, another
// organization's and a colleague's take the same path and get the same event.
func (s *Service) visibleJob(ctx context.Context, a Actor, p Profile, id string) (Job, error) {
	if !tenant.ValidID(id) {
		return Job{}, ErrJobNotFound
	}
	j, err := s.d.Store.Job(ctx, a.OrganizationID, onlyOf(a, p), id)
	if errors.Is(err, ErrNoRow) {
		if err := s.d.Attempts.UnknownJob(ctx, a, id); err != nil {
			s.d.Log.ErrorContext(ctx, "unknown job event not written", "tenant_id", a.OrganizationID, "err", err)
		}
		return Job{}, ErrJobNotFound
	}
	if err != nil {
		return Job{}, fmt.Errorf("jobs: read: %w", err)
	}
	return j, nil
}
