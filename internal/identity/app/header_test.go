package app_test

import (
	"errors"
	"testing"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

func TestHeaderFacts(t *testing.T) {
	r := newRig(t)
	want := app.HeaderView{UserName: "Ayşe Yılmaz", Role: domain.RoleSales, OrganizationName: "Acme", TimeZone: "America/New_York"}
	r.users.headers = map[string]app.HeaderView{orgA + "/" + ownID: want}

	// the role comes from the user record, whatever the caller's view says
	got, err := r.svc.Header(r.t(), app.SessionView{UserID: ownID, OrganizationID: orgA, Role: domain.RoleOwner})
	if err != nil || got != want {
		t.Fatalf("header = %+v, %v; want %+v", got, err, want)
	}
	const orgB = "0190a0b0-0000-7000-8000-00000000000b"
	if _, err := r.svc.Header(r.t(), app.SessionView{UserID: ownID, OrganizationID: orgB}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a user outside the organization: want ErrNotFound, got %v", err)
	}
	boom := errors.New("boom")
	r.users.profileErr = boom
	if _, err := r.svc.Header(r.t(), app.SessionView{UserID: ownID, OrganizationID: orgA}); !errors.Is(err, boom) {
		t.Fatalf("a store failure must surface, got %v", err)
	}
}
