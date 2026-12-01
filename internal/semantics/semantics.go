// Package semantics is the reference interpreter for the executable subset of
// the EOI model. It is deliberately independent of the in-memory runtime and
// the PostgreSQL adapter: both production runtimes must agree with this
// interpreter for commands, transitions, rules and audit events.
package semantics

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"eoi/internal/erlref"
	"eoi/internal/kernel"
)

var (
	ErrNotFound   = errors.New("semantics: not found")
	ErrTransition = errors.New("semantics: invalid transition")
	ErrValidation = errors.New("semantics: validation failed")
	ErrRule       = errors.New("semantics: rule rejected")
	ErrContract   = errors.New("semantics: event contract violated")
)

// Actor is the minimal principal shape needed by the deterministic semantics.
// Authorization happens before execution; the interpreter only records and
// evaluates the actor facts that a model rule may reference.
type Actor struct {
	ID   string
	Kind string
}

type Instance struct {
	TenantID     string
	TypeName     string
	ID           string
	ModelVersion string
	State        string
	Attributes   map[string]any
}

// Step is one deterministic observation in a trace. It intentionally excludes
// wall-clock time so two implementations can be compared exactly.
type Step struct {
	Op       string
	Entity   string
	ID       string
	Command  string
	From     string
	To       string
	State    string
	Error    string
	Sequence int
}

// Machine is a pure, single-goroutine reference interpreter. It has no
// database, no clock-dependent behavior and no hidden global state.
type Machine struct {
	mu        sync.RWMutex
	pkg       kernel.Package
	instances map[string]*Instance
	steps     []Step
}

func New(pkg kernel.Package) *Machine {
	return &Machine{pkg: pkg, instances: map[string]*Instance{}}
}

func (m *Machine) Package() kernel.Package { return m.pkg }

func (m *Machine) Create(tenantID, typeName, id string, attrs map[string]any) (*Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	entity, ok := m.pkg.Entity(typeName)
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
	if _, exists := m.instances[key]; exists {
		return nil, fmt.Errorf("%w: instance %s/%s already exists", ErrValidation, typeName, id)
	}
	inst := &Instance{
		TenantID: tenantID, TypeName: typeName, ID: id,
		ModelVersion: m.pkg.Version, State: entity.Initial,
		Attributes: cloneMap(attrs),
	}
	m.instances[key] = inst
	m.steps = append(m.steps, Step{
		Op: "create", Entity: typeName, ID: id, State: inst.State, Sequence: len(m.steps) + 1,
	})
	return cloneInstance(inst), nil
}

func (m *Machine) Execute(tenantID, typeName, id, command string, actor Actor, supplied map[string]any) (*Instance, Step, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := instanceKey(tenantID, typeName, id)
	inst, ok := m.instances[key]
	if !ok {
		return nil, Step{}, fmt.Errorf("%w: instance %s/%s", ErrNotFound, typeName, id)
	}
	cmd, ok := m.pkg.Command(typeName, command)
	if !ok {
		return nil, Step{}, fmt.Errorf("%w: command %s on %s", ErrTransition, command, typeName)
	}
	allowed := false
	for _, state := range cmd.From {
		if inst.State == state {
			allowed = true
			break
		}
	}
	if !allowed {
		step := Step{
			Op: "execute", Entity: typeName, ID: id, Command: command,
			From: inst.State, State: inst.State, Error: "invalid transition", Sequence: len(m.steps) + 1,
		}
		m.steps = append(m.steps, step)
		return nil, step, fmt.Errorf("%w: %s cannot run from %s", ErrTransition, command, inst.State)
	}

	ctx := ruleContext(inst, cmd, actor, supplied)
	if err := evaluateRules(m.pkg, typeName, command, ctx); err != nil {
		step := Step{
			Op: "execute", Entity: typeName, ID: id, Command: command,
			From: inst.State, State: inst.State, Error: err.Error(), Sequence: len(m.steps) + 1,
		}
		m.steps = append(m.steps, step)
		return nil, step, fmt.Errorf("%w: %w", ErrRule, err)
	}
	if err := m.pkg.ValidateEventContract(typeName, command, eventFields(inst, supplied), evidenceProvided(supplied)); err != nil {
		step := Step{
			Op: "execute", Entity: typeName, ID: id, Command: command,
			From: inst.State, State: inst.State, Error: err.Error(), Sequence: len(m.steps) + 1,
		}
		m.steps = append(m.steps, step)
		return nil, step, fmt.Errorf("%w: %w", ErrContract, err)
	}

	from := inst.State
	inst.State = cmd.To
	step := Step{
		Op: "execute", Entity: typeName, ID: id, Command: command,
		From: from, To: cmd.To, State: inst.State, Sequence: len(m.steps) + 1,
	}
	m.steps = append(m.steps, step)
	return cloneInstance(inst), step, nil
}

func (m *Machine) Get(tenantID, typeName, id string) (*Instance, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	inst, ok := m.instances[instanceKey(tenantID, typeName, id)]
	if !ok {
		return nil, fmt.Errorf("%w: instance %s/%s", ErrNotFound, typeName, id)
	}
	return cloneInstance(inst), nil
}

func (m *Machine) Steps() []Step {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Step, len(m.steps))
	copy(out, m.steps)
	return out
}

func validateAttributes(entity kernel.Entity, attrs map[string]any) error {
	declared := map[string]kernel.Attribute{}
	for _, attr := range entity.Attributes {
		declared[attr.Name] = attr
	}
	for name := range attrs {
		if _, ok := declared[name]; !ok {
			return fmt.Errorf("%w: unknown attribute %s on %s", ErrValidation, name, entity.Name)
		}
	}
	for _, attr := range entity.Attributes {
		value, ok := attrs[attr.Name]
		if attr.Required && (!ok || value == nil || value == "") {
			return fmt.Errorf("%w: attribute %s is required on %s", ErrValidation, attr.Name, entity.Name)
		}
	}
	return nil
}

func ruleContext(inst *Instance, cmd kernel.Command, actor Actor, supplied map[string]any) map[string]any {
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

func eventFields(inst *Instance, supplied map[string]any) map[string]any {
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

func evidenceProvided(supplied map[string]any) bool {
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

type ruleViolation struct {
	id, entity, command, message string
}

func (v *ruleViolation) Error() string {
	message := v.message
	if message == "" {
		message = "model rule rejected the operation"
	}
	return fmt.Sprintf("rule %s: %s", v.id, message)
}

// evaluateRules is the reference rule evaluator. It deliberately uses
// erlref rather than kernel.EvaluateRuntimeRules so a bug in the production
// ERL evaluator cannot hide itself by being shared with the oracle.
func evaluateRules(pkg kernel.Package, entity, command string, ctx map[string]any) error {
	if e, ok := pkg.Entity(entity); ok {
		for i, constraint := range e.Constraints {
			pass, err := erlref.Eval(constraint, ctx)
			if err != nil {
				return &ruleViolation{id: fmt.Sprintf("%s.constraint[%d]", entity, i), entity: entity, command: command, message: err.Error()}
			}
			if !pass {
				return &ruleViolation{id: fmt.Sprintf("%s.constraint[%d]", entity, i), entity: entity, command: command, message: constraint}
			}
		}
	}
	if cmd, ok := pkg.Command(entity, command); ok {
		for i, pre := range cmd.Preconditions {
			pass, err := erlref.Eval(pre, ctx)
			if err != nil {
				return &ruleViolation{id: fmt.Sprintf("%s.precondition[%d]", command, i), entity: entity, command: command, message: err.Error()}
			}
			if !pass {
				return &ruleViolation{id: fmt.Sprintf("%s.precondition[%d]", command, i), entity: entity, command: command, message: pre}
			}
		}
	}
	rules := make([]kernel.Rule, 0, len(pkg.Rules))
	for _, rule := range pkg.Rules {
		if rule.Entity != "" && rule.Entity != entity {
			continue
		}
		if rule.Command != "" && rule.Command != command {
			continue
		}
		rules = append(rules, rule)
	}
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].Priority > rules[j].Priority })
	for _, rule := range rules {
		effect := strings.TrimSpace(rule.Effect)
		if effect == "" {
			effect = "deny"
		}
		pass, err := erlref.Eval(rule.Expression, ctx)
		if err != nil {
			return &ruleViolation{id: rule.ID, entity: entity, command: command, message: err.Error()}
		}
		violated := false
		switch effect {
		case "deny":
			violated = pass
		case "allow", "require":
			violated = !pass
		default:
			violated = true
		}
		if violated {
			message := rule.Message
			if message == "" {
				message = rule.Expression
			}
			return &ruleViolation{id: rule.ID, entity: entity, command: command, message: message}
		}
	}
	return nil
}

func instanceKey(tenantID, typeName, id string) string {
	return tenantID + "\x00" + typeName + "\x00" + id
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneInstance(in *Instance) *Instance {
	out := *in
	out.Attributes = cloneMap(in.Attributes)
	return &out
}
