package projection

import (
	"errors"
	"fmt"
	"time"

	"eoi/internal/eep"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/runtime"
)

var (
	ErrBinding      = errors.New("projection binding rejected")
	ErrUnauthorized = errors.New("projection execution unauthorized")
	ErrApproval     = errors.New("projection execution approval required")
	ErrInput        = errors.New("projection execution input invalid")
)

// CommandBinding is the contract between a projected action button and the
// deterministic runtime. It carries the authority, lifecycle edge, required
// event fields and evidence requirement, so a surface cannot invent an action
// that the model does not contain.
type CommandBinding struct {
	WorkspaceID      string   `json:"workspace_id"`
	Entity           string   `json:"entity"`
	Command          string   `json:"command"`
	Permission       string   `json:"permission"`
	Capability       string   `json:"capability"`
	Risk             string   `json:"risk"`
	RequiresApproval bool     `json:"requires_approval"`
	From             []string `json:"from"`
	To               string   `json:"to"`
	RequiredFields   []string `json:"required_fields,omitempty"`
	EvidenceRequired bool     `json:"evidence_required,omitempty"`
}

// Bindings returns every action exposed by the projection, including the
// event-contract obligations that the executor must satisfy.
func Bindings(pkg kernel.Package, role string) ([]CommandBinding, error) {
	if err := pkg.Validate(); err != nil {
		return nil, fmt.Errorf("projection: invalid package: %w", err)
	}
	var out []CommandBinding
	for _, workspace := range pkg.Workspaces {
		if role != "" && !contains(workspace.Roles, role) {
			continue
		}
		for _, action := range workspace.Actions {
			command, ok := pkg.Command(workspace.Entity, action.Name)
			if !ok {
				return nil, fmt.Errorf("projection: workspace %s references unknown action %s", workspace.ID, action.Name)
			}
			permission := action.Permission
			if permission == "" {
				permission = command.Permission
			}
			binding := CommandBinding{
				WorkspaceID: workspace.ID, Entity: workspace.Entity, Command: command.Name,
				Permission: permission, Capability: command.Capability, Risk: command.Risk,
				RequiresApproval: command.RequiresApproval, From: append([]string(nil), command.From...), To: command.To,
			}
			if contract, ok := pkg.EventContractFor(workspace.Entity, command.Name); ok {
				binding.RequiredFields = append([]string(nil), contract.RequiredFields...)
				binding.EvidenceRequired = contract.EvidenceRequired
			}
			out = append(out, binding)
		}
	}
	return out, nil
}

// Principal is the minimal actor shape an authorizer sees.
type Principal struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Roles []string `json:"roles,omitempty"`
}

// Grant is a bounded authority handed to an execution surface. Empty
// WorkspaceID or Commands means "not narrowed by this dimension"; Permissions
// are always required. The extra capability/entity/expiry fields are an
// optional narrowing of a production EEP grant; they never widen it.
type Grant struct {
	ID          string     `json:"id"`
	TenantID    string     `json:"tenant_id,omitempty"`
	Subject     string     `json:"subject,omitempty"`
	WorkspaceID string     `json:"workspace_id,omitempty"`
	Permissions []string   `json:"permissions"`
	Commands    []string   `json:"commands,omitempty"`
	Capability  string     `json:"capability,omitempty"`
	EntityType  string     `json:"entity_type,omitempty"`
	EntityID    string     `json:"entity_id,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// GrantFromEEP projects a production EEP grant into the narrow view a
// projection executor needs. EEP remains the authority of record: this adapter
// only copies the bounded fields, and an empty field stays empty (never a
// wildcard introduced by the projection layer).
func GrantFromEEP(g eep.Grant) *Grant {
	var expires *time.Time
	if !g.ExpiresAt.IsZero() {
		value := g.ExpiresAt
		expires = &value
	}
	return &Grant{
		ID:          g.ID,
		TenantID:    g.TenantID,
		Subject:     g.ActorID,
		Permissions: []string{g.Permission},
		Capability:  g.Capability,
		EntityType:  g.EntityType,
		EntityID:    g.EntityID,
		ExpiresAt:   expires,
	}
}

type Authorizer interface {
	Authorize(grant *Grant, binding CommandBinding, principal Principal) error
}

// PermissionAuthorizer is the reference grant check. Production EEP remains
// the authority of record; this type is the projection-side PEP contract.
type PermissionAuthorizer struct{}

func (PermissionAuthorizer) Authorize(grant *Grant, binding CommandBinding, principal Principal) error {
	if grant == nil {
		return fmt.Errorf("%w: no grant", ErrUnauthorized)
	}
	if grant.Subject != "" && principal.ID != "" && grant.Subject != principal.ID {
		return fmt.Errorf("%w: grant subject %s does not match %s", ErrUnauthorized, grant.Subject, principal.ID)
	}
	if grant.ExpiresAt != nil && !time.Now().Before(*grant.ExpiresAt) {
		return fmt.Errorf("%w: grant expired at %s", ErrUnauthorized, grant.ExpiresAt.Format(time.RFC3339))
	}
	if grant.Capability != "" && grant.Capability != binding.Capability {
		return fmt.Errorf("%w: grant capability %s does not match %s", ErrUnauthorized, grant.Capability, binding.Capability)
	}
	if grant.EntityType != "" && grant.EntityType != binding.Entity {
		return fmt.Errorf("%w: grant entity %s does not match %s", ErrUnauthorized, grant.EntityType, binding.Entity)
	}
	if grant.WorkspaceID != "" && grant.WorkspaceID != binding.WorkspaceID {
		return fmt.Errorf("%w: grant is scoped to workspace %s", ErrUnauthorized, grant.WorkspaceID)
	}
	if len(grant.Commands) > 0 && !contains(grant.Commands, binding.Command) {
		return fmt.Errorf("%w: grant does not allow command %s", ErrUnauthorized, binding.Command)
	}
	if !contains(grant.Permissions, binding.Permission) {
		return fmt.Errorf("%w: grant lacks permission %s", ErrUnauthorized, binding.Permission)
	}
	return nil
}

// DenyAll is the safe default when no authorizer is configured.
type DenyAll struct{}

func (DenyAll) Authorize(*Grant, CommandBinding, Principal) error {
	return fmt.Errorf("%w: projection executor has no authorizer", ErrUnauthorized)
}

type Request struct {
	WorkspaceID     string         `json:"workspace_id"`
	Entity          string         `json:"entity"`
	ID              string         `json:"id"`
	Command         string         `json:"command"`
	Principal       Principal      `json:"principal"`
	Attributes      map[string]any `json:"attributes,omitempty"`
	Evidence        []string       `json:"evidence,omitempty"`
	Approval        *Approval      `json:"approval,omitempty"`
	Grant           *Grant         `json:"grant,omitempty"`
	CreateIfMissing bool           `json:"create_if_missing,omitempty"`
	TenantID        string         `json:"tenant_id,omitempty"`
}

// Approval is the projection-side proof that a human approved a high-risk
// command. The ID is recorded as evidence of the approval act.
type Approval struct {
	ID          string `json:"id"`
	ApprovedBy  string `json:"approved_by,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
}

type Result struct {
	Binding  CommandBinding `json:"binding"`
	Approval *Approval      `json:"approval,omitempty"`
	State    string         `json:"state"`
	Event    runtime.Event  `json:"event"`
}

type Executor struct {
	pkg        kernel.Package
	compiled   *model.Compiled
	engine     *runtime.Engine
	authorizer Authorizer
	bindings   []CommandBinding
}

func NewExecutor(pkg kernel.Package, authorizer Authorizer) (*Executor, error) {
	compiled, err := model.Compile(pkg)
	if err != nil {
		return nil, fmt.Errorf("projection executor: %w", err)
	}
	bindings, err := Bindings(pkg, "")
	if err != nil {
		return nil, err
	}
	if authorizer == nil {
		authorizer = DenyAll{}
	}
	return &Executor{pkg: pkg, compiled: compiled, engine: runtime.NewEngine(), authorizer: authorizer, bindings: bindings}, nil
}

// Execute resolves the binding exposed by a surface, authorizes it, creates a
// missing record only when explicitly requested, and runs the deterministic
// runtime. State and event are returned only after the runtime accepts them.
func (e *Executor) Execute(req Request) (Result, error) {
	binding, ok := e.binding(req.WorkspaceID, req.Command)
	if !ok {
		return Result{}, fmt.Errorf("%w: workspace %s does not expose command %s", ErrBinding, req.WorkspaceID, req.Command)
	}
	if req.Entity != "" && req.Entity != binding.Entity {
		return Result{}, fmt.Errorf("%w: entity %s does not match binding %s", ErrBinding, req.Entity, binding.Entity)
	}
	if req.ID == "" {
		return Result{}, fmt.Errorf("%w: id is required", ErrInput)
	}
	tenant := req.TenantID
	if tenant == "" {
		tenant = "projection"
	}
	if req.Grant != nil && req.Grant.EntityID != "" && req.Grant.EntityID != req.ID {
		return Result{}, fmt.Errorf("%w: grant entity id %s does not match %s", ErrUnauthorized, req.Grant.EntityID, req.ID)
	}
	if req.Grant != nil && req.Grant.TenantID != "" && req.Grant.TenantID != tenant {
		return Result{}, fmt.Errorf("%w: grant tenant %s does not match %s", ErrUnauthorized, req.Grant.TenantID, tenant)
	}
	if err := e.authorizer.Authorize(req.Grant, binding, req.Principal); err != nil {
		return Result{}, err
	}
	if binding.RequiresApproval {
		if req.Approval == nil || req.Approval.ID == "" {
			return Result{}, fmt.Errorf("%w: command %s requires an approval id", ErrApproval, binding.Command)
		}
		if req.Approval.WorkspaceID != "" && req.Approval.WorkspaceID != binding.WorkspaceID {
			return Result{}, fmt.Errorf("%w: approval is scoped to workspace %s", ErrApproval, req.Approval.WorkspaceID)
		}
	}
	if err := e.engine.Load(tenant, e.compiled); err != nil {
		return Result{}, err
	}
	if req.CreateIfMissing {
		if _, err := e.engine.Get(tenant, binding.Entity, req.ID); err != nil {
			if !errors.Is(err, runtime.ErrNotFound) {
				return Result{}, err
			}
			if _, err := e.engine.Create(tenant, binding.Entity, req.ID, req.Attributes); err != nil {
				return Result{}, err
			}
		}
	}
	supplied := map[string]any{}
	if len(req.Evidence) > 0 {
		supplied["evidence"] = req.Evidence
	}
	if len(req.Attributes) > 0 {
		supplied["command"] = req.Attributes
	}
	inst, event, err := e.engine.ExecuteWithContext(tenant, binding.Entity, req.ID, binding.Command,
		runtime.Actor{ID: req.Principal.ID, Kind: req.Principal.Kind}, supplied)
	if err != nil {
		return Result{}, err
	}
	return Result{Binding: binding, Approval: req.Approval, State: inst.State, Event: event}, nil
}

func (e *Executor) binding(workspaceID, command string) (CommandBinding, bool) {
	for _, binding := range e.bindings {
		if binding.WorkspaceID == workspaceID && binding.Command == command {
			return binding, true
		}
	}
	return CommandBinding{}, false
}
