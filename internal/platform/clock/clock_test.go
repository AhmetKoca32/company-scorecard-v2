package clock

import (
	"testing"
	"time"
)

func TestFakeAdvance(t *testing.T) {
	start := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	f := NewFake(start)
	if !f.Now().Equal(start) {
		t.Fatalf("want %v, got %v", start, f.Now())
	}
	f.Advance(15 * time.Minute)
	if want := start.Add(15 * time.Minute); !f.Now().Equal(want) {
		t.Fatalf("want %v, got %v", want, f.Now())
	}
}

func TestRealIsRecent(t *testing.T) {
	if d := time.Since(Real{}.Now()); d < 0 || d > time.Minute {
		t.Fatalf("real clock off by %v", d)
	}
}
