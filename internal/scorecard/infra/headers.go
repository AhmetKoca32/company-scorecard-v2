// Package infra binds the scorecard's ports to the other modules' app packages.
package infra

import (
	"context"
	"errors"

	identity "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
)

// headerReader is the one identity query the scorecard uses (*identity/app.Service satisfies it).
type headerReader interface {
	Header(ctx context.Context, actor identity.SessionView) (identity.HeaderView, error)
}

// Headers implements app.Headers with the identity module.
type Headers struct{ identity headerReader }

// NewHeaders binds the port.
func NewHeaders(r headerReader) Headers { return Headers{identity: r} }

// Header reads the viewer's header inside the viewer's organization.
func (h Headers) Header(ctx context.Context, v app.Viewer) (app.Header, error) {
	f, err := h.identity.Header(ctx, identity.SessionView{UserID: v.UserID, OrganizationID: v.OrganizationID})
	if errors.Is(err, identity.ErrNotFound) {
		return app.Header{}, app.ErrViewerUnknown
	}
	if err != nil {
		return app.Header{}, err
	}
	return app.Header{UserName: f.UserName, Role: string(f.Role), OrganizationName: f.OrganizationName, TimeZone: f.TimeZone}, nil
}
