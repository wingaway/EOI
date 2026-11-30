package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesConsoleAndAssets(t *testing.T) {
	h := Handler()
	for _, path := range []string{"/ui/", "/ui/index.html"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("%s status = %d", path, rr.Code)
		}
		if !strings.Contains(rr.Body.String(), "EOI Core") {
			t.Fatalf("%s does not contain the console shell", path)
		}
		if !strings.Contains(rr.Header().Get("Content-Security-Policy"), "default-src 'self'") {
			t.Fatalf("%s missing CSP", path)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/ui/app.js", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "function connect") {
		t.Fatalf("app.js status/content invalid: %d", rr.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/ui/i18n.js", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "EOI_I18N") {
		t.Fatalf("i18n.js status/content invalid: %d", rr.Code)
	}
}

func TestConsoleDefaultsToEnglishAndShipsChineseTranslations(t *testing.T) {
	h := Handler()
	req := httptest.NewRequest(http.MethodGet, "/ui/", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	body := rr.Body.String()
	if !strings.Contains(body, `<html lang="en">`) {
		t.Fatal("console must default to English")
	}
	if !strings.Contains(body, "Enterprise Operating Kernel") {
		t.Fatal("English title missing")
	}
	if strings.Contains(body, "模型驱动运营") {
		t.Fatal("default HTML must not contain Chinese UI copy")
	}
	if !strings.Contains(body, `data-i18n="Model-driven operations"`) {
		t.Fatal("language-keyed labels missing")
	}
}
