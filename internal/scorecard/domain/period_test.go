package domain

import (
	"testing"
	"time"
)

func TestPeriodFollowsOrganizationTimezone(t *testing.T) {
	newYear := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		zone string
		now  time.Time
		want Period
		key  string
	}{
		{"Europe/Istanbul", newYear, Period{2027, 1, time.January}, "2027-01"},
		{"America/New_York", newYear, Period{2026, 4, time.December}, "2026-12"},
		{"UTC", newYear, Period{2026, 4, time.December}, "2026-12"},
		// the last instant of a quarter and the first of the next, on the organization's calendar
		{"Europe/Istanbul", time.Date(2026, 3, 31, 20, 59, 59, 0, time.UTC), Period{2026, 1, time.March}, "2026-03"},
		{"Europe/Istanbul", time.Date(2026, 3, 31, 21, 0, 0, 0, time.UTC), Period{2026, 2, time.April}, "2026-04"},
	} {
		loc, ok := LocationOrDefault(c.zone)
		if !ok {
			t.Fatalf("%s must load", c.zone)
		}
		if got := PeriodOf(c.now, loc); got != c.want || got.MonthKey() != c.key {
			t.Errorf("%s at %s: got %+v (%s), want %+v (%s)", c.zone, c.now, got, got.MonthKey(), c.want, c.key)
		}
	}
	for m := time.January; m <= time.December; m++ {
		want := map[time.Month]int{1: 1, 2: 1, 3: 1, 4: 2, 5: 2, 6: 2, 7: 3, 8: 3, 9: 3, 10: 4, 11: 4, 12: 4}[m]
		if got := PeriodOf(time.Date(2026, m, 15, 0, 0, 0, 0, time.UTC), time.UTC).Quarter; got != want {
			t.Errorf("%s is in quarter %d, got %d", m, want, got)
		}
	}
}

func TestLocationDefaultsToIstanbul(t *testing.T) {
	for name, wantOK := range map[string]bool{"": true, "Local": false, "Mars/Olympus": false, "../etc/passwd": false} {
		loc, ok := LocationOrDefault(name)
		if loc.String() != DefaultTimeZone || ok != wantOK {
			t.Errorf("%q: got %s ok=%v, want %s ok=%v", name, loc, ok, DefaultTimeZone, wantOK)
		}
	}
}
