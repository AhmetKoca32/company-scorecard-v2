package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/domain"
)

type fakeHeaders struct {
	h    app.Header
	err  error
	seen app.Viewer
}

func (f *fakeHeaders) Header(_ context.Context, v app.Viewer) (app.Header, error) {
	f.seen = v
	return f.h, f.err
}

var viewer = app.Viewer{UserID: "u1", OrganizationID: "o1"}

func get(t *testing.T, f *fakeHeaders) (app.Result, string, error) {
	t.Helper()
	var logs bytes.Buffer
	clk := clock.NewFake(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC))
	res, err := app.NewService(f, clk, slog.New(slog.NewTextHandler(&logs, nil))).Get(t.Context(), viewer)
	return res, logs.String(), err
}

func TestScorecardIsEmptyWithoutData(t *testing.T) {
	f := &fakeHeaders{h: app.Header{UserName: "Ayşe", Role: "sales", OrganizationName: "Acme"}}
	res, logs, err := get(t, f)
	if err != nil || res.Header != f.h || f.seen != viewer {
		t.Fatalf("got %+v, %v for %+v", res, err, f.seen)
	}
	want := domain.Period{Year: 2027, Quarter: 1, Month: time.January} // no zone set: Istanbul's calendar
	if res.Scorecard.Period != want || res.Scorecard.Heroes != (domain.Heroes{}) {
		t.Fatalf("scorecard = %+v", res.Scorecard)
	}
	if n := len(res.Scorecard.TargetChart) + len(res.Scorecard.OverdueCollections) + len(res.Scorecard.ExpenseBreakdown); n != 0 {
		t.Fatalf("sections must be empty, got %d entries", n)
	}
	if logs != "" {
		t.Fatalf("no time zone is not a fault: %s", logs)
	}
}

func TestScorecardUsesTheOrganizationsTimeZone(t *testing.T) {
	f := &fakeHeaders{h: app.Header{Role: "owner", TimeZone: "America/New_York"}}
	if res, _, err := get(t, f); err != nil || res.Scorecard.Period != (domain.Period{Year: 2026, Quarter: 4, Month: time.December}) {
		t.Fatalf("New York: %+v, %v", res.Scorecard.Period, err)
	}
	f.h.TimeZone = "Mars/Olympus"
	res, logs, err := get(t, f)
	if err != nil || res.Scorecard.Period.Year != 2027 {
		t.Fatalf("an unusable zone falls back to the default: %+v, %v", res.Scorecard.Period, err)
	}
	if !strings.Contains(logs, "Mars/Olympus") || !strings.Contains(logs, "tenant_id=o1") {
		t.Fatalf("an unusable zone is reported with its organization: %q", logs)
	}
}

func TestScorecardRefusesUnknownRole(t *testing.T) {
	for _, role := range []string{"owner", "sales", "finance", "viewer"} {
		if _, _, err := get(t, &fakeHeaders{h: app.Header{Role: role}}); err != nil {
			t.Errorf("%s may read, got %v", role, err)
		}
	}
	for _, role := range []string{"", "Owner", "admin", "auditor"} {
		if res, _, err := get(t, &fakeHeaders{h: app.Header{Role: role, OrganizationName: "Acme"}}); !errors.Is(err, app.ErrForbidden) || res.Header != (app.Header{}) {
			t.Errorf("%q must be refused with nothing returned, got %+v, %v", role, res, err)
		}
	}
}

func TestScorecardPassesHeaderFailureOn(t *testing.T) {
	for _, want := range []error{app.ErrViewerUnknown, errors.New("boom")} {
		if _, _, err := get(t, &fakeHeaders{err: want}); !errors.Is(err, want) {
			t.Errorf("want %v, got %v", want, err)
		}
	}
}
