// Package ratelimit provides an in-memory token bucket limiter.
package ratelimit

import (
	"sync"
	"time"
)

// Limiter allows each key a burst of perMinute events, refilled evenly over a
// minute. State is per process, so N replicas allow up to N times the limit.
type Limiter struct {
	burst float64
	now   func() time.Time

	mu        sync.Mutex
	buckets   map[string]bucket
	nextSweep time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// New returns a Limiter, or nil if perMinute is not positive. A nil Limiter
// allows everything.
func New(perMinute int) *Limiter {
	if perMinute <= 0 {
		return nil
	}
	return &Limiter{burst: float64(perMinute), now: time.Now, buckets: make(map[string]bucket)}
}

// Allow takes one token from key's bucket. If there is none, it returns false
// and how long until there will be.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweep(now)
	b, ok := l.buckets[key]
	if !ok {
		b = bucket{tokens: l.burst, last: now}
	}
	perSecond := l.burst / 60
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*perSecond)
	b.last = now
	allowed := b.tokens >= 1
	if allowed {
		b.tokens--
	}
	l.buckets[key] = b
	if allowed {
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) / perSecond * float64(time.Second))
}

// sweep drops buckets idle for a minute. Those are full again, which is the
// same as not existing, so memory is bounded by the keys seen in ~2 minutes.
func (l *Limiter) sweep(now time.Time) {
	if now.Before(l.nextSweep) {
		return
	}
	l.nextSweep = now.Add(time.Minute)
	for k, b := range l.buckets {
		if now.Sub(b.last) >= time.Minute {
			delete(l.buckets, k)
		}
	}
}
