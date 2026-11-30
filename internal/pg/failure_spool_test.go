package pg

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eoi/internal/eep"
	"eoi/internal/governance"
)

func TestFailureSpoolAppendAndEmptyReplay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "failure-spool.jsonl")
	s := &Service{failureSpool: path}
	req := eep.Request{
		ID:         "spool-request",
		TenantID:   "clinic",
		GrantID:    "grant-spool",
		Capability: "clinic.visit",
		EntityType: "ClinicVisit",
		EntityID:   "visit-spool",
		Command:    "ConfirmVisit",
		Actor:      governance.Identity{ID: "actor-spool", Kind: "human"},
	}
	s.spoolFailure(req, errors.New("database unavailable"), errors.New("write failed"))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"request_id":"spool-request"`) &&
		!strings.Contains(string(data), `"ID":"spool-request"`) {
		t.Fatalf("spool record missing request: %s", string(data))
	}
	if !strings.Contains(string(data), `"tenant_id":"clinic"`) {
		t.Fatalf("spool record missing tenant: %s", string(data))
	}

	// No database is touched when the spool file does not exist.
	empty := &Service{failureSpool: filepath.Join(dir, "missing.jsonl")}
	written, remaining, err := empty.ReplayFailureSpool(context.Background())
	if err != nil || written != 0 || remaining != 0 {
		t.Fatalf("empty replay written=%d remaining=%d err=%v", written, remaining, err)
	}
}
