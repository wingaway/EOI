package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesWorkbench(t *testing.T) {
	handler := Handler()
	cases := []struct {
		path        string
		contentType string
		bodyPart    string
	}{
		{"/workspace/", "text/html", "EOI"},
		{"/workspace/js/main.js", "javascript", "handleRoute"},
		{"/workspace/css/app.css", "text/css", "--paper"},
	}
	for _, test := range cases {
		req := httptest.NewRequest(http.MethodGet, test.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", test.path, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); !strings.Contains(got, test.contentType) {
			t.Fatalf("%s: content type = %q, want %q", test.path, got, test.contentType)
		}
		if !strings.Contains(rec.Body.String(), test.bodyPart) {
			t.Fatalf("%s: body does not contain %q", test.path, test.bodyPart)
		}
	}
}

func TestHandlerSetsStrictHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/workspace/", nil)
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, req)
	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("Content-Security-Policy is missing")
	}
	for _, directive := range []string{"default-src 'self'", "script-src 'self'", "style-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, directive) {
			t.Fatalf("CSP does not contain %q: %s", directive, csp)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("CSP allows unsafe inline or eval: %s", csp)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q, want DENY", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func TestIndexHasNoInlineScriptOrStyle(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/workspace/", nil)
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, req)
	body := strings.ToLower(rec.Body.String())
	if strings.Contains(body, "<style") {
		t.Fatal("index.html contains an inline style block")
	}
	if strings.Contains(body, " style=") {
		t.Fatal("index.html contains a style attribute")
	}
	if strings.Contains(body, "<script>") {
		t.Fatal("index.html contains an inline script")
	}
}
