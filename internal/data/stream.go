package data

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// CDCEvent is a row-level change in the source system. LSN is a monotonic
// log sequence number; consumers checkpoint it so a restart resumes rather than
// re-reads the whole source.
type CDCEvent struct {
	ID          string         `json:"id"`
	TenantID    string         `json:"tenant_id"`
	ConnectorID string         `json:"connector_id"`
	Entity      string         `json:"entity"`
	Operation   string         `json:"operation"` // insert, update, delete
	Before      map[string]any `json:"before,omitempty"`
	After       map[string]any `json:"after,omitempty"`
	LSN         int64          `json:"lsn"`
	OccurredAt  time.Time      `json:"occurred_at"`
	Purpose     string         `json:"purpose,omitempty"`
}

// StreamConnector is a CDC or message-bus source. It is deliberately pull
// based: the replicator controls checkpointing and backpressure, while the
// connector only exposes a cursor.
type StreamConnector interface {
	Stream(ctx context.Context, fromLSN int64, limit int) ([]CDCEvent, error)
}

type StreamCheckpoint struct {
	ConnectorID string    `json:"connector_id"`
	LSN         int64     `json:"lsn"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CheckpointStore interface {
	Load(ctx context.Context, connectorID string) (StreamCheckpoint, error)
	Save(ctx context.Context, checkpoint StreamCheckpoint) error
}

type MemoryCheckpointStore struct {
	mu     sync.Mutex
	points map[string]StreamCheckpoint
}

func NewMemoryCheckpointStore() *MemoryCheckpointStore {
	return &MemoryCheckpointStore{points: map[string]StreamCheckpoint{}}
}

func (m *MemoryCheckpointStore) Load(_ context.Context, connectorID string) (StreamCheckpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.points[connectorID], nil
}

func (m *MemoryCheckpointStore) Save(_ context.Context, checkpoint StreamCheckpoint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.points[checkpoint.ConnectorID] = checkpoint
	return nil
}

// EventSink applies a change to the target. Returning an error prevents the
// checkpoint from advancing, so at-least-once delivery is explicit.
type EventSink interface {
	Apply(ctx context.Context, event CDCEvent) error
}

// PurposePolicy enforces purpose limitation at the data boundary. A connector
// cannot export data for a purpose the tenant did not authorize.
type PurposePolicy struct {
	AllowedPurposes []string `json:"allowed_purposes"`
	DeniedEntities  []string `json:"denied_entities,omitempty"`
}

func (p PurposePolicy) Authorize(event CDCEvent) error {
	if len(p.AllowedPurposes) > 0 {
		allowed := false
		for _, purpose := range p.AllowedPurposes {
			if purpose == event.Purpose {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("%w: purpose %q is not allowed", ErrInvalid, event.Purpose)
		}
	}
	for _, entity := range p.DeniedEntities {
		if entity == event.Entity {
			return fmt.Errorf("%w: entity %s is denied", ErrInvalid, event.Entity)
		}
	}
	return nil
}

// Replicator pumps a stream into a sink with checkpointing, purpose checks and
// bounded batches. It does not hide failures: a failed apply stops the pump.
type Replicator struct {
	Connector   StreamConnector
	Sink        EventSink
	Checkpoints CheckpointStore
	Policy      PurposePolicy
	BatchSize   int
	MaxBatches  int
}

func (r *Replicator) Pump(ctx context.Context) (int, error) {
	if r.Connector == nil || r.Sink == nil || r.Checkpoints == nil {
		return 0, fmt.Errorf("%w: connector, sink and checkpoint store are required", ErrInvalid)
	}
	if r.BatchSize <= 0 {
		r.BatchSize = 100
	}
	name := connectorName(r.Connector)
	checkpoint, err := r.Checkpoints.Load(ctx, name)
	if err != nil {
		return 0, err
	}
	if checkpoint.ConnectorID == "" {
		checkpoint.ConnectorID = name
	}
	total := 0
	for batch := 0; ; batch++ {
		if r.MaxBatches > 0 && batch >= r.MaxBatches {
			break
		}
		events, err := r.Connector.Stream(ctx, checkpoint.LSN, r.BatchSize)
		if err != nil {
			return total, err
		}
		if len(events) == 0 {
			break
		}
		for _, event := range events {
			if event.LSN <= checkpoint.LSN {
				continue
			}
			if err := r.Policy.Authorize(event); err != nil {
				return total, err
			}
			if err := r.Sink.Apply(ctx, event); err != nil {
				return total, err
			}
			checkpoint = StreamCheckpoint{ConnectorID: checkpoint.ConnectorID, LSN: event.LSN, UpdatedAt: time.Now().UTC()}
			total++
		}
		if err := r.Checkpoints.Save(ctx, checkpoint); err != nil {
			return total, err
		}
		if len(events) < r.BatchSize {
			break
		}
	}
	return total, nil
}

func connectorName(c StreamConnector) string {
	type named interface{ Name() string }
	if n, ok := c.(named); ok {
		return n.Name()
	}
	return strings.TrimSpace(fmt.Sprintf("%T", c))
}

// SliceConnector is the deterministic connector used by simulations and
// integration tests. It proves that the same Replicator used for a future
// Debezium/Pulsar adapter can be exercised without a broker.
type SliceConnector struct {
	ID     string
	Events []CDCEvent
}

func (s *SliceConnector) Name() string { return s.ID }

func (s *SliceConnector) Stream(_ context.Context, fromLSN int64, limit int) ([]CDCEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	out := make([]CDCEvent, 0, limit)
	for _, event := range s.Events {
		if event.LSN <= fromLSN {
			continue
		}
		out = append(out, event)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}
