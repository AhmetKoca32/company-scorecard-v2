package ratelimit

import (
	"fmt"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
)

var t0 = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

func TestRateLimitEleventhRequest(t *testing.T) {
	c := clock.NewFake(t0)
	l := New(c, 10, time.Minute, 100)
	for i := 1; i <= 10; i++ {
		if ok, _ := l.Allow("1.2.3.4"); !ok {
			t.Fatalf("request %d of 10 must be allowed", i)
		}
		c.Advance(time.Second)
	}
	ok, wait := l.Allow("1.2.3.4") // 10 seconds after the first
	if ok || wait != 50*time.Second {
		t.Fatalf("11th request must be denied with 50s to wait, got ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.Allow("5.6.7.8"); !ok {
		t.Fatal("another address has its own allowance")
	}
	c.Advance(50 * time.Second) // the first request leaves the window
	if ok, _ := l.Allow("1.2.3.4"); !ok {
		t.Fatal("allowed again once the oldest event is out of the window")
	}
}

func TestRateLimitDeniedRequestsDoNotExtendTheWait(t *testing.T) {
	c := clock.NewFake(t0)
	l := New(c, 2, time.Minute, 100)
	l.Allow("a")
	l.Allow("a")
	for range 50 {
		c.Advance(time.Second)
		l.Allow("a") // hammering
	}
	c.Advance(10 * time.Second) // 60s after the first allowed event
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("denied requests must not be recorded")
	}
}

func TestRateLimitEviction(t *testing.T) {
	c := clock.NewFake(t0)
	l := New(c, 10, time.Minute, 50)
	for i := range 500 {
		l.Allow(fmt.Sprintf("10.0.%d.%d", i/250, i%250))
		c.Advance(10 * time.Millisecond)
		if l.Len() > 50 {
			t.Fatalf("tracked keys exceeded the cap: %d", l.Len())
		}
	}
	c.Advance(2 * time.Minute) // everything is idle: a new key sweeps the table
	l.Allow("fresh")
	if l.Len() != 1 {
		t.Fatalf("idle keys must be swept, %d remain", l.Len())
	}
}
