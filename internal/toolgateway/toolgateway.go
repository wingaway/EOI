package toolgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrTool = fmt.Errorf("tool gateway error")

type Request struct {
	TenantID string
	AgentID  string
	Tool     string
	Args     map[string]any
}

type Handler func(ctx context.Context, req Request) (any, int64, error)

type Gateway struct {
	root     string
	handlers map[string]Handler
}

// Options controls whether demo-only fixtures are exposed. Production
// construction leaves them absent; only explicit development mode registers
// fixture.list, fixture.read and text.summarize.
type Options struct {
	Root           string
	EnableDevTools bool
}

func New(root string) *Gateway {
	return NewWithOptions(Options{Root: root, EnableDevTools: true})
}

func NewProduction(root string) *Gateway {
	return NewWithOptions(Options{Root: root})
}

func NewWithOptions(opts Options) *Gateway {
	g := &Gateway{root: opts.Root, handlers: map[string]Handler{}}
	g.handlers["data.profile"] = profile
	if opts.EnableDevTools {
		g.handlers["fixture.list"] = g.fixtureList
		g.handlers["fixture.read"] = g.fixtureRead
		g.handlers["text.summarize"] = summarize
	}
	return g
}

// RegisterHTTP installs an external HTTPS tool. The allowlist is exact-host:
// no wildcard suffix, redirect, arbitrary port or plain-http remote endpoint is
// accepted. Loopback http is allowed only for a local sidecar.
func (g *Gateway) RegisterHTTP(name string, spec ExternalTool, allowedHosts []string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(spec.Endpoint) == "" {
		return fmt.Errorf("%w: external tool name and endpoint are required", ErrTool)
	}
	u, err := url.Parse(spec.Endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("%w: external endpoint is invalid", ErrTool)
	}
	if u.Scheme != "https" && !isLoopback(u.Hostname()) {
		return fmt.Errorf("%w: external endpoint must use https", ErrTool)
	}
	if err := checkAllowlist(u.Host, allowedHosts); err != nil {
		return err
	}
	if spec.Method == "" {
		spec.Method = http.MethodPost
	}
	if spec.Method != http.MethodPost && spec.Method != http.MethodGet {
		return fmt.Errorf("%w: only GET and POST are allowed", ErrTool)
	}
	if spec.Timeout <= 0 || spec.Timeout > 15*time.Second {
		spec.Timeout = 10 * time.Second
	}
	if spec.MaxBytes <= 0 || spec.MaxBytes > 1<<20 {
		spec.MaxBytes = 1 << 20
	}
	g.handlers[name] = func(ctx context.Context, req Request) (any, int64, error) {
		return callExternalHTTP(ctx, spec, req)
	}
	return nil
}

type ExternalTool struct {
	Endpoint string
	Method   string
	Timeout  time.Duration
	MaxBytes int64
}

func callExternalHTTP(ctx context.Context, spec ExternalTool, req Request) (any, int64, error) {
	payload, err := json.Marshal(map[string]any{"tenant_id": req.TenantID, "agent_id": req.AgentID, "args": req.Args})
	if err != nil {
		return nil, 0, err
	}
	if len(payload) > 256<<10 {
		return nil, 0, fmt.Errorf("%w: request exceeds 256 KiB", ErrTool)
	}
	var body io.Reader
	if spec.Method == http.MethodGet {
		body = nil
	} else {
		body = bytes.NewReader(payload)
	}
	httpReq, err := http.NewRequestWithContext(ctx, spec.Method, spec.Endpoint, body)
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if spec.Method == http.MethodGet {
		q := httpReq.URL.Query()
		q.Set("tenant_id", req.TenantID)
		q.Set("agent_id", req.AgentID)
		httpReq.URL.RawQuery = q.Encode()
	}
	client := &http.Client{
		Timeout: spec.Timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return fmt.Errorf("%w: redirects are not allowed", ErrTool)
		},
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: external call failed: %v", ErrTool, err)
	}
	defer resp.Body.Close()
	limited := io.LimitReader(resp.Body, spec.MaxBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: read external response: %v", ErrTool, err)
	}
	if int64(len(raw)) > spec.MaxBytes {
		return nil, 0, fmt.Errorf("%w: external response exceeds size limit", ErrTool)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, 0, fmt.Errorf("%w: external tool returned HTTP %d", ErrTool, resp.StatusCode)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, 0, fmt.Errorf("%w: external response is not JSON", ErrTool)
	}
	return value, 0, nil
}

func checkAllowlist(host string, allowed []string) error {
	for _, candidate := range allowed {
		if strings.EqualFold(strings.TrimSpace(candidate), host) {
			return nil
		}
	}
	return fmt.Errorf("%w: host %s is not allowlisted", ErrTool, host)
}

func isLoopback(host string) bool {
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

func (g *Gateway) Names() []string {
	out := make([]string, 0, len(g.handlers))
	for name := range g.handlers {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (g *Gateway) Execute(ctx context.Context, req Request) (any, int64, error) {
	if req.Tool == "" {
		return nil, 0, fmt.Errorf("%w: tool name is required", ErrTool)
	}
	handler, ok := g.handlers[req.Tool]
	if !ok {
		return nil, 0, fmt.Errorf("%w: unknown tool %s", ErrTool, req.Tool)
	}
	return handler(ctx, req)
}

func (g *Gateway) fixtureDir() string {
	return filepath.Join(g.root, "domainpacks", "fixtures")
}

func (g *Gateway) fixtureList(_ context.Context, _ Request) (any, int64, error) {
	entries, err := os.ReadDir(g.fixtureDir())
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrTool, err)
	}
	out := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			out = append(out, strings.TrimSuffix(entry.Name(), ".json"))
		}
	}
	sort.Strings(out)
	return map[string]any{"fixtures": out}, 0, nil
}

func (g *Gateway) fixtureRead(_ context.Context, req Request) (any, int64, error) {
	name, _ := req.Args["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, 0, fmt.Errorf("%w: fixture name is required", ErrTool)
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return nil, 0, fmt.Errorf("%w: fixture name is not allowed", ErrTool)
	}
	path := filepath.Join(g.fixtureDir(), name+".json")
	clean := filepath.Clean(path)
	base := filepath.Clean(g.fixtureDir())
	rel, err := filepath.Rel(base, clean)
	if err != nil || strings.HasPrefix(rel, "..") || strings.Contains(rel, string(filepath.Separator)+"..") {
		return nil, 0, fmt.Errorf("%w: path escapes the sandbox", ErrTool)
	}
	info, err := os.Stat(clean)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrTool, err)
	}
	if info.Size() > 1<<20 {
		return nil, 0, fmt.Errorf("%w: fixture exceeds 1 MiB sandbox limit", ErrTool)
	}
	raw, err := os.ReadFile(clean)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrTool, err)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, 0, fmt.Errorf("%w: fixture is not JSON: %v", ErrTool, err)
	}
	return map[string]any{"name": name, "content": value, "bytes": len(raw)}, 0, nil
}

func summarize(_ context.Context, req Request) (any, int64, error) {
	text, _ := req.Args["text"].(string)
	if strings.TrimSpace(text) == "" {
		return nil, 0, fmt.Errorf("%w: text is required", ErrTool)
	}
	words := len(strings.Fields(text))
	return map[string]any{
		"characters": utf8.RuneCountInString(text),
		"words":      words,
		"lines":      len(strings.Split(text, "\n")),
	}, 0, nil
}

func profile(_ context.Context, req Request) (any, int64, error) {
	records, _ := req.Args["records"].([]any)
	fields, _ := req.Args["fields"].([]any)
	out := []map[string]any{}
	for _, field := range fields {
		name := fmt.Sprint(field)
		present := 0
		for _, record := range records {
			m, ok := record.(map[string]any)
			if !ok {
				continue
			}
			if v, ok := m[name]; ok && v != nil && v != "" {
				present++
			}
		}
		completeness := 0
		if len(records) > 0 {
			completeness = present * 100 / len(records)
		}
		out = append(out, map[string]any{"name": name, "present": present, "completeness": completeness})
	}
	return map[string]any{"records": len(records), "fields": out}, 0, nil
}
