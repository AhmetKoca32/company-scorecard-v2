package app

import (
	"context"
	"errors"
	"fmt"
)

// QuoteJobs answers the quotes module's one question to this one: does a quote have a job. It only
// reads, and needs no more than the store: the service itself is built on the quotes module.
type QuoteJobs struct{ store Store }

// NewQuoteJobs binds the query.
func NewQuoteJobs(s Store) QuoteJobs { return QuoteJobs{s} }

// ActiveJob is the active job of a quote with the version it has now; false when there is none. It checks
// no role: the caller has shown its actor the quote.
func (q QuoteJobs) ActiveJob(ctx context.Context, orgID, quoteID string) (job Ref, version int, ok bool, err error) {
	j, err := q.store.ActiveOf(ctx, orgID, quoteID)
	if errors.Is(err, ErrNoRow) {
		return Ref{}, 0, false, nil
	}
	if err != nil {
		return Ref{}, 0, false, fmt.Errorf("jobs: of a quote: %w", err)
	}
	return Ref{j.ID, j.Number()}, j.Version, true, nil
}
