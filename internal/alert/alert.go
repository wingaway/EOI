// Package alert provides a small, dependency-free webhook notifier and a
// periodic watcher for operational signals such as database readiness and
// provider dead-letter growth.
package alert

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Event struct {
	Source   string         `json:"source"`
	Severity string         `json:"severity"`
	Code     string         `json:"code"`
	Message  string         `json:"message"`
	TenantID string         `json:"tenant_id,omitempty"`
	At       time.Time      `json:"at"`
	Fields   map[string]any `json:"fields,omitempty"`
}

type Sender interface {
	Send(ctx context.Context, event Event) error
}

type Webhook struct {
	URL        string
	Secret     string
	HTTPClient *http.Client
	Now        func() time.Time
}

func NewWebhook(rawURL, secret string) (*Webhook, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("alert webhook URL is invalid")
	}
	if u.Scheme != "https" && !loopback(u.Hostname()) {
		return nil, fmt.Errorf("alert webhook must use https outside loopback")
	}
	return &Webhook{URL: u.String(), Secret: secret, HTTPClient: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (w *Webhook) Send(ctx context.Context, event Event) error {
	if event.Source == "" {
		event.Source = "eoi-core"
	}
	if event.At.IsZero() {
		event.At = time.Now().UTC()
	}
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-EOI-Event", event.Code)
	if w.Secret != "" {
		mac := hmac.New(sha256.New, []byte(w.Secret))
		_, _ = mac.Write(body)
		req.Header.Set("X-EOI-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	client := w.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send alert: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("alert webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}

type Watcher struct {
	Sender   Sender
	Check    func(ctx context.Context) []Event
	Interval time.Duration
	Cooldown time.Duration
	Now      func() time.Time

	mu   sync.Mutex
	last map[string]time.Time
}

func (w *Watcher) Run(ctx context.Context) {
	interval := w.Interval
	if interval <= 0 {
		interval = time.Minute
	}
	w.RunOnce(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.RunOnce(ctx)
		}
	}
}

func (w *Watcher) RunOnce(ctx context.Context) {
	if w.Sender == nil || w.Check == nil {
		return
	}
	now := time.Now().UTC()
	if w.Now != nil {
		now = w.Now()
	}
	cooldown := w.Cooldown
	if cooldown <= 0 {
		cooldown = 15 * time.Minute
	}
	for _, event := range w.Check(ctx) {
		if event.Code == "" {
			continue
		}
		key := event.Code
		if event.TenantID != "" {
			key += "|" + event.TenantID
		}
		w.mu.Lock()
		if w.last == nil {
			w.last = map[string]time.Time{}
		}
		last, seen := w.last[key]
		if seen && now.Sub(last) < cooldown {
			w.mu.Unlock()
			continue
		}
		w.last[key] = now
		w.mu.Unlock()
		_ = w.Sender.Send(ctx, event)
	}
}

func loopback(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "127.")
}
