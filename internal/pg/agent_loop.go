package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/intelligence"
	"eoi/internal/runtime"
)

// AgentPlan is one decision of an autonomous agent: call a tool, or stop.
type AgentPlan struct {
	Tool      string         `json:"tool,omitempty"`
	Arguments map[string]any `json:"arguments,omitempty"`
	Done      bool           `json:"done,omitempty"`
	Reason    string         `json:"reason,omitempty"`
}

// AgentStepPlanner decides the next action. It only sees the run, the profile
// and the steps already taken; it cannot write state itself.
type AgentStepPlanner interface {
	NextStep(ctx context.Context, run AgentRun, profile AgentProfile) (AgentPlan, error)
}

// AgentToolExecutor runs one tool through the existing whitelist gateway.
type AgentToolExecutor interface {
	ExecuteTool(ctx context.Context, tenantID, agentID, tool string, args map[string]any) (any, int64, error)
}

func (s *Service) GetAgentRun(ctx context.Context, tenantID, runID string) (*AgentRun, error) {
	var run AgentRun
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var steps []byte
		err := tx.QueryRow(ctx, `SELECT run_id, agent_id, goal, status, steps, cost_cents, error, outcome, started_at, finished_at
			FROM eoi_core.agent_run WHERE tenant_id=$1 AND run_id=$2`, tenantID, runID).
			Scan(&run.RunID, &run.AgentID, &run.Goal, &run.Status, &steps, &run.CostCents, &run.Error, &run.Outcome, &run.StartedAt, &run.FinishedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: agent run %s", runtime.ErrNotFound, runID)
		}
		if err != nil {
			return err
		}
		_ = json.Unmarshal(steps, &run.Steps)
		run.TenantID = tenantID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// AuthorizeAgentStep is the pre-flight gate. Before this existed the API ran a
// tool first and only then discovered the step or budget limit, so an
// over-budget call had already happened. The same limits are still re-checked
// in RecordAgentStep, which is the transactional source of truth.
func (s *Service) AuthorizeAgentStep(ctx context.Context, tenantID, runID, tool string, costCents int64) (*AgentRun, *AgentProfile, error) {
	run, err := s.GetAgentRun(ctx, tenantID, runID)
	if err != nil {
		return nil, nil, err
	}
	if run.Status != "running" {
		return nil, nil, fmt.Errorf("agent run is %s", run.Status)
	}
	var profile *AgentProfile
	profiles, err := s.ListAgentProfiles(ctx, tenantID)
	if err != nil {
		return nil, nil, err
	}
	for i := range profiles {
		if profiles[i].AgentID == run.AgentID {
			profile = &profiles[i]
			break
		}
	}
	if profile == nil || !profile.Enabled {
		return nil, nil, fmt.Errorf("agent profile %s is unavailable", run.AgentID)
	}
	if !containsString(profile.Tools, tool) {
		return nil, nil, fmt.Errorf("tool %s is not allowed", tool)
	}
	if len(run.Steps) >= profile.MaxSteps {
		return nil, nil, fmt.Errorf("agent max steps reached")
	}
	if costCents < 0 {
		return nil, nil, fmt.Errorf("negative step cost")
	}
	// The exact cost of a tool is only known after it runs, so an already
	// exhausted budget must block here; the remaining overshoot is caught by
	// RecordAgentStep once the real cost is known.
	if profile.BudgetCents > 0 && run.CostCents >= profile.BudgetCents {
		return nil, nil, fmt.Errorf("agent budget exceeded")
	}
	if run.CostCents+costCents > profile.BudgetCents {
		return nil, nil, fmt.Errorf("agent budget exceeded")
	}
	return run, profile, nil
}

// RunAgentLoop is the autonomous loop: plan → pre-flight → execute → record →
// replan. A failed tool does not kill the run; the failure becomes a recorded
// step the planner can react to. The loop stops on a plan that says done, on
// the iteration cap, or on a gate violation.
func (s *Service) RunAgentLoop(ctx context.Context, tenantID, runID string, planner AgentStepPlanner, tools AgentToolExecutor, maxIterations int) (*AgentRun, error) {
	if planner == nil || tools == nil {
		return nil, fmt.Errorf("agent loop requires a planner and a tool executor")
	}
	if maxIterations <= 0 || maxIterations > 100 {
		maxIterations = 10
	}
	run, err := s.GetAgentRun(ctx, tenantID, runID)
	if err != nil {
		return nil, err
	}
	for i := 0; i < maxIterations; i++ {
		if run.Status != "running" {
			return run, nil
		}
		var profile *AgentProfile
		profiles, err := s.ListAgentProfiles(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		for j := range profiles {
			if profiles[j].AgentID == run.AgentID {
				profile = &profiles[j]
				break
			}
		}
		if profile == nil || !profile.Enabled {
			return s.failAgentRun(ctx, tenantID, runID, "agent profile is unavailable")
		}
		plan, err := planner.NextStep(ctx, *run, *profile)
		if err != nil {
			return s.failAgentRun(ctx, tenantID, runID, "planner: "+err.Error())
		}
		if plan.Done {
			// The completion decision is part of the audit trail: outcome says
			// why the agent stopped.
			return s.FinishAgentRunWithOutcome(ctx, tenantID, runID, "completed", plan.Reason)
		}
		if plan.Tool == "" {
			return s.failAgentRun(ctx, tenantID, runID, "planner returned neither a tool nor a completion")
		}
		if _, _, err := s.AuthorizeAgentStep(ctx, tenantID, runID, plan.Tool, 0); err != nil {
			return s.failAgentRun(ctx, tenantID, runID, err.Error())
		}
		output, cost, toolErr := tools.ExecuteTool(ctx, tenantID, run.AgentID, plan.Tool, plan.Arguments)
		step := intelligence.ToolCall{Tool: plan.Tool, Arguments: plan.Arguments, CostCents: cost, At: time.Now().UTC()}
		if toolErr != nil {
			step.Status = "failed"
			step.Error = toolErr.Error()
		} else {
			step.Status = "completed"
			step.Output = output
		}
		updated, err := s.RecordAgentStep(ctx, tenantID, runID, step)
		if err != nil {
			// A gate rejection at record time is authoritative: stop the run
			// instead of retrying the same over-limit step.
			return s.failAgentRun(ctx, tenantID, runID, err.Error())
		}
		run = updated
	}
	return s.FinishAgentRun(ctx, tenantID, runID, "completed")
}

func (s *Service) failAgentRun(ctx context.Context, tenantID, runID, reason string) (*AgentRun, error) {
	finished, err := s.FinishAgentRunWithOutcome(ctx, tenantID, runID, "failed", reason)
	if err != nil {
		return nil, err
	}
	return finished, nil
}
