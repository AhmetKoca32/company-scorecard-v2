package app

import (
	"context"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
)

// Names gives the names of users by id, always inside the actor's own organization. An id that is not
// one of the organization's, malformed or another organization's, is missing from the answer. A
// disabled user keeps the name: the records they made stay.
func (s *Service) Names(ctx context.Context, actor SessionView, ids []string) (map[string]string, error) {
	valid := make([]string, 0, len(ids))
	for _, id := range ids {
		if tenant.ValidID(id) {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return map[string]string{}, nil
	}
	return s.Users.NamesByID(ctx, actor.OrganizationID, valid)
}
