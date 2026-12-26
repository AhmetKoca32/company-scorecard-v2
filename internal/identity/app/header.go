package app

import (
	"context"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

// HeaderView is what a screen's header shows of the signed-in user and the organization.
type HeaderView struct {
	UserName         string
	Role             domain.Role
	OrganizationName string
	// TimeZone is the organization's IANA time zone name as stored; empty when none is set.
	TimeZone string
}

// Header reads the header facts of the actor, always inside the actor's own organization. Only the
// actor's user and organization ids are used: the role is the user record's, not the caller's.
// ErrNotFound means the user is not (or no longer) one of the organization's.
func (s *Service) Header(ctx context.Context, actor SessionView) (HeaderView, error) {
	return s.Users.HeaderFacts(ctx, actor.OrganizationID, actor.UserID)
}
