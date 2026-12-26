package infra

import (
	"context"
	"errors"
	"testing"

	identity "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
)

type fakeReader struct {
	view identity.HeaderView
	err  error
	seen identity.SessionView
}

func (f *fakeReader) Header(_ context.Context, a identity.SessionView) (identity.HeaderView, error) {
	f.seen = a
	return f.view, f.err
}

func TestHeadersMapsIdentity(t *testing.T) {
	r := &fakeReader{view: identity.HeaderView{UserName: "Ayşe", Role: "finance", OrganizationName: "Acme", TimeZone: "UTC"}}
	got, err := NewHeaders(r).Header(t.Context(), app.Viewer{UserID: "u", OrganizationID: "o"})
	if err != nil || got != (app.Header{UserName: "Ayşe", Role: "finance", OrganizationName: "Acme", TimeZone: "UTC"}) {
		t.Fatalf("header = %+v, %v", got, err)
	}
	if r.seen.UserID != "u" || r.seen.OrganizationID != "o" {
		t.Fatalf("asked identity for %+v", r.seen)
	}
	boom := errors.New("boom")
	for in, want := range map[error]error{identity.ErrNotFound: app.ErrViewerUnknown, boom: boom} {
		r.err = in
		if _, err := NewHeaders(r).Header(t.Context(), app.Viewer{}); !errors.Is(err, want) {
			t.Errorf("%v: want %v, got %v", in, want, err)
		}
	}
}
