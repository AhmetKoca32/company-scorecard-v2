package infra

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
)

// AuditSink takes events off the request path: Enqueue hands one to a bounded queue and returns at
// once, a single worker writes it with its own context (so a client that hangs up right after its
// answer does not cancel the write). It exists so that answering a request for another organization's
// record costs the client no more time than answering for a missing one (spec 0003, AC-8).
//
// Cost of the design, accepted in plan 0003 (Q-5): an event is lost if the process dies with it still
// queued or if the queue is full; losses are counted and logged, never shown to a client.
type AuditSink struct {
	log     app.EventLog
	logger  *slog.Logger
	clk     clock.Clock
	timeout time.Duration

	q       chan app.Event
	done    chan struct{}
	mu      sync.RWMutex // Enqueue holds it shared, Close exclusive: no send can start once Close has set stopped
	stopped bool
	wg      sync.WaitGroup

	dropped    atomic.Uint64
	reported   atomic.Uint64 // drops already named in a log line
	lastReport atomic.Int64  // unix nanoseconds of the last drop report
}

// dropReportEvery bounds the drop log line so a full queue does not turn into a log flood.
const dropReportEvery = 30 * time.Second

// NewAuditSink starts the worker. size bounds the queue, timeout bounds one write.
func NewAuditSink(log app.EventLog, size int, timeout time.Duration, clk clock.Clock, logger *slog.Logger) *AuditSink {
	if logger == nil {
		logger = slog.Default()
	}
	s := &AuditSink{log: log, logger: logger, clk: clk, timeout: timeout,
		q: make(chan app.Event, size), done: make(chan struct{})}
	s.wg.Add(1)
	go s.run()
	return s
}

// Enqueue never blocks and never panics, also after Close. A full queue or a closed sink drops the event.
func (s *AuditSink) Enqueue(e app.Event) {
	s.mu.RLock()
	if s.stopped {
		s.mu.RUnlock()
		s.drop()
		return
	}
	select {
	case s.q <- e:
		s.mu.RUnlock()
	default:
		s.mu.RUnlock()
		s.drop()
	}
}

// Dropped is the number of events lost so far.
func (s *AuditSink) Dropped() uint64 { return s.dropped.Load() }

func (s *AuditSink) drop() {
	n := s.dropped.Add(1)
	now := s.clk.Now().UnixNano()
	last := s.lastReport.Load()
	if time.Duration(now-last) < dropReportEvery || !s.lastReport.CompareAndSwap(last, now) {
		return
	}
	prev := s.reported.Swap(n)
	s.logger.Error("audit events dropped", "dropped_total", n, "since_last_report", n-prev)
}

func (s *AuditSink) run() {
	defer s.wg.Done()
	for {
		select {
		case e := <-s.q:
			s.write(e)
		case <-s.done:
			for { // drain what is queued, then stop
				select {
				case e := <-s.q:
					s.write(e)
				default:
					return
				}
			}
		}
	}
}

func (s *AuditSink) write(e app.Event) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	if err := s.log.Record(ctx, e); err != nil {
		s.logger.Error("audit event write failed", "kind", e.Kind, "err", err)
	}
}

// Close stops taking events, writes what is queued and waits for the worker, until ctx ends. The queue
// channel is never closed, so an Enqueue running during shutdown cannot panic.
func (s *AuditSink) Close(ctx context.Context) error {
	s.mu.Lock() // waits for sends in flight; after this every Enqueue is a counted drop, so the worker's final drain sees all that was queued
	if s.stopped {
		s.mu.Unlock()
		return nil
	}
	s.stopped = true
	s.mu.Unlock()
	close(s.done)
	finished := make(chan struct{})
	go func() { s.wg.Wait(); close(finished) }()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
