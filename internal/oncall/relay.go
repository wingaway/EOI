// Package oncall is the durable boundary between Alertmanager and the on-call
// pager. Every delivery is journaled before an optional external relay is
// attempted, so a pager outage never loses the alert.
package oncall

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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Relay struct {
	TargetURL   string
	Secret      string
	JournalPath string
	HTTPClient  *http.Client
	Now         func() time.Time

	mu sync.Mutex
}

func NewRelay(targetURL, secret, journalPath string) (*Relay, error) {
	targetURL = strings.TrimSpace(targetURL)
	if targetURL != "" {
		u, err := url.Parse(targetURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("on-call target URL is invalid")
		}
		if u.Scheme != "https" && !loopback(u.Hostname()) {
			return nil, fmt.Errorf("on-call target must use https outside loopback")
		}
	}
	if strings.TrimSpace(journalPath) == "" {
		return nil, fmt.Errorf("on-call journal path is required")
	}
	return &Relay{TargetURL: targetURL, Secret: secret, JournalPath: journalPath,
		HTTPClient: &http.Client{Timeout: 10 * time.Second}}, nil
}

// Deliver journals the raw Alertmanager payload and then forwards it, when a
// target is configured. A forwarding failure is returned to the caller after
// the journal write so Alertmanager can retry without losing the record.
func (r *Relay) Deliver(ctx context.Context, payload []byte) error {
	if !json.Valid(payload) {
		return fmt.Errorf("on-call payload must be JSON")
	}
	at := time.Now().UTC()
	if r.Now != nil {
		at = r.Now()
	}
	record, _ := json.Marshal(map[string]any{"received_at": at, "payload": json.RawMessage(payload)})
	r.mu.Lock()
	if err := os.MkdirAll(filepath.Dir(r.JournalPath), 0o755); err != nil {
		r.mu.Unlock()
		return err
	}
	f, err := os.OpenFile(r.JournalPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		r.mu.Unlock()
		return err
	}
	_, err = f.Write(append(record, '\n'))
	closeErr := f.Close()
	r.mu.Unlock()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if r.TargetURL == "" {
		return nil
	}
	body, err := json.Marshal(map[string]any{"source": "eoi-oncall-relay", "received_at": at, "payload": json.RawMessage(payload)})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.TargetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.Secret != "" {
		mac := hmac.New(sha256.New, []byte(r.Secret))
		_, _ = mac.Write(body)
		req.Header.Set("X-EOI-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	client := r.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("relay on-call alert: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("on-call target returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func loopback(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "127.")
}
