package domain

import "testing"

func TestEmptyScorecardHasNoFigures(t *testing.T) {
	p := Period{Year: 2026, Quarter: 4, Month: 12}
	s := Empty(p)
	if s.Period != p || s.Heroes != (Heroes{}) {
		t.Fatalf("empty = %+v", s)
	}
	if s.TargetChart == nil || s.OverdueCollections == nil || s.ExpenseBreakdown == nil {
		t.Fatal("the sections are empty lists, not missing ones")
	}
}
