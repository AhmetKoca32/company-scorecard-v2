package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/orgtime"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// Deps are the parts Service works with; all but Log are required.
type Deps struct {
	Store     Store
	Actors    Actors
	Jobs      Jobs
	TitleKeys TitleKeys
	Attempts  Attempts
	Clock     Clock
	IDs       IDs
	Log       *slog.Logger
}

// Service runs the commands and queries.
type Service struct{ d Deps }

// NewService builds a Service.
func NewService(d Deps) (*Service, error) {
	if d.Store == nil || d.Actors == nil || d.Jobs == nil || d.TitleKeys == nil || d.Attempts == nil || d.Clock == nil || d.IDs == nil {
		return nil, errors.New("quotes: service needs Store, Actors, Jobs, TitleKeys, Attempts, Clock and IDs")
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
		return Profile{}, fmt.Errorf("quotes: actor: %w", err)
	}
	if !p.Role.May(action) {
		return Profile{}, ErrForbidden
	}
	return p, nil
}

// calendar returns the present instant and the organization's date and time zone.
func (s *Service) calendar(ctx context.Context, a Actor, p Profile) (now, today time.Time, loc *time.Location) {
	loc, ok := orgtime.LocationOrDefault(p.TimeZone)
	if !ok {
		s.d.Log.WarnContext(ctx, "organization time zone unusable, default applied", "tenant_id", a.OrganizationID, "timezone", p.TimeZone)
	}
	now = s.d.Clock.Now()
	return now, domain.DayOf(now, loc), loc
}

func checkRequestKey(key string) error {
	if !tenant.ValidID(key) {
		return ErrBadRequestKey
	}
	return nil
}

// Outcome is how a command that adds a record ended.
type Outcome int

// The outcomes. Every one but Created hands back a record that was there before.
const (
	Created Outcome = iota
	// Repeated: the same request again, with the same content. The first one's record is the answer.
	Repeated
	// SavedEarlier: the same request again, but its content changed after the first was stored.
	SavedEarlier
	// TitleTaken: the organization already has a customer with this title.
	TitleTaken
)
