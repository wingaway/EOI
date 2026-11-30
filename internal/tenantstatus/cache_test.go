package tenantstatus

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeBackend struct {
	status string
	err    error
	calls  int64
	delay  time.Duration
}

func (f *fakeBackend) TenantStatus(ctx context.Context, tenantID string) (string, error) {
	atomic.AddInt64(&f.calls, 1)
	if f.delay > 0 {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(f.delay):
		}
	}
	return f.status, f.err
}

func TestCacheHitTTLAndInvalidate(t *testing.T) {
	backend := &fakeBackend{status: "active"}
	cache := New(backend, time.Second)
	now := time.Unix(1000, 0)
	cache.now = func() time.Time { return now }

	status, err := cache.TenantStatus(context.Background(), "demo")
	if err != nil || status != "active" || backend.calls != 1 {
		t.Fatalf("first read: status=%q err=%v calls=%d", status, err, backend.calls)
	}
	now = now.Add(500 * time.Millisecond)
	status, err = cache.TenantStatus(context.Background(), "demo")
	if err != nil || status != "active" || backend.calls != 1 {
		t.Fatalf("cached read: status=%q err=%v calls=%d", status, err, backend.calls)
	}

	cache.Invalidate("demo")
	status, err = cache.TenantStatus(context.Background(), "demo")
	if err != nil || status != "active" || backend.calls != 2 {
		t.Fatalf("invalidated read: status=%q err=%v calls=%d", status, err, backend.calls)
	}
	if got := cache.Stats(); got.Hits != 1 || got.Invalidations != 1 {
		t.Fatalf("unexpected stats: %+v", got)
	}

	now = now.Add(2 * time.Second)
	status, err = cache.TenantStatus(context.Background(), "demo")
	if err != nil || status != "active" || backend.calls != 3 {
		t.Fatalf("expired read: status=%q err=%v calls=%d", status, err, backend.calls)
	}
}

func TestCacheCoalescesConcurrentMisses(t *testing.T) {
	backend := &fakeBackend{status: "active", delay: 80 * time.Millisecond}
	cache := New(backend, time.Second)
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			status, err := cache.TenantStatus(context.Background(), "demo")
			if err == nil && status != "active" {
				err = fmt.Errorf("status=%q", status)
			}
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent read: %v", err)
		}
	}
	if got := atomic.LoadInt64(&backend.calls); got != 1 {
		t.Fatalf("authoritative reads = %d, want 1", got)
	}
	if got := cache.Stats(); got.Loads != 1 || got.Misses != 32 {
		t.Fatalf("unexpected stats: %+v", got)
	}
}

func TestCacheDoesNotCacheErrors(t *testing.T) {
	backend := &fakeBackend{status: "active", err: errors.New("database unavailable")}
	cache := New(backend, time.Second)
	if _, err := cache.TenantStatus(context.Background(), "demo"); err == nil {
		t.Fatal("expected error")
	}
	backend.err = nil
	status, err := cache.TenantStatus(context.Background(), "demo")
	if err != nil || status != "active" {
		t.Fatalf("recovery read: status=%q err=%v", status, err)
	}
	if got := cache.Stats(); got.Errors != 1 || got.Loads != 1 || got.Entries != 1 {
		t.Fatalf("unexpected stats: %+v", got)
	}
}

func TestCacheMetricsRender(t *testing.T) {
	backend := &fakeBackend{status: "suspended"}
	cache := New(backend, 2*time.Second)
	if _, err := cache.TenantStatus(context.Background(), "clinic"); err != nil {
		t.Fatal(err)
	}
	cache.Invalidate("clinic")
	text := cache.PrometheusMetrics()
	for _, name := range []string{
		"eoi_tenant_status_cache_hits_total",
		"eoi_tenant_status_cache_misses_total",
		"eoi_tenant_status_cache_loads_total",
		"eoi_tenant_status_cache_invalidations_total",
		"eoi_tenant_status_cache_entries",
		"eoi_tenant_status_cache_ttl_seconds",
	} {
		if !containsMetric(text, name) {
			t.Fatalf("metric %s missing from:\n%s", name, text)
		}
	}
}

func containsMetric(text, name string) bool {
	for _, line := range splitLines(text) {
		if len(line) >= len(name) && line[:len(name)] == name {
			return true
		}
	}
	return false
}

func splitLines(text string) []string {
	out := []string{}
	current := ""
	for _, r := range text {
		if r == '\n' {
			out = append(out, current)
			current = ""
			continue
		}
		current += string(r)
	}
	if current != "" {
		out = append(out, current)
	}
	return out
}
