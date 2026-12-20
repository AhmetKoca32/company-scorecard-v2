package app_test

import (
	"errors"
	"testing"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

const (
	orgA     = "0190a0b0-0000-7000-8000-00000000000a"
	ownID    = "0190a0b0-2222-7000-8000-000000000001" // a user of orgA
	foreign  = "0190a0b0-2222-7000-8000-000000000003" // a user of another organization
	missing  = "0190a0b0-2222-7000-8000-0000000000ff" // nobody
	actorID  = "0190a0b0-2222-7000-8000-000000000002"
	clientIP = "203.0.113.7"
)

func (r *rig) profileFixture() app.SessionView {
	r.users.profiles[orgA+"/"+ownID] = domain.Profile{ID: ownID, Name: "Ayşe Yılmaz", Role: domain.RoleSales}
	r.users.foreign[foreign] = true
	return app.SessionView{UserID: actorID, OrganizationID: orgA, Role: domain.RoleViewer}
}

func TestProfileReturnsNameAndRole(t *testing.T) {
	r := newRig(t)
	actor := r.profileFixture()
	p, err := r.svc.Profile(r.t(), actor, ownID, clientIP)
	if err != nil || p.Name != "Ayşe Yılmaz" || p.Role != domain.RoleSales || p.ID != ownID {
		t.Fatalf("profile = %+v, %v", p, err)
	}
	if len(r.sink.list) != 0 {
		t.Fatal("reading one's own organization's user is not an audit event")
	}
}

func TestForeignAndMissingProfileAreIndistinguishable(t *testing.T) {
	r := newRig(t)
	actor := r.profileFixture()

	_, errForeign := r.svc.Profile(r.t(), actor, foreign, clientIP)
	callsForeign := r.users.calls
	r.users.calls.profile, r.users.calls.foreign = 0, 0
	_, errMissing := r.svc.Profile(r.t(), actor, missing, clientIP)
	callsMissing := r.users.calls

	if !errors.Is(errForeign, app.ErrNotFound) || errForeign != errMissing { //nolint:errorlint // the very same value is the point
		t.Fatalf("a foreign and a missing id must give the same error: %v vs %v", errForeign, errMissing)
	}
	if callsForeign != callsMissing {
		t.Fatalf("a foreign and a missing id must do the same store work: %+v vs %+v", callsForeign, callsMissing)
	}
	// A malformed id is a 404 too, with no store work at all.
	r.users.calls.profile, r.users.calls.foreign = 0, 0
	if _, err := r.svc.Profile(r.t(), actor, "not-a-uuid", clientIP); !errors.Is(err, app.ErrNotFound) || r.users.calls.profile+r.users.calls.foreign != 0 {
		t.Fatalf("malformed id: %v, calls %+v", err, r.users.calls)
	}
}

func TestForeignAccessIsRecorded(t *testing.T) {
	r := newRig(t)
	actor := r.profileFixture()
	if _, err := r.svc.Profile(r.t(), actor, foreign, clientIP); !errors.Is(err, app.ErrNotFound) {
		t.Fatal(err)
	}
	if len(r.sink.list) != 1 {
		t.Fatalf("want one audit event, got %d", len(r.sink.list))
	}
	e := r.sink.list[0]
	if e.Kind != app.EventCrossTenantAccess || e.ActorID != actorID || e.TenantID != orgA || e.Subject != foreign || e.IP != clientIP || e.Email != "" {
		t.Fatalf("event = %+v", e)
	}
}

func TestMissingAccessIsNotRecorded(t *testing.T) {
	r := newRig(t)
	actor := r.profileFixture()
	for _, id := range []string{missing, "not-a-uuid", ""} {
		if _, err := r.svc.Profile(r.t(), actor, id, clientIP); !errors.Is(err, app.ErrNotFound) {
			t.Fatalf("%q: %v", id, err)
		}
	}
	if len(r.sink.list) != 0 {
		t.Fatalf("a missing id is not a cross-tenant attempt: %+v", r.sink.list)
	}
}

// If the audit side fails, the caller still gets the same 404: the failure is reported, not shown.
func TestSinkFailureStillAnswers404(t *testing.T) {
	r := newRig(t)
	actor := r.profileFixture()
	r.users.foreignErr = errors.New("database is down")
	if _, err := r.svc.Profile(r.t(), actor, foreign, clientIP); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("classification failure must still answer ErrNotFound, got %v", err)
	}
	if len(r.sink.list) != 0 {
		t.Fatal("no event when the check failed")
	}
}

// The audit event is the only trace of a cross-tenant attempt, so a service without a sink must not
// exist: the wiring fails at start instead of losing events quietly (review 0003 round 1, M-1).
func TestNewServiceRefusesMissingAuditSink(t *testing.T) {
	r := newRig(t)
	svc, err := app.NewService(app.Deps{Users: r.users, Throttle: r.throttle, Sessions: r.sessions, Events: r.events}, app.Settings{})
	if !errors.Is(err, app.ErrAuditRequired) || svc != nil {
		t.Fatalf("a nil sink must be refused with ErrAuditRequired, got %v, %v", svc, err)
	}
}

func TestProfileStoreFailureIsNotA404(t *testing.T) {
	r := newRig(t)
	actor := r.profileFixture()
	r.users.profileErr = errors.New("database is down")
	if _, err := r.svc.Profile(r.t(), actor, ownID, clientIP); err == nil || errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a failing store is an error, not a not-found: %v", err)
	}
}
