package intelligence

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"eoi/internal/eep"
	"eoi/internal/governance"
)

var (
	ErrProposal = errors.New("invalid proposal")
	ErrAgent    = errors.New("agent runtime error")
)

type Proposal struct {
	ID               string              `json:"id"`
	TenantID         string              `json:"tenant_id"`
	Actor            governance.Identity `json:"actor"`
	Capability       string              `json:"capability"`
	EntityType       string              `json:"entity_type"`
	EntityID         string              `json:"entity_id"`
	Command          string              `json:"command"`
	Rationale        string              `json:"rationale"`
	AccountableOwner string              `json:"accountable_owner,omitempty"`
	Status           string              `json:"status"`
	CreatedAt        time.Time           `json:"created_at,omitempty"`
}

type Gateway struct {
	mu        sync.Mutex
	proposals map[string]Proposal
	eep       *eep.Service
}

func New(svc *eep.Service) *Gateway {
	return &Gateway{proposals: map[string]Proposal{}, eep: svc}
}

func (g *Gateway) Propose(p Proposal) (*Proposal, error) {
	if p.ID == "" || p.TenantID == "" || p.Actor.ID == "" || p.Capability == "" ||
		p.EntityType == "" || p.EntityID == "" || p.Command == "" {
		return nil, fmt.Errorf("%w: incomplete proposal", ErrProposal)
	}
	if p.Actor.TenantID != p.TenantID {
		return nil, fmt.Errorf("%w: actor tenant mismatch", ErrProposal)
	}
	if p.Actor.Kind == "agent" {
		if err := ValidateAccountableOwner(p.AccountableOwner); err != nil {
			return nil, fmt.Errorf("%w: agent proposal requires an accountable natural person: %v", ErrProposal, err)
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.proposals[p.ID]; ok {
		return nil, fmt.Errorf("%w: duplicate proposal %s", ErrProposal, p.ID)
	}
	p.Status = "proposed"
	p.CreatedAt = time.Now().UTC()
	g.proposals[p.ID] = p
	copy := p
	return &copy, nil
}

func (g *Gateway) Get(id string) (*Proposal, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	p, ok := g.proposals[id]
	if !ok {
		return nil, false
	}
	copy := p
	return &copy, true
}

func (g *Gateway) Execute(proposalID, grantID string) (*eep.Result, error) {
	g.mu.Lock()
	p, ok := g.proposals[proposalID]
	g.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("%w: unknown proposal %s", ErrProposal, proposalID)
	}
	if p.Status != "proposed" {
		return nil, fmt.Errorf("%w: proposal is %s", ErrProposal, p.Status)
	}
	res, err := g.eep.Execute(eep.Request{
		ID: "proposal:" + p.ID, TenantID: p.TenantID, Actor: p.Actor, GrantID: grantID,
		Capability: p.Capability, EntityType: p.EntityType, EntityID: p.EntityID, Command: p.Command,
	})
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	p.Status = "executed"
	g.proposals[proposalID] = p
	g.mu.Unlock()
	return res, nil
}

type Profile struct {
	ID          string   `json:"id"`
	TenantID    string   `json:"tenant_id"`
	Name        string   `json:"name"`
	Model       string   `json:"model"`
	Tools       []string `json:"tools"`
	MaxSteps    int      `json:"max_steps"`
	BudgetCents int64    `json:"budget_cents"`
	Risk        string   `json:"risk"`
	Enabled     bool     `json:"enabled"`
}

type ToolCall struct {
	Index     int            `json:"index"`
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
	CostCents int64          `json:"cost_cents"`
	Status    string         `json:"status"`
	Output    any            `json:"output,omitempty"`
	Error     string         `json:"error,omitempty"`
	At        time.Time      `json:"at"`
}

type Run struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	AgentID    string     `json:"agent_id"`
	Goal       string     `json:"goal"`
	Status     string     `json:"status"`
	Steps      []ToolCall `json:"steps"`
	CostCents  int64      `json:"cost_cents"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type ToolFunc func(ctx context.Context, tenantID, agentID string, args map[string]any) (any, int64, error)

type Runtime struct {
	mu       sync.Mutex
	profiles map[string]Profile
	runs     map[string]*Run
	tools    map[string]ToolFunc
}

func NewRuntime() *Runtime {
	return &Runtime{profiles: map[string]Profile{}, runs: map[string]*Run{}, tools: map[string]ToolFunc{}}
}

func (r *Runtime) RegisterProfile(p Profile) error {
	if p.ID == "" || p.TenantID == "" || p.Name == "" {
		return fmt.Errorf("%w: profile id, tenant and name are required", ErrAgent)
	}
	if p.MaxSteps <= 0 || p.MaxSteps > 100 {
		return fmt.Errorf("%w: max_steps must be 1..100", ErrAgent)
	}
	if p.BudgetCents < 0 {
		return fmt.Errorf("%w: budget_cents must be non-negative", ErrAgent)
	}
	key := profileKey(p.TenantID, p.ID)
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.profiles[key]; ok {
		return fmt.Errorf("%w: duplicate profile %s", ErrAgent, p.ID)
	}
	r.profiles[key] = p
	return nil
}

func (r *Runtime) RegisterTool(name string, fn ToolFunc) error {
	if name == "" || fn == nil {
		return fmt.Errorf("%w: tool name and function are required", ErrAgent)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tools[name]; ok {
		return fmt.Errorf("%w: duplicate tool %s", ErrAgent, name)
	}
	r.tools[name] = fn
	return nil
}

func (r *Runtime) Start(tenantID, profileID, goal string) (*Run, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	profile, ok := r.profiles[profileKey(tenantID, profileID)]
	if !ok || !profile.Enabled {
		return nil, fmt.Errorf("%w: profile %s is unavailable", ErrAgent, profileID)
	}
	if goal == "" {
		return nil, fmt.Errorf("%w: goal is required", ErrAgent)
	}
	run := &Run{
		ID: "run-" + randomSuffix(), TenantID: tenantID, AgentID: profileID, Goal: goal,
		Status: "running", StartedAt: time.Now().UTC(),
	}
	r.runs[tenantID+"\x00"+run.ID] = run
	copy := *run
	copy.Steps = nil
	return &copy, nil
}

func (r *Runtime) Call(ctx context.Context, tenantID, runID, tool string, args map[string]any, costCents int64) (*Run, error) {
	r.mu.Lock()
	run, ok := r.runs[tenantID+"\x00"+runID]
	if !ok {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: unknown run %s", ErrAgent, runID)
	}
	if run.Status != "running" {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: run is %s", ErrAgent, run.Status)
	}
	profile := r.profiles[profileKey(tenantID, run.AgentID)]
	if !contains(profile.Tools, tool) {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: tool %s is not allowed for agent %s", ErrAgent, tool, profile.ID)
	}
	fn, ok := r.tools[tool]
	if !ok {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: tool %s is not registered", ErrAgent, tool)
	}
	if len(run.Steps) >= profile.MaxSteps {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: max steps reached", ErrAgent)
	}
	if run.CostCents+costCents > profile.BudgetCents {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: budget exceeded", ErrAgent)
	}
	r.mu.Unlock()

	output, actualCost, err := fn(ctx, tenantID, run.AgentID, args)
	if actualCost > 0 {
		costCents = actualCost
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	call := ToolCall{Index: len(run.Steps) + 1, Tool: tool, Arguments: args, CostCents: costCents, At: time.Now().UTC()}
	if err != nil {
		call.Status = "failed"
		call.Error = err.Error()
		run.Status = "failed"
		run.Error = err.Error()
		now := time.Now().UTC()
		run.FinishedAt = &now
	} else {
		call.Status = "completed"
		call.Output = output
		run.CostCents += costCents
	}
	run.Steps = append(run.Steps, call)
	copy := *run
	copy.Steps = append([]ToolCall(nil), run.Steps...)
	return &copy, err
}

func (r *Runtime) Finish(tenantID, runID, status string) (*Run, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[tenantID+"\x00"+runID]
	if !ok {
		return nil, fmt.Errorf("%w: unknown run %s", ErrAgent, runID)
	}
	if run.Status != "running" {
		return nil, fmt.Errorf("%w: run is %s", ErrAgent, run.Status)
	}
	if status != "completed" && status != "failed" && status != "cancelled" {
		return nil, fmt.Errorf("%w: invalid finish status %s", ErrAgent, status)
	}
	run.Status = status
	now := time.Now().UTC()
	run.FinishedAt = &now
	copy := *run
	copy.Steps = append([]ToolCall(nil), run.Steps...)
	return &copy, nil
}

func (r *Runtime) Run(tenantID, id string) (*Run, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[tenantID+"\x00"+id]
	if !ok {
		return nil, false
	}
	copy := *run
	copy.Steps = append([]ToolCall(nil), run.Steps...)
	return &copy, true
}

func profileKey(tenantID, id string) string { return tenantID + "\x00" + id }

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func randomSuffix() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
