package toolgateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testGateway(t *testing.T) (*Gateway, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "domainpacks", "fixtures")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sample.json"), []byte(`[{"id":"1"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	return New(root), root
}

func TestGatewayFixtureToolsStayInsideSandbox(t *testing.T) {
	g, _ := testGateway(t)
	ctx := context.Background()
	list, _, err := g.Execute(ctx, Request{AgentID: "a1", Tool: "fixture.list"})
	if err != nil {
		t.Fatal(err)
	}
	names := list.(map[string]any)["fixtures"].([]string)
	if len(names) != 1 || names[0] != "sample" {
		t.Fatalf("fixtures = %+v", names)
	}
	out, _, err := g.Execute(ctx, Request{AgentID: "a1", Tool: "fixture.read", Args: map[string]any{"name": "sample"}})
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["bytes"].(int) == 0 {
		t.Fatalf("read output = %+v", out)
	}
	if _, _, err := g.Execute(ctx, Request{Tool: "fixture.read", Args: map[string]any{"name": "../secret"}}); err == nil {
		t.Fatal("path traversal must be rejected")
	}
	if _, _, err := g.Execute(ctx, Request{Tool: "fixture.read", Args: map[string]any{"name": "missing"}}); err == nil {
		t.Fatal("missing fixture must be rejected")
	}
}

func TestGatewayTextAndProfileTools(t *testing.T) {
	g, _ := testGateway(t)
	ctx := context.Background()
	out, _, err := g.Execute(ctx, Request{Tool: "text.summarize", Args: map[string]any{"text": "one two\nthree"}})
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["words"].(int) != 3 || m["lines"].(int) != 2 {
		t.Fatalf("summarize = %+v", m)
	}
	out, _, err = g.Execute(ctx, Request{Tool: "data.profile", Args: map[string]any{
		"records": []any{map[string]any{"id": "1", "x": ""}, map[string]any{"id": "2", "x": "v"}},
		"fields":  []any{"id", "x"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	fields := out.(map[string]any)["fields"].([]map[string]any)
	if len(fields) != 2 || fields[1]["completeness"].(int) != 50 {
		t.Fatalf("profile = %+v", fields)
	}
}

func TestGatewayRejectsUnknownToolAndEmptyInput(t *testing.T) {
	g, _ := testGateway(t)
	if _, _, err := g.Execute(context.Background(), Request{Tool: "unknown"}); !errors.Is(err, ErrTool) {
		t.Fatalf("unknown tool err = %v", err)
	}
	if _, _, err := g.Execute(context.Background(), Request{Tool: "text.summarize"}); !errors.Is(err, ErrTool) {
		t.Fatalf("empty text err = %v", err)
	}
}

func TestProductionGatewayOmitsDemoFixtures(t *testing.T) {
	g := NewProduction(".")
	for _, name := range g.Names() {
		if name == "fixture.list" || name == "fixture.read" {
			t.Fatalf("production gateway exposes %s", name)
		}
	}
}

func TestExternalHTTPToolRequiresExactAllowlist(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	host := srv.URL[len("http://"):]
	g := NewProduction(".")
	if err := g.RegisterHTTP("ext.echo", ExternalTool{Endpoint: srv.URL, Timeout: time.Second}, []string{"other.example.com"}); err == nil {
		t.Fatal("non-allowlisted host must be rejected")
	}
	if err := g.RegisterHTTP("ext.echo", ExternalTool{Endpoint: srv.URL, Timeout: time.Second}, []string{host}); err != nil {
		t.Fatal(err)
	}
	out, _, err := g.Execute(context.Background(), Request{TenantID: "t1", Tool: "ext.echo", Args: map[string]any{"x": "y"}})
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["ok"] != true {
		t.Fatalf("unexpected output: %+v", out)
	}
}

func TestExternalHTTPToolRejectsRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer srv.Close()
	g := NewProduction(".")
	host := srv.URL[len("http://"):]
	if err := g.RegisterHTTP("ext.redirect", ExternalTool{Endpoint: srv.URL, Timeout: time.Second}, []string{host}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := g.Execute(context.Background(), Request{TenantID: "t1", Tool: "ext.redirect"}); err == nil {
		t.Fatal("redirect must be rejected")
	}
}
