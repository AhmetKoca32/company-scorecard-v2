package domain

import (
	"testing"
	"time"
)

// AC-10: 31 December, 23:30 UTC.
func TestThisMonth(t *testing.T) {
	at := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	for zone, want := range map[string]string{"Europe/Istanbul": "2027-01", "America/New_York": "2026-12"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		if got := MonthOf(at, loc).String(); got != want {
			t.Errorf("%s: %s, want %s", zone, got, want)
		}
	}
}

func TestMonths(t *testing.T) {
	for _, s := range []string{"2026-12", "2027-01", "9999-12"} {
		m, ok := ParseMonth(s)
		if !ok || m.String() != s || m.First().Format("2006-01-02") != s+"-01" {
			t.Errorf("%s: %s %v", s, m, ok)
		}
	}
	for _, s := range []string{"", "2026-13", "2026-00", "2026-1", "1999-12", "2026-12-01", " 2026-12", "2026-12\n"} {
		if m, ok := ParseMonth(s); ok {
			t.Errorf("%q read as %s", s, m)
		}
	}
}

func TestJobNumber(t *testing.T) {
	for seq, want := range map[int]string{1: "İŞ-001", 42: "İŞ-042", 999: "İŞ-999", 1000: "İŞ-1000"} {
		if got := Number(seq); got != want {
			t.Errorf("%d: %s, want %s", seq, got, want)
		}
	}
}

// AC-24: six months over the new year; what lies outside them is not added.
func TestByMonth(t *testing.T) {
	present := Month(2026*12 + 10)
	got := ByMonth(present, []Line{{present - 1, 9}, {present, 1}, {present, 2}, {present + 2, 4}, {present + 5, 8}, {present + 6, 9}})
	want := []MonthTotal{{present, 3}, {present + 1, 0}, {present + 2, 4}, {present + 3, 0}, {present + 4, 0}, {present + 5, 8}}
	if len(got) != len(want) || got[2].Month.String() != "2027-01" {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("month %d: %v, want %v", i, got[i], want[i])
		}
	}
}

// AC-18, cell by cell.
func TestJobAccessMatrix(t *testing.T) {
	all := []Action{ReadJobs, OpenFromQuote, OpenDirect, ChangePlan, CancelJob, UndoWin}
	for role, want := range map[Role][6]bool{
		RoleOwner:   {true, true, true, true, true, true},
		RoleSales:   {true, true, false, false, false, false},
		RoleFinance: {true, false, false, false, false, false},
		RoleViewer:  {}, "": {}, "Owner": {}, "admin": {},
	} {
		for i, a := range all {
			if got := role.May(a); got != want[i] {
				t.Errorf("%q %s: %v, want %v", role, a, got, want[i])
			}
		}
		if role.May("delete_job") {
			t.Errorf("%q may do what no one listed", role)
		}
	}
	for role, want := range map[Role]bool{RoleOwner: true, RoleFinance: true, RoleSales: false, RoleViewer: false, "": false} {
		if role.SeesEveryJob() != want {
			t.Errorf("%q sees every job: want %v", role, want)
		}
	}
}
