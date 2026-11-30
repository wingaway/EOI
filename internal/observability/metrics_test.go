package observability

import (
	"strings"
	"testing"
	"time"
)

func TestRenderHasBoundedRoutesAndHistogram(t *testing.T) {
	r := NewRegistry()
	r.Observe("GET", "GET /v1/tenants/{tenant}/entities/{entity}/{id}", 200, 15*time.Millisecond)
	r.Observe("GET", "GET /v1/tenants/{tenant}/entities/{entity}/{id}", 200, 2*time.Second)
	r.Observe("POST", "POST /v1/tenants/{tenant}/execute", 500, 30*time.Second)
	out := r.Render()
	for _, want := range []string{
		`eoi_http_requests_total{method="GET",route="/v1/tenants/{tenant}/entities/{entity}/{id}",status="200"} 2`,
		`eoi_http_request_duration_seconds_bucket{method="GET",route="/v1/tenants/{tenant}/entities/{entity}/{id}",status="200",le="0.025"} 1`,
		`eoi_http_request_duration_seconds_bucket{method="GET",route="/v1/tenants/{tenant}/entities/{entity}/{id}",status="200",le="+Inf"} 2`,
		`eoi_http_request_duration_seconds_count{method="POST",route="/v1/tenants/{tenant}/execute",status="500"} 1`,
		"eoi_http_inflight_requests 0",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("metrics output missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "tenant_demo") {
		t.Fatal("raw tenant leaked into metrics")
	}
}
