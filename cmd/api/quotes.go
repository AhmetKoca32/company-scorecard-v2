package main

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	idhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/http"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	japp "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
	qapp "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	qhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/http"
	qinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/infra"
)

// newQuotes wires customers and quotes: identity's sessions guard the routes and name the actor, jobs tells
// which quote has one.
func newQuotes(identity *app.Service, jobs japp.QuoteJobs, pool *pgxpool.Pool, clk clock.Clock, writesPerMinute, detailsPerMinute int) (*qapp.Service, *qhttp.Handler, error) {
	svc, err := qapp.NewService(qapp.Deps{
		Store: qinfra.NewPostgres(pool), Actors: qinfra.NewActors(identity), Jobs: qinfra.NewJobs(jobs), TitleKeys: qinfra.TitleKeys{},
		Attempts: qinfra.NewAttempts(eventlog.NewWriter(pool), clk), Clock: clk, IDs: infra.IDs{},
	})
	if err != nil {
		return nil, nil, err
	}
	h, err := qhttp.New(qhttp.Options{
		Service: svc,
		Auth:    func(next http.Handler) http.Handler { return idhttp.RequireAuth(identity, next) },
		Actor: func(ctx context.Context) (qapp.Actor, bool) {
			v, ok := idhttp.SessionFrom(ctx)
			return qapp.Actor{UserID: v.UserID, OrganizationID: v.OrganizationID}, ok
		},
		Writes:  ratelimit.New(clk, writesPerMinute, time.Minute, limiterKeys),
		Details: ratelimit.New(clk, detailsPerMinute, time.Minute, limiterKeys),
	})
	return svc, h, err
}
