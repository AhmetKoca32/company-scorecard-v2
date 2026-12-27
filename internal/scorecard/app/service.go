package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/orgtime"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/domain"
)

// readers are the roles that may read the scorecard: all four of today. A role added later is
// refused until it is added here (default-deny, docs/security.md).
var readers = map[string]bool{"owner": true, "sales": true, "finance": true, "viewer": true}

// Service answers the scorecard queries.
type Service struct {
	headers  Headers
	pipeline Pipeline
	clock    Clock
	log      *slog.Logger
}

// NewService builds a Service. A nil logger means the default one.
func NewService(h Headers, p Pipeline, c Clock, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{headers: h, pipeline: p, clock: c, log: log}
}

// Result is a scorecard with its header.
type Result struct {
	Header    Header
	Scorecard domain.Scorecard
}

// Get returns the scorecard of the viewer's own organization for the current period of its calendar.
func (s *Service) Get(ctx context.Context, v Viewer) (Result, error) {
	h, err := s.headers.Header(ctx, v)
	if err != nil {
		return Result{}, fmt.Errorf("scorecard: header: %w", err)
	}
	if !readers[h.Role] {
		return Result{}, ErrForbidden
	}
	loc, ok := orgtime.LocationOrDefault(h.TimeZone)
	if !ok {
		s.log.WarnContext(ctx, "organization time zone unusable, default applied", "tenant_id", v.OrganizationID, "timezone", h.TimeZone)
	}
	open, err := s.pipeline.OpenQuotes(ctx, v.OrganizationID)
	if err != nil {
		return Result{}, fmt.Errorf("scorecard: open quotes: %w", err) // a failure is not "no data"
	}
	card := domain.Empty(domain.PeriodOf(s.clock.Now(), loc))
	if open.Count > 0 {
		card.Heroes.OpenQuotes = &domain.OpenQuotes{TotalKurus: open.TotalKurus, Count: open.Count}
	}
	return Result{Header: h, Scorecard: card}, nil
}
