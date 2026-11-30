package auditarchive

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"sync"
	"time"

	"eoi/internal/governance"
)

type Entry = governance.AuditEntry

type Source interface {
	Audit(ctx context.Context, tenantID string, limit int) ([]Entry, error)
}

type Artifact struct {
	URI        string `json:"uri"`
	SHA256     string `json:"sha256"`
	Size       int    `json:"size"`
	MediaType  string `json:"media_type"`
	WORMLocked bool   `json:"worm_locked"`
}

type Store interface {
	Put(ctx context.Context, name string, data []byte, mediaType string, worm bool) (Artifact, error)
}

type MemoryStore struct {
	mu    sync.Mutex
	items map[string]Artifact
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{items: map[string]Artifact{}} }

func (s *MemoryStore) Put(_ context.Context, name string, data []byte, mediaType string, worm bool) (Artifact, error) {
	digest := sha256.Sum256(data)
	s.mu.Lock()
	defer s.mu.Unlock()
	a := Artifact{URI: "memory://" + name, SHA256: hex.EncodeToString(digest[:]), Size: len(data), MediaType: mediaType, WORMLocked: worm}
	s.items[name] = a
	return a, nil
}

type Job struct {
	ID          string     `json:"id"`
	TenantID    string     `json:"tenant_id"`
	Format      string     `json:"format"`
	Status      string     `json:"status"`
	Attempts    int        `json:"attempts"`
	MaxAttempts int        `json:"max_attempts"`
	Artifact    *Artifact  `json:"artifact,omitempty"`
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
}

type Worker struct {
	mu     sync.Mutex
	jobs   map[string]Job
	queue  []string
	next   int
	source Source
	store  Store
	limit  int
	worm   bool
}

func NewWorker(source Source, store Store) *Worker {
	return &Worker{jobs: map[string]Job{}, source: source, store: store, limit: 1000, worm: true}
}

func (w *Worker) Enqueue(tenantID, format string) (*Job, error) {
	if tenantID == "" {
		return nil, fmt.Errorf("tenant is required")
	}
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "csv" {
		return nil, fmt.Errorf("format must be json or csv")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.next++
	now := time.Now().UTC()
	job := Job{ID: "audit-export-" + strconv.Itoa(w.next), TenantID: tenantID, Format: format,
		Status: "queued", MaxAttempts: 3, CreatedAt: now, UpdatedAt: now}
	w.jobs[job.ID] = job
	w.queue = append(w.queue, job.ID)
	copy := job
	return &copy, nil
}

func (w *Worker) Job(id string) (*Job, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	job, ok := w.jobs[id]
	if !ok {
		return nil, fmt.Errorf("audit export job %s not found", id)
	}
	copy := job
	return &copy, nil
}

func (w *Worker) Jobs(tenantID string) []Job {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := []Job{}
	for _, job := range w.jobs {
		if job.TenantID == tenantID {
			out = append(out, job)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// ProcessOne drains one queued job. It is deliberately explicit so tests and
// request handlers can run it asynchronously without a hidden global loop.
func (w *Worker) ProcessOne(ctx context.Context) (*Job, error) {
	w.mu.Lock()
	if len(w.queue) == 0 {
		w.mu.Unlock()
		return nil, nil
	}
	id := w.queue[0]
	w.queue = w.queue[1:]
	job := w.jobs[id]
	job.Status = "running"
	job.Attempts++
	job.UpdatedAt = time.Now().UTC()
	w.jobs[id] = job
	w.mu.Unlock()

	entries, err := w.source.Audit(ctx, job.TenantID, w.limit)
	if err == nil {
		var data []byte
		if job.Format == "csv" {
			data, err = encodeCSV(entries)
		} else {
			data, err = encodeJSON(job.TenantID, entries)
		}
		if err == nil {
			media := "application/json"
			if job.Format == "csv" {
				media = "text/csv"
			}
			artifact, putErr := w.store.Put(ctx, job.ID+"."+job.Format, data, media, w.worm)
			if putErr != nil {
				err = putErr
			} else {
				job.Artifact = &artifact
			}
		}
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	job.UpdatedAt = time.Now().UTC()
	if err != nil {
		job.Error = err.Error()
		if job.Attempts >= job.MaxAttempts {
			job.Status = "failed"
		} else {
			job.Status = "retrying"
			w.queue = append(w.queue, id)
		}
	} else {
		job.Status = "succeeded"
	}
	if job.Status == "succeeded" || job.Status == "failed" {
		now := job.UpdatedAt
		job.FinishedAt = &now
	}
	w.jobs[id] = job
	copy := job
	return &copy, err
}

func encodeJSON(tenantID string, entries []Entry) ([]byte, error) {
	return json.Marshal(map[string]any{
		"tenant_id": tenantID, "exported_at": time.Now().UTC(), "count": len(entries), "entries": entries,
	})
}

func encodeCSV(entries []Entry) ([]byte, error) {
	var buf writerBuffer
	cw := csv.NewWriter(&buf)
	if err := cw.Write([]string{"seq", "tenant_id", "actor_id", "action", "subject", "result", "prev_hash", "hash", "at"}); err != nil {
		return nil, err
	}
	for _, e := range entries {
		if err := cw.Write([]string{
			strconv.Itoa(e.Seq), e.TenantID, e.ActorID, e.Action, e.Subject, e.Result, e.PrevHash, e.Hash, e.At.UTC().Format(time.RFC3339Nano),
		}); err != nil {
			return nil, err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type writerBuffer struct{ data []byte }

func (b *writerBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *writerBuffer) Bytes() []byte { return b.data }

var _ io.Writer = (*writerBuffer)(nil)
