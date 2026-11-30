package auditarchive

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFileStoreIsWriteOnceAndVerifiable(t *testing.T) {
	dir := t.TempDir()
	store, err := NewFileStore(dir, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first, err := store.Put(ctx, "audit-1.json", []byte(`{"a":1}`), "application/json", true)
	if err != nil {
		t.Fatal(err)
	}
	if !first.WORMLocked || !strings.HasPrefix(first.URI, "file://") {
		t.Fatalf("artifact = %+v", first)
	}
	if _, err := os.Stat(filepath.Join(dir, "audit-1.json")); err != nil {
		t.Fatalf("archive file missing: %v", err)
	}

	// WORM: the same object cannot be rewritten with different bytes.
	if _, err := store.Put(ctx, "audit-1.json", []byte(`{"a":2}`), "application/json", true); err != ErrImmutable {
		t.Fatalf("second put = %v, want ErrImmutable", err)
	}
	entry, err := store.Verify("audit-1.json")
	if err != nil {
		t.Fatal(err)
	}
	if entry.SHA256 != first.SHA256 || entry.Size != first.Size {
		t.Fatalf("manifest = %+v, artifact = %+v", entry, first)
	}
	if entry.RetentionUntil.Before(time.Now()) {
		t.Fatalf("retention not in the future: %v", entry.RetentionUntil)
	}

	// Tampering is detected by the manifest digest.
	if err := os.Chmod(filepath.Join(dir, "audit-1.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "audit-1.json"), []byte(`{"a":3}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Verify("audit-1.json"); err == nil {
		t.Fatal("tampered archive verified successfully")
	}

	// A restart must still know what was archived.
	reopened, err := NewFileStore(dir, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Verify("audit-1.json"); err == nil {
		t.Fatal("expected tamper detection after reopen")
	}
	if _, err := reopened.lookup("missing.json"); err == nil {
		t.Fatal("unknown object resolved in the manifest")
	}
}

func TestWorkerWithFileStoreArchivesOnce(t *testing.T) {
	source := staticSource{entries: []Entry{{Seq: 1, TenantID: "clinic", ActorID: "human:owner", Action: "provider", Subject: "j1", Result: "succeeded"}}}
	dir := t.TempDir()
	store, err := NewFileStore(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	worker := NewWorker(source, store)
	job, err := worker.Enqueue("clinic", "json")
	if err != nil {
		t.Fatal(err)
	}
	done, err := worker.ProcessOne(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "succeeded" || done.Artifact == nil || !done.Artifact.WORMLocked {
		t.Fatalf("job = %+v", done)
	}
	if _, err := store.Verify(job.ID + ".json"); err != nil {
		t.Fatal(err)
	}
}

type staticSource struct{ entries []Entry }

func (s staticSource) Audit(context.Context, string, int) ([]Entry, error) { return s.entries, nil }
