package auth

import (
	"sync"
	"time"
)

// Limiter counts failures per key inside a sliding window.
// shortcut: in-memory, resets on restart and not shared across instances; move to Postgres if scaling out.
type Limiter struct {
	mu        sync.Mutex
	max       int
	window    time.Duration
	failures  map[string][]time.Time
	lastPrune time.Time
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, failures: map[string][]time.Time{}}
}

// recent drops expired entries for key and returns what is left. Caller holds mu.
func (l *Limiter) recent(key string, now time.Time) []time.Time {
	kept := l.failures[key][:0]
	for _, at := range l.failures[key] {
		if now.Sub(at) < l.window {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, key)
	} else {
		l.failures[key] = kept
	}
	return kept
}

func (l *Limiter) Blocked(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for _, key := range keys {
		if len(l.recent(key, now)) >= l.max {
			return true
		}
	}
	return false
}

func (l *Limiter) Fail(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.lastPrune) > l.window {
		for key := range l.failures {
			l.recent(key, now)
		}
		l.lastPrune = now
	}
	for _, key := range keys {
		l.failures[key] = append(l.recent(key, now), now)
	}
}

func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}
