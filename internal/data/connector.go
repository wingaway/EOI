package data

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// fixtureDir is the local directory that backs fixture:// connectors. It is
// configured by the runtime at startup so the generic data package carries no
// domain-specific sample payloads.
var fixtureDir string

// SetFixtureDir points fixture connectors at a directory of JSON record arrays.
func SetFixtureDir(dir string) { fixtureDir = dir }

func loadFixture(name string) ([]map[string]any, error) {
	name = strings.TrimSpace(strings.TrimPrefix(name, "/"))
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, `\`) || strings.Contains(name, "..") {
		return nil, fmt.Errorf("%w: invalid fixture name", ErrInvalid)
	}
	if fixtureDir == "" {
		return nil, fmt.Errorf("%w: fixture directory is not configured", ErrInvalid)
	}
	raw, err := os.ReadFile(filepath.Join(fixtureDir, name+".json"))
	if err != nil {
		return nil, fmt.Errorf("%w: fixture %s: %v", ErrInvalid, name, err)
	}
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("%w: fixture %s: %v", ErrInvalid, name, err)
	}
	return items, nil
}

// Connector is a generic outbound HTTP JSON connector. It deliberately has no
// industry-specific fields; domain packs supply the mapping.
type Connector struct {
	ID        string            `json:"id"`
	TenantID  string            `json:"tenant_id"`
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"-"`
	Auth      string            `json:"-"`
	Mapping   Mapping           `json:"mapping"`
	Direction string            `json:"direction"`
	Enabled   bool              `json:"enabled"`
}

type SyncResult struct {
	ConnectorID string         `json:"connector_id"`
	Status      string         `json:"status"`
	Records     int            `json:"records"`
	StartedAt   time.Time      `json:"started_at"`
	FinishedAt  time.Time      `json:"finished_at"`
	Error       string         `json:"error,omitempty"`
	Quality     *QualityReport `json:"quality,omitempty"`
}

func (c Connector) Validate() error {
	if c.ID == "" || c.TenantID == "" || c.Name == "" {
		return fmt.Errorf("%w: connector id, tenant and name are required", ErrInvalid)
	}
	if c.Kind != "" && c.Kind != "http_json" && c.Kind != "fixture" && c.Kind != "postgres" {
		return fmt.Errorf("%w: connector kind must be http_json, fixture or postgres", ErrInvalid)
	}
	u, err := url.Parse(c.URL)
	if err != nil || u.Scheme == "" {
		return fmt.Errorf("%w: connector url is invalid", ErrInvalid)
	}
	if u.User != nil {
		if _, hasPassword := u.User.Password(); hasPassword {
			return fmt.Errorf("%w: connector url must not embed a password; use encrypted auth", ErrInvalid)
		}
	}
	if c.Kind == "fixture" {
		if u.Scheme != "fixture" {
			return fmt.Errorf("%w: fixture connector url must use fixture://", ErrInvalid)
		}
		if _, err := loadFixture(u.Path); err != nil {
			return err
		}
	} else if c.Kind == "postgres" {
		if u.Scheme != "postgres" && u.Scheme != "postgresql" {
			return fmt.Errorf("%w: postgres connector url must use postgres://", ErrInvalid)
		}
		if u.Host == "" || strings.Trim(u.Path, "/") == "" {
			return fmt.Errorf("%w: postgres connector needs host and database", ErrInvalid)
		}
	} else {
		if u.Host == "" {
			return fmt.Errorf("%w: connector url is invalid", ErrInvalid)
		}
		if u.Scheme != "https" && !loopback(u.Hostname()) {
			return fmt.Errorf("%w: connector url must use https outside loopback", ErrInvalid)
		}
		if c.Method != "" && c.Method != http.MethodGet && c.Method != http.MethodPost {
			return fmt.Errorf("%w: connector method must be GET or POST", ErrInvalid)
		}
	}
	if c.Direction != "" && c.Direction != "inbound" && c.Direction != "outbound" && c.Direction != "bidirectional" {
		return fmt.Errorf("%w: connector direction is invalid", ErrInvalid)
	}
	return nil
}

func (c Connector) Sync(ctx context.Context, client *http.Client) ([]map[string]any, SyncResult, error) {
	result := SyncResult{ConnectorID: c.ID, StartedAt: time.Now().UTC(), Status: "failed"}
	if err := c.Validate(); err != nil {
		result.Error = err.Error()
		result.FinishedAt = time.Now().UTC()
		return nil, result, err
	}
	if c.Kind == "fixture" {
		u, _ := url.Parse(c.URL)
		items, err := loadFixture(u.Path)
		if err != nil {
			result.Error = err.Error()
			result.FinishedAt = time.Now().UTC()
			return nil, result, err
		}
		out := make([]map[string]any, 0, len(items))
		for _, item := range items {
			mapped, err := c.Mapping.Translate(item, nil)
			if err != nil {
				result.Error = err.Error()
				result.FinishedAt = time.Now().UTC()
				return nil, result, err
			}
			out = append(out, mapped)
		}
		result.Status = "completed"
		result.Records = len(out)
		result.FinishedAt = time.Now().UTC()
		return out, result, nil
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	method := c.Method
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL, nil)
	if err != nil {
		result.Error = err.Error()
		result.FinishedAt = time.Now().UTC()
		return nil, result, err
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		result.Error = err.Error()
		result.FinishedAt = time.Now().UTC()
		return nil, result, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		result.Error = err.Error()
		result.FinishedAt = time.Now().UTC()
		return nil, result, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		result.Error = fmt.Sprintf("upstream status %d", resp.StatusCode)
		result.FinishedAt = time.Now().UTC()
		return nil, result, fmt.Errorf("connector %s: %s", c.ID, result.Error)
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		result.Error = "response is not JSON: " + err.Error()
		result.FinishedAt = time.Now().UTC()
		return nil, result, err
	}
	var items []map[string]any
	switch v := payload.(type) {
	case []any:
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				items = append(items, m)
			}
		}
	case map[string]any:
		for _, key := range []string{"records", "items", "data"} {
			if arr, ok := v[key].([]any); ok {
				for _, item := range arr {
					if m, ok := item.(map[string]any); ok {
						items = append(items, m)
					}
				}
				break
			}
		}
		if len(items) == 0 {
			items = append(items, v)
		}
	default:
		result.Error = "response must be a JSON object or array"
		result.FinishedAt = time.Now().UTC()
		return nil, result, fmt.Errorf("%s", result.Error)
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		mapped, err := c.Mapping.Translate(item, nil)
		if err != nil {
			result.Error = err.Error()
			result.FinishedAt = time.Now().UTC()
			return nil, result, err
		}
		out = append(out, mapped)
	}
	result.Status = "completed"
	result.Records = len(out)
	result.FinishedAt = time.Now().UTC()
	return out, result, nil
}

func loopback(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1" || strings.HasPrefix(host, "127.")
}
