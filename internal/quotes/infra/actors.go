package infra

import (
	"context"
	"errors"

	identity "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// headerReader is the one identity query this module uses (*identity/app.Service satisfies it).
type headerReader interface {
	Header(ctx context.Context, actor identity.SessionView) (identity.HeaderView, error)
}

// Actors implements app.Actors with the identity module.
type Actors struct{ identity headerReader }

// NewActors binds the port.
func NewActors(r headerReader) Actors { return Actors{identity: r} }

// Profile reads the actor's record inside the actor's organization.
func (x Actors) Profile(ctx context.Context, a app.Actor) (app.Profile, error) {
	h, err := x.identity.Header(ctx, identity.SessionView{UserID: a.UserID, OrganizationID: a.OrganizationID})
	if errors.Is(err, identity.ErrNotFound) {
		return app.Profile{}, app.ErrActorUnknown
	}
	if err != nil {
		return app.Profile{}, err
	}
	return app.Profile{UserName: h.UserName, OrganizationName: h.OrganizationName, Role: domain.Role(h.Role), TimeZone: h.TimeZone}, nil
}
