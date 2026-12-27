package infra

import (
	"context"

	quotes "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
)

// openTotaler is the one quotes query the scorecard uses (*quotes/app.Service satisfies it).
type openTotaler interface {
	OpenTotal(ctx context.Context, orgID string) (quotes.OpenTotal, error)
}

// Pipeline implements app.Pipeline with the quotes module.
type Pipeline struct{ quotes openTotaler }

// NewPipeline binds the port.
func NewPipeline(q openTotaler) Pipeline { return Pipeline{quotes: q} }

// OpenQuotes reads the organization's open total.
func (p Pipeline) OpenQuotes(ctx context.Context, orgID string) (app.OpenQuotes, error) {
	t, err := p.quotes.OpenTotal(ctx, orgID)
	return app.OpenQuotes{TotalKurus: t.TotalKurus, Count: t.Count}, err
}
