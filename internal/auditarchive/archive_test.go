package auditarchive

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fixtureSource struct {
	entries []Entry
	err     error
}

func (s fixtureSource) Audit(context.Context, string, int) ([]Entry, error) {
	return s.entries, s.err
}

func TestExportEnqueueDoesNotBlockAndIsWORM(t *testing.T) {
	src := fixtureSource{entries: []Entry{{Seq: 1, TenantID: "t1", ActorID: "u1", Action: "execute", Subject: "r1", Result: "success", Hash: "h", At: time.Now().UTC()}}}
	w := NewWorker(src, NewMemoryStore())
	job, err := w.Enqueue("t1", "json")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "queued" || job.ID == "" {
		t.Fatalf("job = %+v", job)
	}
	done, err := w.ProcessOne(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "succeeded" || done.Artifact == nil || !done.Artifact.WORMLocked || done.Artifact.SHA256 == "" {
		t.Fatalf("done = %+v", done)
	}
	if got, _ := w.Job(job.ID); got == nil || got.Artifact.URI == "" {
		t.Fatalf("job lookup = %+v", got)
	}
}

func TestExportRetriesThenFails(t *testing.T) {
	w := NewWorker(fixtureSource{err: errors.New("object store unavailable")}, NewMemoryStore())
	job, err := w.Enqueue("t1", "csv")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := w.ProcessOne(context.Background()); err == nil {
			t.Fatal("expected source error")
		}
	}
	done, _ := w.Job(job.ID)
	if done.Status != "failed" || done.Attempts != 3 {
		t.Fatalf("done = %+v", done)
	}
}
