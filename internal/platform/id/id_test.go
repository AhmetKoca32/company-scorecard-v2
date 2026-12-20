package id

import (
	"regexp"
	"testing"
	"time"
)

var v7 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewIsV7AndUnique(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for range 100 {
		s, err := New(now)
		if err != nil || !v7.MatchString(s) || seen[s] {
			t.Fatalf("bad id %q err=%v", s, err)
		}
		seen[s] = true
	}
}

func TestNewSortsByTime(t *testing.T) {
	a, _ := New(time.UnixMilli(1000))
	b, _ := New(time.UnixMilli(2000))
	if a >= b {
		t.Fatalf("%s should sort before %s", a, b)
	}
}
