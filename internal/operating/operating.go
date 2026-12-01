package operating

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalid = errors.New("invalid operating plan")

type Goal struct {
	ID         string  `json:"id"`
	TenantID   string  `json:"tenant_id"`
	Name       string  `json:"name"`
	Owner      string  `json:"owner"`
	Capability string  `json:"capability"`
	Metric     string  `json:"metric"`
	Target     float64 `json:"target"`
	Status     string  `json:"status,omitempty"`
}

type TaskSpec struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Owner       string   `json:"owner"`
	Capability  string   `json:"capability"`
	DependsOn   []string `json:"depends_on"`
	Priority    int      `json:"priority"`
	Risk        string   `json:"risk"`
	MaxAttempts int      `json:"max_attempts"`
}

type Task struct {
	ID          string         `json:"id"`
	ActivityID  string         `json:"activity_id,omitempty"`
	Name        string         `json:"name"`
	Owner       string         `json:"owner"`
	Capability  string         `json:"capability"`
	DependsOn   []string       `json:"depends_on"`
	Condition   string         `json:"condition,omitempty"`
	Status      string         `json:"status"`
	Priority    int            `json:"priority,omitempty"`
	Risk        string         `json:"risk,omitempty"`
	MaxAttempts int            `json:"max_attempts,omitempty"`
	Input       map[string]any `json:"input,omitempty"`
	UpdatedAt   time.Time      `json:"updated_at,omitempty"`
}

type Activity struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id,omitempty"`
	GoalID    string    `json:"goal_id"`
	Status    string    `json:"status,omitempty"`
	Condition string    `json:"condition,omitempty"`
	Priority  int       `json:"priority,omitempty"`
	Tasks     []Task    `json:"tasks"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

type Outcome struct {
	Total       int               `json:"total"`
	Completed   int               `json:"completed"`
	Failed      int               `json:"failed"`
	Blocked     int               `json:"blocked"`
	GoalMet     bool              `json:"goal_met"`
	Metric      string            `json:"metric,omitempty"`
	Target      float64           `json:"target,omitempty"`
	Actual      float64           `json:"actual,omitempty"`
	Variance    float64           `json:"variance,omitempty"`
	Direction   string            `json:"direction,omitempty"`
	Guardrails  []GuardrailResult `json:"guardrails,omitempty"`
	Attribution []Attribution     `json:"attribution,omitempty"`
	EvaluatedAt time.Time         `json:"evaluated_at,omitempty"`
}

type Plan struct {
	Goal              Goal        `json:"goal"`
	OrchestrationMode string      `json:"orchestration_mode,omitempty"`
	Objective         *Objective  `json:"objective,omitempty"`
	Activity          Activity    `json:"activity"`
	Activities        []Activity  `json:"activities,omitempty"`
	Outcome           Outcome     `json:"outcome"`
	Executions        []Execution `json:"executions,omitempty"`
}

// Fact is an observed business fact. Outcomes are computed from facts, not
// typed into an API as a bare number.
type Fact struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id,omitempty"`
	Metric     string    `json:"metric"`
	Value      float64   `json:"value"`
	Unit       string    `json:"unit,omitempty"`
	Source     string    `json:"source,omitempty"`
	Evidence   string    `json:"evidence,omitempty"`
	RecordedAt time.Time `json:"recorded_at,omitempty"`
}

// MetricBinding maps a runtime command/event to an operating metric. A binding
// is configuration, not a manual fact: every successful matching execution
// writes a fact inside the same transaction that changed the entity.
type MetricBinding struct {
	TenantID    string    `json:"tenant_id,omitempty"`
	Metric      string    `json:"metric"`
	EventType   string    `json:"event_type"`
	ValueField  string    `json:"value_field,omitempty"`
	Aggregation string    `json:"aggregation,omitempty"`
	Enabled     bool      `json:"enabled"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
}

// ModelChangeProposal is the feedback edge from an operating outcome back to
// the model: it names the goal/metric and the exact variance that should be
// reviewed before the next model release.
type ModelChangeProposal struct {
	ID             string         `json:"id"`
	TenantID       string         `json:"tenant_id,omitempty"`
	ObjectiveID    string         `json:"objective_id"`
	GoalID         string         `json:"goal_id,omitempty"`
	Metric         string         `json:"metric"`
	Actual         float64        `json:"actual"`
	Target         float64        `json:"target"`
	Variance       float64        `json:"variance"`
	Status         string         `json:"status"`
	Recommendation string         `json:"recommendation"`
	Decision       string         `json:"decision,omitempty"`
	DecidedBy      string         `json:"decided_by,omitempty"`
	DecidedAt      time.Time      `json:"decided_at,omitempty"`
	AppliedVersion string         `json:"applied_version,omitempty"`
	Details        map[string]any `json:"details,omitempty"`
	CreatedAt      time.Time      `json:"created_at,omitempty"`
}

type Planner struct{}

func NewPlanner() *Planner { return &Planner{} }

// NamedHuman reports whether an owner is a concrete human identity rather than
// a role placeholder such as "owner" or "clinic-owner".
func NamedHuman(owner string) bool {
	owner = strings.TrimSpace(owner)
	return strings.HasPrefix(owner, "human:") && len(strings.TrimPrefix(owner, "human:")) > 0
}

func (p *Planner) Plan(goal Goal, specs []TaskSpec) (*Activity, error) {
	if goal.ID == "" || goal.Name == "" || !NamedHuman(goal.Owner) {
		return nil, fmt.Errorf("%w: goal id, name and a named human owner (human:<id>) are required", ErrInvalid)
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("%w: at least one task is required", ErrInvalid)
	}
	seen := map[string]bool{}
	for _, spec := range specs {
		if spec.ID == "" || spec.Name == "" || spec.Owner == "" || spec.Capability == "" {
			return nil, fmt.Errorf("%w: task id, name, owner and capability are required", ErrInvalid)
		}
		if seen[spec.ID] {
			return nil, fmt.Errorf("%w: duplicate task %s", ErrInvalid, spec.ID)
		}
		seen[spec.ID] = true
		if spec.MaxAttempts < 0 {
			return nil, fmt.Errorf("%w: task %s max_attempts must be non-negative", ErrInvalid, spec.ID)
		}
	}
	for _, spec := range specs {
		for _, dep := range spec.DependsOn {
			if !seen[dep] {
				return nil, fmt.Errorf("%w: task %s depends on unknown task %s", ErrInvalid, spec.ID, dep)
			}
			if dep == spec.ID {
				return nil, fmt.Errorf("%w: task %s depends on itself", ErrInvalid, spec.ID)
			}
		}
	}
	act := &Activity{ID: "activity:" + goal.ID, GoalID: goal.ID, Status: "pending", CreatedAt: time.Now().UTC()}
	for _, spec := range specs {
		maxAttempts := spec.MaxAttempts
		if maxAttempts == 0 {
			maxAttempts = 3
		}
		act.Tasks = append(act.Tasks, Task{
			ID: spec.ID, ActivityID: act.ID, Name: spec.Name, Owner: spec.Owner,
			Capability: spec.Capability, DependsOn: append([]string(nil), spec.DependsOn...),
			Status: "pending", Priority: spec.Priority, Risk: spec.Risk, MaxAttempts: maxAttempts,
		})
	}
	return act, nil
}

func (p *Planner) SetStatus(act *Activity, taskID, status string) error {
	return p.Apply(act, taskID, status)
}

// Apply changes only the task's plan state. Execution facts (assignee,
// provider, attempts, outcome) belong to operating.Execution and must never be
// written back onto Task.
func (p *Planner) Apply(act *Activity, taskID, status string) error {
	if act == nil {
		return fmt.Errorf("%w: nil activity", ErrInvalid)
	}
	if !validStatus(status) {
		return fmt.Errorf("%w: status %s", ErrInvalid, status)
	}
	for i := range act.Tasks {
		if act.Tasks[i].ID != taskID {
			continue
		}
		if act.Tasks[i].Status == "completed" {
			return fmt.Errorf("%w: task %s is already completed", ErrInvalid, taskID)
		}
		act.Tasks[i].Status = status
		act.Tasks[i].UpdatedAt = time.Now().UTC()
		return nil
	}
	return fmt.Errorf("%w: unknown task %s", ErrInvalid, taskID)
}

func (p *Planner) Ready(act *Activity) []Task {
	if act == nil {
		return nil
	}
	var out []Task
	for _, task := range act.Tasks {
		if task.Status != "pending" && task.Status != "ready" && task.Status != "blocked" {
			continue
		}
		ready := true
		for _, dep := range task.DependsOn {
			if !taskCompleted(act, dep) {
				ready = false
				break
			}
		}
		if ready {
			out = append(out, task)
		}
	}
	return out
}

func (p *Planner) Next(act *Activity) *Task {
	ready := p.Ready(act)
	if len(ready) == 0 {
		return nil
	}
	next := ready[0]
	for _, task := range ready[1:] {
		if task.Priority > next.Priority {
			next = task
		}
	}
	copy := next
	return &copy
}

func Evaluate(act *Activity) Outcome {
	out := Outcome{}
	if act == nil {
		return out
	}
	out.Total = len(act.Tasks)
	for _, t := range act.Tasks {
		switch t.Status {
		case "completed":
			out.Completed++
		case "failed":
			out.Failed++
		case "blocked":
			out.Blocked++
		}
	}
	out.GoalMet = out.Total > 0 && out.Completed == out.Total
	return out
}

func validStatus(status string) bool {
	switch status {
	case "pending", "ready", "assigned", "running", "completed", "failed", "blocked", "cancelled":
		return true
	}
	return false
}

func taskCompleted(act *Activity, taskID string) bool {
	for _, t := range act.Tasks {
		if t.ID == taskID {
			return t.Status == "completed" || t.Status == "cancelled"
		}
	}
	return false
}
