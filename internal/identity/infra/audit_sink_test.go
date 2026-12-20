package infra_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
)

// slowLog is an EventLog whose Record waits for release, so a test can hold the worker.
type slowLog struct {
	mu       sync.Mutex
	written  []app.Event
	release  chan struct{}
	entered  chan struct{}
	deadline bool // every Record saw a context with a deadline and not yet cancelled
	fail     error
}

func newSlowLog() *slowLog {
	return &slowLog{release: make(chan struct{}), entered: make(chan struct{}, 16), deadline: true}
}

func (l *slowLog) Record(ctx context.Context, e app.Event) error {
	l.entered <- struct{}{}
	<-l.release
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := ctx.Deadline(); !ok || ctx.Err() != nil {
		l.deadline = false
	}
	l.written = append(l.written, e)
	return l.fail
}

func (l *slowLog) count() int { l.mu.Lock(); defer l.mu.Unlock(); return len(l.written) }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// TestAuditSinkNeverBlocksAndDrops: with the worker held, Enqueue returns at once however many events
// come, the overflow is counted, what fits is written after release, and Enqueue after Close is safe.
func TestAuditSinkNeverBlocksAndDrops(t *testing.T) {
	l := newSlowLog()
	s := infra.NewAuditSink(l, 2, time.Second, clock.NewFake(time.Unix(0, 0)), quiet())

	s.Enqueue(app.Event{Kind: "e0"})
	<-l.entered // the worker holds e0 inside Record

	finished := make(chan struct{})
	go func() {
		for i := 1; i <= 5; i++ { // 2 fit in the queue, 3 are dropped
			s.Enqueue(app.Event{Kind: "e"})
		}
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("Enqueue blocked on a full queue")
	}
	if got := s.Dropped(); got != 3 {
		t.Fatalf("want 3 dropped events, got %d", got)
	}

	close(l.release)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := s.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := l.count(); got != 3 { // e0 and the two that fit
		t.Fatalf("want 3 events written, got %d", got)
	}
	l.mu.Lock()
	ok := l.deadline
	l.mu.Unlock()
	if !ok {
		t.Fatal("a write must run with its own bounded context")
	}

	s.Enqueue(app.Event{Kind: "late"}) // after Close: no panic, counted
	if got := s.Dropped(); got != 4 {
		t.Fatalf("an event after Close must be counted as dropped, got %d", got)
	}
	if err := s.Close(ctx); err != nil {
		t.Fatalf("a second Close must be harmless: %v", err)
	}
}

// Close drains what is queued; a Close whose context ends first reports it and does not hang.
func TestAuditSinkCloseDrainsAndHonoursItsContext(t *testing.T) {
	l := newSlowLog()
	close(l.release) // nothing held
	s := infra.NewAuditSink(l, 8, time.Second, clock.NewFake(time.Unix(0, 0)), quiet())
	for range 5 {
		s.Enqueue(app.Event{Kind: "e"})
	}
	if err := s.Close(t.Context()); err != nil || l.count() != 5 {
		t.Fatalf("close must drain: err=%v written=%d", err, l.count())
	}

	held := newSlowLog()
	s2 := infra.NewAuditSink(held, 2, time.Second, clock.NewFake(time.Unix(0, 0)), quiet())
	s2.Enqueue(app.Event{Kind: "stuck"})
	<-held.entered
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := s2.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want the context's error while the worker is held, got %v", err)
	}
	close(held.release)
}

// countLog is an EventLog that only counts, so many events can pass through quickly.
type countLog struct{ n atomic.Int64 }

func (l *countLog) Record(context.Context, app.Event) error { l.n.Add(1); return nil }

// Enqueue racing with Close: every event is either written or counted as dropped, none stays in the
// queue unseen (review 0003 round 1, L-1). Repeated so the interleaving shows up under -race.
func TestAuditSinkEveryEventIsWrittenOrCounted(t *testing.T) {
	for round := 0; round < 200; round++ {
		l := &countLog{}
		s := infra.NewAuditSink(l, 64, time.Second, clock.NewFake(time.Unix(0, 0)), quiet())
		const senders, each = 8, 50
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < senders; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				for j := 0; j < each; j++ {
					s.Enqueue(app.Event{Kind: "race"})
				}
			}()
		}
		close(start)
		if err := s.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		if got := l.n.Load() + int64(s.Dropped()); got != senders*each {
			t.Fatalf("round %d: written+dropped = %d, want %d (an event was neither written nor counted)", round, got, senders*each)
		}
	}
}
