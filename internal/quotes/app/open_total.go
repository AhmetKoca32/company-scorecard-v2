package app

import (
	"context"
	"fmt"
)

// OpenTotal is the value (in kuruş) and the number of an organization's open quotes.
type OpenTotal struct {
	TotalKurus int64
	Count      int
}

// OpenTotal adds up every open quote of an organization, whoever is responsible for it. It is the
// scorecard's query and only reads. It checks no role: the caller has decided that its viewer may see
// the organization's total. orgID must come from the session.
func (s *Service) OpenTotal(ctx context.Context, orgID string) (OpenTotal, error) {
	t, err := s.d.Store.OpenTotal(ctx, orgID)
	if err != nil {
		return OpenTotal{}, fmt.Errorf("quotes: open total: %w", err)
	}
	return t, nil
}
