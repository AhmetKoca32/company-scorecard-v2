package app_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

func TestNamesAskInsideTheActorsOrganization(t *testing.T) {
	r := newRig(t)
	actor := r.profileFixture()
	r.users.profiles["another/"+foreign] = domain.Profile{ID: foreign, Name: "Yabancı"}
	got, err := r.svc.Names(r.t(), actor, []string{ownID, foreign, missing, "not-a-uuid", ""})
	if err != nil || len(got) != 1 || got[ownID] != "Ayşe Yılmaz" {
		t.Fatalf("%v, %v", got, err)
	}
	if r.users.named.org != orgA || !slices.Equal(r.users.named.ids, []string{ownID, foreign, missing}) {
		t.Errorf("the store was asked for %+v", r.users.named)
	}
	r.users.named.ids = nil
	if got, err := r.svc.Names(r.t(), actor, []string{"x"}); err != nil || got == nil || len(got) != 0 || r.users.named.ids != nil {
		t.Errorf("nothing to ask for: %v, %v", got, err)
	}
	r.users.profileErr = errors.New("database is down")
	if _, err := r.svc.Names(r.t(), actor, []string{ownID}); err == nil {
		t.Error("a failing store is an error")
	}
}
