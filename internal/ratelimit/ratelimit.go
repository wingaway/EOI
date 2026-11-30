package ratelimit

import (
	"sync"
	"time"
)

// Decider is the minimal contract used by the API.
type Decider interface {
	Allow(key string) bool
}

// PlanDecider supports per-tenant plan limits. A shared implementation lets
// multiple API instances agree on the bucket.
type PlanDecider interface {
	AllowWith(key string, perSecond, burst int) bool
}

// Limiter is a per-key token bucket. It is intentionally process-local: use
// pg.SharedLimiter or an edge limiter for a multi-instance deployment.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64
	burst   float64
	now     func() time.Time
	ops     int
}

type bucket struct {
	tokens float64
	last   time.Time
	rate   float64
	burst  float64
}

func New(perSecond, burst int) *Limiter {
	if perSecond <= 0 {
		perSecond = 100
	}
	if burst <= 0 {
		burst = perSecond * 2
	}
	return &Limiter{buckets: map[string]*bucket{}, rate: float64(perSecond), burst: float64(burst), now: time.Now}
}

func (l *Limiter) Allow(key string) bool {
	return l.AllowWith(key, int(l.rate), int(l.burst))
}

func (l *Limiter) AllowWith(key string, perSecond, burst int) bool {
	if perSecond <= 0 {
		perSecond = 100
	}
	if burst <= 0 {
		burst = perSecond * 2
	}
	rate, capacity := float64(perSecond), float64(burst)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		l.buckets[key] = &bucket{tokens: capacity - 1, last: now, rate: rate, burst: capacity}
		l.evictLocked(now)
		return true
	}
	elapsed := now.Sub(b.last).Seconds()
	b.tokens += elapsed * b.rate
	if b.tokens > b.burst {
		b.tokens = b.burst
	}
	b.last = now
	b.rate = rate
	b.burst = capacity
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *Limiter) evictLocked(now time.Time) {
	l.ops++
	if l.ops%1024 != 0 || len(l.buckets) < 10000 {
		return
	}
	for key, b := range l.buckets {
		if now.Sub(b.last) > 10*time.Minute {
			delete(l.buckets, key)
		}
	}
}
