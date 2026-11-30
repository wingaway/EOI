package pg

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/eep"
	"eoi/internal/kernel"
	"eoi/internal/runtime"
)

// ExecutionOutcome is what the adapter actually did inside the caller's
// transaction. The adapter owns the state mutation and emits the event; the
// service only authorizes, validates and records.
type ExecutionOutcome struct {
	State    string
	Event    runtime.Event
	Evidence []eep.Evidence
}

// ExecutionAdapter is the PG-side execution boundary. The shared eep.Adapter
// has no transaction handle, so PG execution adapters receive the caller's tx
// explicitly and never authorize anything themselves.
type ExecutionAdapter interface {
	Kind() string
	Execute(ctx context.Context, s *Service, tx pgx.Tx, req eep.Request, from string, cmd kernel.Command, attrs []byte) (ExecutionOutcome, error)
}

type pgExecutionAdapter struct {
	kind string
}

func NewExecutionAdapters() map[string]ExecutionAdapter {
	out := map[string]ExecutionAdapter{}
	for _, kind := range []string{"human", "agent", "software", "device"} {
		out[kind] = pgExecutionAdapter{kind: kind}
	}
	return out
}

func (a pgExecutionAdapter) Kind() string { return a.kind }

func (a pgExecutionAdapter) Execute(ctx context.Context, s *Service, tx pgx.Tx, req eep.Request, from string, cmd kernel.Command, attrs []byte) (ExecutionOutcome, error) {
	if req.Actor.Kind != a.kind {
		return ExecutionOutcome{}, fmt.Errorf("%w: adapter %s cannot execute actor kind %s", eep.ErrPolicy, a.kind, req.Actor.Kind)
	}
	if strings.TrimSpace(req.Actor.ID) == "" {
		return ExecutionOutcome{}, fmt.Errorf("%w: accountable actor is required", eep.ErrPolicy)
	}
	at := time.Now().UTC()
	updateForm := cmd.Name == "UpdateAttributes"
	if updateForm {
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.entity_instance SET attributes=$1::jsonb, updated_at=now()
			WHERE tenant_id=$2 AND type_name=$3 AND instance_id=$4`, attrs, req.TenantID, req.EntityType, req.EntityID); err != nil {
			return ExecutionOutcome{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.entity_instance SET state=$1, updated_at=now()
			WHERE tenant_id=$2 AND type_name=$3 AND instance_id=$4`, cmd.To, req.TenantID, req.EntityType, req.EntityID); err != nil {
			return ExecutionOutcome{}, err
		}
	}
	ev, err := s.appendEventTx(ctx, tx, req.TenantID, req.EntityType, req.EntityID, req.Command, from, cmd.To, req.Actor.ID, a.kind, at)
	if err != nil {
		return ExecutionOutcome{}, err
	}
	evidence := []eep.Evidence{{
		ID:     "evidence:" + req.ID + ":adapter",
		Kind:   "adapter_result",
		Detail: fmt.Sprintf(`{"adapter":%q,"actor":%q,"command":%q,"state":%q}`, a.kind, req.Actor.ID, req.Command, cmd.To),
		At:     at,
	}}
	return ExecutionOutcome{State: cmd.To, Event: ev, Evidence: evidence}, nil
}
