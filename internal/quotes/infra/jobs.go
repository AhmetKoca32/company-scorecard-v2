package infra

import (
	"context"

	jobs "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

// Jobs implements app.Jobs with the jobs module's one query for this module. That query is built before
// both services, so the two modules can be wired one after the other.
type Jobs struct{ q jobs.QuoteJobs }

// NewJobs binds the port.
func NewJobs(q jobs.QuoteJobs) Jobs { return Jobs{q: q} }

// ActiveJob reads the active job of a quote.
func (x Jobs) ActiveJob(ctx context.Context, a app.Actor, quoteID string) (app.JobRef, bool, error) {
	j, version, ok, err := x.q.ActiveJob(ctx, a.OrganizationID, quoteID)
	return app.JobRef{ID: j.ID, Number: j.Number, Version: version}, ok, err
}
