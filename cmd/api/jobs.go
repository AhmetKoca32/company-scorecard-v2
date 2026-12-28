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
	jhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/http"
	jinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
	qapp "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

// newJobs wires jobs on top of quotes, whose service it calls to win a quote and to undo the win. The
// other way round quotes reads one thing, whether a quote has a job (newQuotes). The per-minute
// allowances are those of quotes, counted apart.
func newJobs(identity *app.Service, quotes *qapp.Service, store *jinfra.Postgres, pool *pgxpool.Pool, clk clock.Clock, writesPerMinute, detailsPerMinute int) (*jhttp.Handler, error) {
	svc, err := japp.NewService(japp.Deps{
		Store: store, Transactions: store, Quotes: jinfra.NewQuotes(quotes), Actors: jinfra.NewActors(identity),
		Attempts: jinfra.NewAttempts(eventlog.NewWriter(pool), clk), Clock: clk, IDs: infra.IDs{},
	})
	if err != nil {
		return nil, err
	}
	return jhttp.New(jhttp.Options{
		Service: svc,
		Auth:    func(next http.Handler) http.Handler { return idhttp.RequireAuth(identity, next) },
		Actor: func(ctx context.Context) (japp.Actor, bool) {
			v, ok := idhttp.SessionFrom(ctx)
			return japp.Actor{UserID: v.UserID, OrganizationID: v.OrganizationID}, ok
		},
		Writes:  ratelimit.New(clk, writesPerMinute, time.Minute, limiterKeys),
		Details: ratelimit.New(clk, detailsPerMinute, time.Minute, limiterKeys),
	})
}
