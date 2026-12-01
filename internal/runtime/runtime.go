package runtime

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrTransition = errors.New("invalid transition")
	ErrValidation = errors.New("validation failed")
	ErrRule       = errors.New("rule rejected")
	ErrContract   = errors.New("event contract violated")
)

type Actor struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type Instance struct {
	TenantID     string         `json:"tenant_id"`
	TypeName     string         `json:"type_name"`
	ID           string         `json:"id"`
	ModelVersion string         `json:"model_version"`
	State        string         `json:"state"`
	Attributes   map[string]any `json:"attributes"`
}

type Event struct {
	TenantID   string    `json:"tenant_id"`
	TypeName   string    `json:"type_name"`
	InstanceID string    `json:"instance_id"`
	Command    string    `json:"command"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	ActorID    string    `json:"actor_id"`
	ActorKind  string    `json:"actor_kind"`
	At         time.Time `json:"at"`
}

type Engine struct {
	mu        sync.RWMutex
	packages  map[string]map[string]*model.Compiled
	active    map[string]string
	instances map[string]*Instance
	events    []Event
}

func NewEngine() *Engine {
	return &Engine{
		packages:  map[string]map[string]*model.Compiled{},
		active:    map[string]string{},
		instances: map[string]*Instance{},
	}
}

func (e *Engine) Load(tenantID string, c *model.Compiled) error {
	if tenantID == "" || c == nil {
		return fmt.Errorf("%w: tenant and package are required", ErrValidation)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.packages[tenantID] == nil {
		e.packages[tenantID] = map[string]*model.Compiled{}
	}
	if old, ok := e.packages[tenantID][c.Package.Version]; ok && old.Digest != c.Digest {
		return fmt.Errorf("%w: model version %s already pinned with a different digest", ErrValidation, c.Package.Version)
	}
	e.packages[tenantID][c.Package.Version] = c
	e.active[tenantID] = c.Package.Version
	return nil
}

func (e *Engine) Create(tenantID, typeName, id string, attrs map[string]any) (*Instance, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c, err := e.activePackageLocked(tenantID)
	if err != nil {
		return nil, err
	}
	entity, ok := c.Package.Entity(typeName)
	if !ok {
		return nil, fmt.Errorf("%w: entity %s", ErrNotFound, typeName)
	}
	if id == "" {
		return nil, fmt.Errorf("%w: instance id is required", ErrValidation)
	}
	if err := validateAttributes(entity, attrs); err != nil {
		return nil, err
	}
	key := instanceKey(tenantID, typeName, id)
	if _, exists := e.instances[key]; exists {
		return nil, fmt.Errorf("%w: instance %s/%s already exists", ErrValidation, typeName, id)
	}
	inst := &Instance{
		TenantID:     tenantID,
		TypeName:     typeName,
		ID:           id,
		ModelVersion: c.Package.Version,
		State:        entity.Initial,
		Attributes:   cloneMap(attrs),
	}
	e.instances[key] = inst
	return cloneInstance(inst), nil
}

func (e *Engine) Execute(tenantID, typeName, id, command string, actor Actor) (*Instance, Event, error) {
	return e.ExecuteWithContext(tenantID, typeName, id, command, actor, nil)
}

// ExecuteWithContext is the deterministic execution path used by callers that
// already have an authorization context (grant, risk, actor roles, tenant
// attributes). The context is merged over the interpreter's canonical roots so
// model rules see one stable shape across runtimes.
func (e *Engine) ExecuteWithContext(tenantID, typeName, id, command string, actor Actor, supplied map[string]any) (*Instance, Event, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := instanceKey(tenantID, typeName, id)
	inst, ok := e.instances[key]
	if !ok {
		return nil, Event{}, fmt.Errorf("%w: instance %s/%s", ErrNotFound, typeName, id)
	}
	c, ok := e.packages[tenantID][inst.ModelVersion]
	if !ok {
		return nil, Event{}, fmt.Errorf("%w: pinned model version %s", ErrNotFound, inst.ModelVersion)
	}
	cmd, ok := c.Package.Command(typeName, command)
	if !ok {
		return nil, Event{}, fmt.Errorf("%w: command %s on %s", ErrTransition, command, typeName)
	}
	allowed := false
	for _, s := range cmd.From {
		if inst.State == s {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, Event{}, fmt.Errorf("%w: %s cannot run from %s", ErrTransition, command, inst.State)
	}
	ruleCtx := runtimeRuleContext(inst, cmd, actor, supplied)
	if err := c.Package.EvaluateRuntimeRules(typeName, command, ruleCtx); err != nil {
		return nil, Event{}, fmt.Errorf("%w: %w", ErrRule, err)
	}
	if err := c.Package.ValidateEventContract(typeName, command, runtimeEventFields(inst, supplied), runtimeEvidenceProvided(supplied)); err != nil {
		return nil, Event{}, fmt.Errorf("%w: %w", ErrContract, err)
	}
	from := inst.State
	inst.State = cmd.To
	ev := Event{
		TenantID: tenantID, TypeName: typeName, InstanceID: id,
		Command: command, From: from, To: cmd.To,
		ActorID: actor.ID, ActorKind: actor.Kind, At: time.Now().UTC(),
	}
	e.events = append(e.events, ev)
	return cloneInstance(inst), ev, nil
}

func runtimeRuleContext(inst *Instance, cmd kernel.Command, actor Actor, supplied map[string]any) map[string]any {
	self := cloneMap(inst.Attributes)
	self["state"] = inst.State
	ctx := map[string]any{
		"self":    self,
		"command": map[string]any{"name": cmd.Name, "from": inst.State, "to": cmd.To, "risk": cmd.Risk},
		"actor":   map[string]any{"id": actor.ID, "kind": actor.Kind},
		"tenant":  map[string]any{"id": inst.TenantID},
		"now":     time.Now().UTC().Format(time.RFC3339),
		"risk":    cmd.Risk,
	}
	for key, value := range supplied {
		if key == "self" {
			if extra, ok := value.(map[string]any); ok {
				for k, v := range extra {
					self[k] = v
				}
				continue
			}
		}
		ctx[key] = value
	}
	return ctx
}

func runtimeEventFields(inst *Instance, supplied map[string]any) map[string]any {
	fields := cloneMap(inst.Attributes)
	if extra, ok := supplied["self"].(map[string]any); ok {
		for key, value := range extra {
			fields[key] = value
		}
	}
	if command, ok := supplied["command"].(map[string]any); ok {
		for key, value := range command {
			fields[key] = value
		}
	}
	return fields
}

func runtimeEvidenceProvided(supplied map[string]any) bool {
	if evidencePresent(supplied["evidence"]) {
		return true
	}
	if command, ok := supplied["command"].(map[string]any); ok {
		return evidencePresent(command["evidence"])
	}
	return false
}

func evidencePresent(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case []string:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	default:
		return true
	}
}

func (e *Engine) Get(tenantID, typeName, id string) (*Instance, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	inst, ok := e.instances[instanceKey(tenantID, typeName, id)]
	if !ok {
		return nil, fmt.Errorf("%w: instance %s/%s", ErrNotFound, typeName, id)
	}
	return cloneInstance(inst), nil
}

func (e *Engine) Version(tenantID, typeName string) (string, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	version, ok := e.active[tenantID]
	if !ok {
		return "", false
	}
	c, ok := e.packages[tenantID][version]
	if !ok {
		return "", false
	}
	_, ok = c.Package.Entity(typeName)
	return version, ok
}

func (e *Engine) Events() []Event {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Event, len(e.events))
	copy(out, e.events)
	return out
}

func (e *Engine) Compiled(tenantID string) (*model.Compiled, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.activePackageLocked(tenantID)
}

func (e *Engine) activePackageLocked(tenantID string) (*model.Compiled, error) {
	version, ok := e.active[tenantID]
	if !ok {
		return nil, fmt.Errorf("%w: tenant %s has no active model", ErrNotFound, tenantID)
	}
	c, ok := e.packages[tenantID][version]
	if !ok {
		return nil, fmt.Errorf("%w: active model %s", ErrNotFound, version)
	}
	return c, nil
}

func ValidateAttributes(entity kernel.Entity, attrs map[string]any) error {
	return validateAttributes(entity, attrs)
}

func validateAttributes(entity kernel.Entity, attrs map[string]any) error {
	declared := map[string]kernel.Attribute{}
	for _, a := range entity.Attributes {
		declared[a.Name] = a
	}
	for name := range attrs {
		if _, ok := declared[name]; !ok {
			return fmt.Errorf("%w: unknown attribute %s on %s", ErrValidation, name, entity.Name)
		}
	}
	for _, a := range entity.Attributes {
		v, ok := attrs[a.Name]
		if a.Required && (!ok || v == nil || v == "") {
			return fmt.Errorf("%w: attribute %s is required on %s", ErrValidation, a.Name, entity.Name)
		}
	}
	return nil
}

func instanceKey(tenantID, typeName, id string) string {
	return tenantID + "\x00" + typeName + "\x00" + id
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneInstance(in *Instance) *Instance {
	out := *in
	out.Attributes = cloneMap(in.Attributes)
	return &out
}
