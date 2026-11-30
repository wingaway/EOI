package oncall

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelayJournalsBeforeForwarding(t *testing.T) {
	var got []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	journal := filepath.Join(t.TempDir(), "relay.jsonl")
	relay, err := NewRelay(server.URL, "secret", journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := relay.Deliver(t.Context(), []byte(`{"status":"firing","alerts":[{"alertname":"eoi-core-down"}]}`)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "eoi-core-down") {
		t.Fatalf("journal = %s", raw)
	}
	if !strings.Contains(string(got), "eoi-oncall-relay") {
		t.Fatalf("forwarded = %s", got)
	}
}
