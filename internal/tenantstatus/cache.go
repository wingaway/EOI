// Package tenantstatus provides a bounded, fail-closed cache for tenant lifecycle
// status. The platform reads tenant status on every tenant-scoped API request;
// a short TTL cache avoids turning that check into an unconditional PostgreSQL
// round trip while PostgreSQL LISTEN/NOTIFY keeps multiple server instances
// coherent after suspend/resume changes.
package tenantstatus

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Backend is the authoritative status lookup. Implementations must return an
// error when the tenant cannot be read; callers treat an error as unavailable.
type Backend interface {
	TenantStatus(ctx context.Context, tenantID string) (string, error)
}

type entry struct {
	status   string
	loadedAt time.Time
	expires  time.Time
}

type flight struct {
	done   chan struct{}
	status string
	err    error
}

// Stats is a point-in-time snapshot for tests, metrics and operator diagnostics.
type Stats struct {
	Entries       int     `json:"entries"`
	Hits          uint64  `json:"hits"`
	Misses        uint64  `json:"misses"`
	Loads         uint64  `json:"loads"`
	Errors        uint64  `json:"errors"`
	Invalidations uint64  `json:"invalidations"`
	OldestAgeSec  float64 `json:"oldest_age_seconds"`
}

// Cache is safe for concurrent use. A zero or negative TTL disables caching;
// New always installs a positive default so production callers cannot accidentally
// create an unbounded cache.
type Cache struct {
	backend Backend
	ttl     time.Duration
	now     func() time.Time

	mu      sync.Mutex
	entries map[string]entry
	flights map[string]*flight

	hits          uint64
	misses        uint64
	loads         uint64
	errors        uint64
	invalidations uint64
}

// New creates a status cache. TTL is clamped to a minimum of 100ms; use 0
// explicitly through Disabled when a caller wants no cache.
func New(backend Backend, ttl time.Duration) *Cache {
	if ttl <= 0 {
		ttl = 2 * time.Second
	}
	if ttl < 100*time.Millisecond {
		ttl = 100 * time.Millisecond
	}
	return &Cache{
		backend: backend, ttl: ttl, now: time.Now,
		entries: map[string]entry{}, flights: map[string]*flight{},
	}
}

// Disabled returns a cache-like backend that always reads authoritative state.
// It keeps wiring simple for deployments that explicitly disable caching.
type Disabled struct{ Backend Backend }

func (d Disabled) TenantStatus(ctx context.Context, tenantID string) (string, error) {
	if d.Backend == nil {
		return "", fmt.Errorf("tenant status backend is not configured")
	}
	return d.Backend.TenantStatus(ctx, tenantID)
}

// TenantStatus returns a cached status when it is fresh. Concurrent misses for
// the same tenant coalesce into one authoritative read. Errors are never cached,
// and callers must fail closed when the returned error is non-nil.
func (c *Cache) TenantStatus(ctx context.Context, tenantID string) (string, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return "", fmt.Errorf("tenant id is required")
	}
	if c.backend == nil {
		return "", fmt.Errorf("tenant status backend is not configured")
	}

	c.mu.Lock()
	if e, ok := c.entries[tenantID]; ok && c.now().Before(e.expires) {
		c.hits++
		status := e.status
		c.mu.Unlock()
		return status, nil
	}
	c.misses++
	if f, ok := c.flights[tenantID]; ok {
		done := f.done
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-done:
			return f.status, f.err
		}
	}

	f := &flight{done: make(chan struct{})}
	c.flights[tenantID] = f
	c.mu.Unlock()

	status, err := c.backend.TenantStatus(ctx, tenantID)

	c.mu.Lock()
	if err == nil {
		now := c.now()
		c.entries[tenantID] = entry{status: status, loadedAt: now, expires: now.Add(c.ttl)}
		c.loads++
	} else {
		c.errors++
	}
	f.status, f.err = status, err
	delete(c.flights, tenantID)
	close(f.done)
	c.mu.Unlock()
	return status, err
}

// Invalidate removes one tenant. It is called by the PostgreSQL notification
// listener and is safe to call even when no entry exists.
func (c *Cache) Invalidate(tenantID string) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.entries[tenantID]; ok {
		delete(c.entries, tenantID)
		c.invalidations++
	}
}

// InvalidateAll clears the whole cache, normally after listener reconnect where
// notifications may have been missed.
func (c *Cache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.invalidations += uint64(len(c.entries))
	c.entries = map[string]entry{}
}

// TTL exposes the configured freshness bound for operator diagnostics.
func (c *Cache) TTL() time.Duration { return c.ttl }

// Stats returns a consistent snapshot of cache counters.
func (c *Cache) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Stats{
		Entries: len(c.entries), Hits: c.hits, Misses: c.misses,
		Loads: c.loads, Errors: c.errors, Invalidations: c.invalidations,
	}
	now := c.now()
	for _, e := range c.entries {
		age := now.Sub(e.loadedAt).Seconds()
		if age > s.OldestAgeSec {
			s.OldestAgeSec = age
		}
	}
	return s
}

// PrometheusMetrics renders bounded-cardinality cache counters. The output is
// appended to the process /metrics surface by cmd/eoi-core.
func (c *Cache) PrometheusMetrics() string {
	s := c.Stats()
	var b strings.Builder
	b.WriteString("# HELP eoi_tenant_status_cache_hits_total Cached tenant status reads.\n")
	b.WriteString("# TYPE eoi_tenant_status_cache_hits_total counter\n")
	fmt.Fprintf(&b, "eoi_tenant_status_cache_hits_total %d\n", s.Hits)
	b.WriteString("# HELP eoi_tenant_status_cache_misses_total Tenant status cache misses that required an authoritative read.\n")
	b.WriteString("# TYPE eoi_tenant_status_cache_misses_total counter\n")
	fmt.Fprintf(&b, "eoi_tenant_status_cache_misses_total %d\n", s.Misses)
	b.WriteString("# HELP eoi_tenant_status_cache_loads_total Completed authoritative tenant status reads.\n")
	b.WriteString("# TYPE eoi_tenant_status_cache_loads_total counter\n")
	fmt.Fprintf(&b, "eoi_tenant_status_cache_loads_total %d\n", s.Loads)
	b.WriteString("# HELP eoi_tenant_status_cache_errors_total Failed authoritative tenant status reads.\n")
	b.WriteString("# TYPE eoi_tenant_status_cache_errors_total counter\n")
	fmt.Fprintf(&b, "eoi_tenant_status_cache_errors_total %d\n", s.Errors)
	b.WriteString("# HELP eoi_tenant_status_cache_invalidations_total Cache entries removed by invalidation.\n")
	b.WriteString("# TYPE eoi_tenant_status_cache_invalidations_total counter\n")
	fmt.Fprintf(&b, "eoi_tenant_status_cache_invalidations_total %d\n", s.Invalidations)
	b.WriteString("# HELP eoi_tenant_status_cache_entries Current cached tenant status entries.\n")
	b.WriteString("# TYPE eoi_tenant_status_cache_entries gauge\n")
	fmt.Fprintf(&b, "eoi_tenant_status_cache_entries %d\n", s.Entries)
	b.WriteString("# HELP eoi_tenant_status_cache_oldest_age_seconds Age of the oldest cached tenant status.\n")
	b.WriteString("# TYPE eoi_tenant_status_cache_oldest_age_seconds gauge\n")
	fmt.Fprintf(&b, "eoi_tenant_status_cache_oldest_age_seconds %.3f\n", s.OldestAgeSec)
	b.WriteString("# HELP eoi_tenant_status_cache_ttl_seconds Configured maximum status staleness.\n")
	b.WriteString("# TYPE eoi_tenant_status_cache_ttl_seconds gauge\n")
	fmt.Fprintf(&b, "eoi_tenant_status_cache_ttl_seconds %.3f\n", c.ttl.Seconds())
	return b.String()
}
