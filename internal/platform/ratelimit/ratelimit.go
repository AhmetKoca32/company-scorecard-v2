// Package ratelimit is an in-memory sliding-window limiter keyed by string (a client address).
// It is exact on a single instance; with several instances the allowance multiplies by their
// number until a shared store (Redis) replaces it.
package ratelimit

import (
	"sync"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
)

// Limiter allows at most limit events per key within window.
type Limiter struct {
	clock   clock.Clock
	limit   int
	window  time.Duration
	maxKeys int

	mu   sync.Mutex
	hits map[string][]time.Time
}

// New returns a Limiter. maxKeys bounds memory: past it, idle keys are swept and, if still over,
// the key whose latest event is oldest is dropped.
func New(c clock.Clock, limit int, window time.Duration, maxKeys int) *Limiter {
	return &Limiter{clock: c, limit: limit, window: window, maxKeys: maxKeys, hits: map[string][]time.Time{}}
}

// Allow records an event for key and reports whether it is within the allowance. When it is not,
// retryAfter says how long until the oldest counted event leaves the window; a denied event is
// not recorded, so hammering does not push the wait out.
func (l *Limiter) Allow(key string) (ok bool, retryAfter time.Duration) {
	now := l.clock.Now()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()

	ts := l.hits[key]
	keep := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.limit {
		l.hits[key] = keep
		return false, keep[0].Add(l.window).Sub(now)
	}
	if _, known := l.hits[key]; !known && len(l.hits) >= l.maxKeys {
		l.evict(cutoff)
	}
	l.hits[key] = append(keep, now)
	return true, 0
}

// evict frees room for one new key. The caller holds mu.
func (l *Limiter) evict(cutoff time.Time) {
	var oldestKey string
	var oldest time.Time
	for k, ts := range l.hits {
		last := ts[len(ts)-1]
		if !last.After(cutoff) {
			delete(l.hits, k)
			continue
		}
		if oldestKey == "" || last.Before(oldest) {
			oldestKey, oldest = k, last
		}
	}
	if len(l.hits) >= l.maxKeys && oldestKey != "" {
		delete(l.hits, oldestKey)
	}
}

// Len returns the number of tracked keys (for tests).
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.hits)
}
