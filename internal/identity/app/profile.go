package app

import (
	"context"
	"errors"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
)

// Profile is what a user may see of another user of the same organization.
type Profile = domain.Profile

// Profile returns the profile of user id for an actor, always inside the actor's own organization,
// which comes from the actor's session and nowhere else. A missing id, a malformed id and another
// organization's user all return ErrNotFound: the caller cannot tell them apart (docs/domain.md I-1).
//
// When the id belongs to another organization the attempt is handed to the audit sink. The check that
// classifies the miss runs for every miss, so a foreign id and a missing id do the same work before the
// answer; the event itself is taken without blocking and written after.
func (s *Service) Profile(ctx context.Context, actor SessionView, id, ip string) (Profile, error) {
	if !tenant.ValidID(id) {
		return Profile{}, ErrNotFound
	}
	p, err := s.Users.ProfileByID(ctx, actor.OrganizationID, id)
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Profile{}, err
	}
	foreign, ferr := s.Users.IsForeignUser(ctx, actor.OrganizationID, id)
	switch {
	case ferr != nil:
		// The answer stays 404; the failure to classify is reported, not shown to the caller.
		s.Log.ErrorContext(ctx, "cross-tenant check failed", "err", ferr)
	case foreign:
		s.audit(ctx, Event{Kind: EventCrossTenantAccess, ActorID: actor.UserID, TenantID: actor.OrganizationID, Subject: id, IP: ip})
	}
	return Profile{}, ErrNotFound
}

func (s *Service) audit(ctx context.Context, e Event) {
	if s.Audit == nil {
		s.Log.ErrorContext(ctx, "audit sink missing: event not recorded", "kind", e.Kind)
		return
	}
	s.Audit.Enqueue(e)
}
