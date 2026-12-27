package main

import (
	"context"
	"net/http"
	_ "time/tzdata" // the service image has no time zone database; periods follow the organization's zone

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	idhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/http"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	qapp "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	scapp "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
	schttp "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/http"
	scinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/infra"
)

// newScorecard wires the scorecard to identity, whose sessions guard the route and name the viewer, and
// to quotes, whose open total it shows.
func newScorecard(identity *app.Service, quotes *qapp.Service, clk clock.Clock) (*schttp.Handler, error) {
	return schttp.New(schttp.Options{
		Service: scapp.NewService(scinfra.NewHeaders(identity), scinfra.NewPipeline(quotes), clk, nil),
		Auth:    func(next http.Handler) http.Handler { return idhttp.RequireAuth(identity, next) },
		Viewer: func(ctx context.Context) (scapp.Viewer, bool) {
			v, ok := idhttp.SessionFrom(ctx)
			return scapp.Viewer{UserID: v.UserID, OrganizationID: v.OrganizationID}, ok
		},
	})
}
