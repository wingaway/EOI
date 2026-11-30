package alert

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWebhookSignsAndPostsEvent(t *testing.T) {
	var got Event
	var signature string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		signature = r.Header.Get("X-EOI-Signature")
		_ = json.Unmarshal(body, &got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	hook, err := NewWebhook(server.URL, "alert-secret")
	if err != nil {
		t.Fatalf("new webhook: %v", err)
	}
	event := Event{Severity: "critical", Code: "database_unavailable", Message: "database is not ready", At: time.Unix(1700000000, 0).UTC()}
	if err := hook.Send(context.Background(), event); err != nil {
		t.Fatalf("send: %v", err)
	}
	if got.Code != event.Code || got.Severity != event.Severity || got.Source != "eoi-core" {
		t.Fatalf("event = %+v", got)
	}
	mac := hmac.New(sha256.New, []byte("alert-secret"))
	body, _ := json.Marshal(got)
	_, _ = mac.Write(body)
	if signature != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("signature = %q", signature)
	}
}

func TestWatcherSuppressesDuplicateWithinCooldown(t *testing.T) {
	calls := 0
	sender := senderFunc(func(context.Context, Event) error { calls++; return nil })
	now := time.Unix(1700000000, 0).UTC()
	watcher := &Watcher{
		Sender:   sender,
		Interval: time.Second,
		Cooldown: time.Minute,
		Now:      func() time.Time { return now },
		Check: func(context.Context) []Event {
			return []Event{{Code: "provider_dead_letter", TenantID: "demo", Severity: "warning"}}
		},
	}
	watcher.RunOnce(context.Background())
	watcher.RunOnce(context.Background())
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	now = now.Add(2 * time.Minute)
	watcher.RunOnce(context.Background())
	if calls != 2 {
		t.Fatalf("calls after cooldown = %d, want 2", calls)
	}
}

func TestNewWebhookRejectsUnsafeURL(t *testing.T) {
	if _, err := NewWebhook("http://alert.example.com/hook", ""); err == nil {
		t.Fatal("expected non-loopback http to be rejected")
	}
	if _, err := NewWebhook("not-a-url", ""); err == nil {
		t.Fatal("expected malformed URL to be rejected")
	}
}

type senderFunc func(context.Context, Event) error

func (f senderFunc) Send(ctx context.Context, event Event) error { return f(ctx, event) }
