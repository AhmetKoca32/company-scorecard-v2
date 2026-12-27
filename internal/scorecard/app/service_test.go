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

type fakePipeline struct {
	open app.OpenQuotes
	err  error
	org  string
}

func (f *fakePipeline) OpenQuotes(_ context.Context, org string) (app.OpenQuotes, error) {
	f.org = org
	return f.open, f.err
}

var viewer = app.Viewer{UserID: "u1", OrganizationID: "o1"}

func get(t *testing.T, f *fakeHeaders) (app.Result, string, error) {
	t.Helper()
	var logs bytes.Buffer
	clk := clock.NewFake(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC))
	res, err := app.NewService(f, &fakePipeline{}, clk, slog.New(slog.NewTextHandler(&logs, nil))).Get(t.Context(), viewer)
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

func TestScorecardShowsOpenQuotes(t *testing.T) {
	clk := clock.NewFake(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	for _, role := range []string{"owner", "sales", "finance", "viewer"} { // the same figure for all four
		p := &fakePipeline{open: app.OpenQuotes{TotalKurus: 185_500_000, Count: 3}}
		res, err := app.NewService(&fakeHeaders{h: app.Header{Role: role}}, p, clk, nil).Get(t.Context(), viewer)
		if err != nil || p.org != viewer.OrganizationID {
			t.Fatalf("%s: %v for %q", role, err, p.org)
		}
		h := res.Scorecard.Heroes
		if h.OpenQuotes == nil || *h.OpenQuotes != (domain.OpenQuotes{TotalKurus: 185_500_000, Count: 3}) {
			t.Errorf("%s: open quotes = %+v", role, h.OpenQuotes)
		}
		if h.QuarterTarget != nil || h.MonthNet != nil || h.Overdue != nil {
			t.Errorf("%s: the other three have no data yet: %+v", role, h)
		}
	}
}

func TestScorecardOpenQuotesFailureIsAnError(t *testing.T) {
	boom := errors.New("boom")
	res, err := app.NewService(&fakeHeaders{h: app.Header{Role: "owner"}}, &fakePipeline{err: boom}, clock.NewFake(time.Now()), nil).Get(t.Context(), viewer)
	if !errors.Is(err, boom) || res.Header != (app.Header{}) {
		t.Fatalf("a failed total must not look like no quotes: %+v, %v", res, err)
	}
	p := &fakePipeline{}
	if _, err := app.NewService(&fakeHeaders{h: app.Header{Role: "admin"}}, p, clock.NewFake(time.Now()), nil).Get(t.Context(), viewer); !errors.Is(err, app.ErrForbidden) || p.org != "" {
		t.Fatalf("a refused role reads no total: %v, asked for %q", err, p.org)
	}
}
