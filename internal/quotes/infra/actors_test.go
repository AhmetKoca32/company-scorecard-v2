package infra

import (
	"context"
	"errors"
	"testing"

	identity "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

type headers struct {
	seen identity.SessionView
	h    identity.HeaderView
	err  error
}

func (f *headers) Header(_ context.Context, v identity.SessionView) (identity.HeaderView, error) {
	f.seen = v
	return f.h, f.err
}

func (f *headers) Names(_ context.Context, v identity.SessionView, ids []string) (map[string]string, error) {
	f.seen = v
	return map[string]string{ids[0]: f.h.UserName}, f.err
}

func TestActorsReadNamesOfTheirOrganization(t *testing.T) {
	f := &headers{h: identity.HeaderView{UserName: "Ayşe"}}
	got, err := NewActors(f).Names(t.Context(), app.Actor{UserID: "u1", OrganizationID: "o1"}, []string{"u2"})
	if err != nil || got["u2"] != "Ayşe" || f.seen.UserID != "u1" || f.seen.OrganizationID != "o1" {
		t.Fatalf("%v, %v, asked for %+v", got, err, f.seen)
	}
}

func TestActorsReadTheIdentityRecord(t *testing.T) {
	f := &headers{h: identity.HeaderView{UserName: "Ayşe", Role: "sales", OrganizationName: "Acme", TimeZone: "UTC"}}
	a := app.Actor{UserID: "u1", OrganizationID: "o1"}
	p, err := NewActors(f).Profile(t.Context(), a)
	if err != nil || p != (app.Profile{UserName: "Ayşe", Role: "sales", OrganizationName: "Acme", TimeZone: "UTC"}) {
		t.Fatalf("%+v, %v", p, err)
	}
	if f.seen.UserID != "u1" || f.seen.OrganizationID != "o1" {
		t.Fatalf("asked for %+v", f.seen)
	}
	boom := errors.New("boom")
	for give, want := range map[error]error{identity.ErrNotFound: app.ErrActorUnknown, boom: boom} {
		f.err = give
		if _, err := NewActors(f).Profile(t.Context(), a); !errors.Is(err, want) {
			t.Errorf("%v: got %v, want %v", give, err, want)
		}
	}
}
