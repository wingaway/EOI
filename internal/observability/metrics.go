// Package observability exposes a dependency-free Prometheus text surface
// for the local runtime. It reports bounded route templates, never raw URLs,
// so tenant and order identifiers never land in metric labels.
package observability

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type requestKey struct {
	method string
	route  string
	status int
}

type durationStat struct {
	count   uint64
	sum     float64
	buckets []uint64
}

var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type Registry struct {
	started   time.Time
	mu        sync.Mutex
	requests  map[requestKey]uint64
	durations map[requestKey]*durationStat
	extras    []func() string
	inFlight  int64
}

func NewRegistry() *Registry {
	return &Registry{started: time.Now().UTC(), requests: map[requestKey]uint64{}, durations: map[requestKey]*durationStat{}}
}

// AddCollector appends a bounded-cardinality metric block to /metrics. It is
// used by optional components such as the tenant status cache without making
// the core registry depend on them.
func (r *Registry) AddCollector(collector func() string) {
	if collector == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.extras = append(r.extras, collector)
}

func (r *Registry) Begin() func(route string, status int, elapsed time.Duration) {
	atomic.AddInt64(&r.inFlight, 1)
	start := time.Now()
	return func(route string, status int, elapsed time.Duration) {
		atomic.AddInt64(&r.inFlight, -1)
		if elapsed <= 0 {
			elapsed = time.Since(start)
		}
		r.Observe("HTTP", route, status, elapsed)
	}
}

func (r *Registry) Observe(method, route string, status int, elapsed time.Duration) {
	route = normalizeRoute(route)
	method = strings.TrimSpace(method)
	if method == "" {
		method = "HTTP"
	}
	key := requestKey{method: method, route: route, status: status}
	r.mu.Lock()
	r.requests[key]++
	stat := r.durations[key]
	if stat == nil {
		stat = &durationStat{buckets: make([]uint64, len(durationBuckets)+1)}
		r.durations[key] = stat
	}
	seconds := elapsed.Seconds()
	stat.count++
	stat.sum += seconds
	for i, limit := range durationBuckets {
		if seconds <= limit {
			stat.buckets[i]++
		}
	}
	stat.buckets[len(durationBuckets)]++
	r.mu.Unlock()
}

func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(r.Render()))
	})
}

func (r *Registry) Render() string {
	var b strings.Builder
	r.mu.Lock()
	extras := append([]func() string(nil), r.extras...)
	r.mu.Unlock()
	b.WriteString("# HELP eoi_http_requests_total HTTP requests observed by method, route template and status.\n")
	b.WriteString("# TYPE eoi_http_requests_total counter\n")
	r.mu.Lock()
	keys := make([]requestKey, 0, len(r.requests))
	for key := range r.requests {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].route != keys[j].route {
			return keys[i].route < keys[j].route
		}
		if keys[i].method != keys[j].method {
			return keys[i].method < keys[j].method
		}
		return keys[i].status < keys[j].status
	})
	for _, key := range keys {
		fmt.Fprintf(&b, "eoi_http_requests_total{method=%q,route=%q,status=%q} %d\n", key.method, key.route, fmt.Sprintf("%d", key.status), r.requests[key])
	}
	b.WriteString("# HELP eoi_http_request_duration_seconds HTTP request latency histogram.\n")
	b.WriteString("# TYPE eoi_http_request_duration_seconds histogram\n")
	for _, key := range keys {
		stat := r.durations[key]
		if stat == nil {
			continue
		}
		labels := fmt.Sprintf("method=%q,route=%q,status=%q", key.method, key.route, fmt.Sprintf("%d", key.status))
		for i, limit := range durationBuckets {
			fmt.Fprintf(&b, "eoi_http_request_duration_seconds_bucket{%s,le=%q} %d\n", labels, fmt.Sprintf("%g", limit), stat.buckets[i])
		}
		fmt.Fprintf(&b, "eoi_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\n", labels, stat.count)
		fmt.Fprintf(&b, "eoi_http_request_duration_seconds_sum{%s} %.6f\n", labels, stat.sum)
		fmt.Fprintf(&b, "eoi_http_request_duration_seconds_count{%s} %d\n", labels, stat.count)
	}
	r.mu.Unlock()
	b.WriteString("# HELP eoi_http_inflight_requests Current in-flight HTTP requests.\n")
	b.WriteString("# TYPE eoi_http_inflight_requests gauge\n")
	fmt.Fprintf(&b, "eoi_http_inflight_requests %d\n", atomic.LoadInt64(&r.inFlight))
	b.WriteString("# HELP eoi_process_uptime_seconds Process uptime in seconds.\n")
	b.WriteString("# TYPE eoi_process_uptime_seconds gauge\n")
	fmt.Fprintf(&b, "eoi_process_uptime_seconds %.3f\n", time.Since(r.started).Seconds())
	for _, collector := range extras {
		block := collector()
		if block == "" {
			continue
		}
		b.WriteString(block)
		if !strings.HasSuffix(block, "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func normalizeRoute(route string) string {
	route = strings.TrimSpace(route)
	if route == "" {
		return "unknown"
	}
	// Pattern values from net/http look like "GET /v1/tenants/{tenant}/...";
	// keep only the path.
	if space := strings.IndexByte(route, ' '); space >= 0 {
		route = strings.TrimSpace(route[space+1:])
	}
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	// A concrete fallback path is bounded to avoid high-cardinality labels.
	parts := strings.Split(strings.Trim(route, "/"), "/")
	if len(parts) > 6 {
		parts = parts[:6]
	}
	for i, part := range parts {
		if looksLikeIdentifier(part) {
			parts[i] = "{id}"
		}
	}
	return "/" + strings.Join(parts, "/")
}

func looksLikeIdentifier(part string) bool {
	if part == "" {
		return false
	}
	if strings.HasPrefix(part, "order_") || strings.HasPrefix(part, "tenant_") || strings.HasPrefix(part, "ret_") ||
		strings.HasPrefix(part, "cn_") || strings.HasPrefix(part, "pay_") || strings.HasPrefix(part, "inv_") {
		return true
	}
	return false
}
