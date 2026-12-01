package data

import (
	"context"
	"testing"
	"time"
)

type fakeStream struct {
	events []CDCEvent
}

func (f *fakeStream) Name() string { return "fake-stream" }
func (f *fakeStream) Stream(_ context.Context, from int64, limit int) ([]CDCEvent, error) {
	out := []CDCEvent{}
	for _, event := range f.events {
		if event.LSN > from {
			out = append(out, event)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

type memorySink struct{ applied []CDCEvent }

func (m *memorySink) Apply(_ context.Context, event CDCEvent) error {
	m.applied = append(m.applied, event)
	return nil
}

func TestReplicatorCheckpointsAndEnforcesPurpose(t *testing.T) {
	stream := &fakeStream{events: []CDCEvent{
		{ID: "e1", TenantID: "t1", Entity: "Order", Operation: "insert", LSN: 1, Purpose: "billing", After: map[string]any{"id": "1"}},
		{ID: "e2", TenantID: "t1", Entity: "Order", Operation: "update", LSN: 2, Purpose: "billing"},
	}}
	sink := &memorySink{}
	checkpoints := NewMemoryCheckpointStore()
	replicator := &Replicator{Connector: stream, Sink: sink, Checkpoints: checkpoints, BatchSize: 10, Policy: PurposePolicy{AllowedPurposes: []string{"billing"}}}
	count, err := replicator.Pump(context.Background())
	if err != nil || count != 2 {
		t.Fatalf("pump: %d %v", count, err)
	}
	checkpoint, _ := checkpoints.Load(context.Background(), "fake-stream")
	if checkpoint.LSN != 2 {
		t.Fatalf("checkpoint must advance, got %+v", checkpoint)
	}
	if _, err := replicator.Pump(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(sink.applied) != 2 {
		t.Fatalf("checkpoint must prevent replay, got %d", len(sink.applied))
	}
	bad := &fakeStream{events: []CDCEvent{{ID: "e3", TenantID: "t1", Entity: "Order", Operation: "insert", LSN: 3, Purpose: "marketing"}}}
	checkpoints2 := NewMemoryCheckpointStore()
	replicator2 := &Replicator{Connector: bad, Sink: &memorySink{}, Checkpoints: checkpoints2, Policy: PurposePolicy{AllowedPurposes: []string{"billing"}}}
	if _, err := replicator2.Pump(context.Background()); err == nil {
		t.Fatal("expected purpose rejection")
	}
	_ = time.Now()
}
