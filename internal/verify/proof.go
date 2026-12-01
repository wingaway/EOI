package verify

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"eoi/internal/erl"
	"eoi/internal/erlref"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/runtime"
	"eoi/internal/semantics"
)

// InvariantStatus is deliberately explicit. A proof tool must distinguish
// "checked and passed" from "not checked" instead of treating silence as proof.
type InvariantStatus string

const (
	Passed    InvariantStatus = "pass"
	Failed    InvariantStatus = "fail"
	Warned    InvariantStatus = "warn"
	Unchecked InvariantStatus = "unchecked"
	Waived    InvariantStatus = "waived"
)

type InvariantSpec struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Severity Severity `json:"severity"`
}

var catalog = []InvariantSpec{
	{ID: "I1.compile", Title: "package compiles to a deterministic digest", Severity: Error},
	{ID: "I2.authority", Title: "every command declares permission and capability", Severity: Error},
	{ID: "I3.event-contract", Title: "every command produces a declared event", Severity: Warning},
	{ID: "I4.projection", Title: "every entity and action has a model projection", Severity: Warning},
	{ID: "I5.goal-accountability", Title: "every goal has a named human owner and metric", Severity: Error},
	{ID: "I6.expression-differential", Title: "reference and production ERL agree on the corpus", Severity: Error},
	{ID: "I7.script-determinism", Title: "a model script produces the same trace twice", Severity: Error},
	{ID: "I8.trace-equivalence", Title: "reference interpreter and production runtime agree on a script", Severity: Error},
}

// Catalog returns the invariant catalog in stable order.
func Catalog() []InvariantSpec {
	out := make([]InvariantSpec, len(catalog))
	copy(out, catalog)
	return out
}

type InvariantResult struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Severity Severity        `json:"severity"`
	Status   InvariantStatus `json:"status"`
	Message  string          `json:"message,omitempty"`
}

type Script struct {
	Description string `json:"description,omitempty"`
	Steps       []Step `json:"steps"`
}

type Step struct {
	Op         string         `json:"op"`
	Tenant     string         `json:"tenant,omitempty"`
	Entity     string         `json:"entity"`
	ID         string         `json:"id,omitempty"`
	Command    string         `json:"command,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
	Actor      *Actor         `json:"actor,omitempty"`
	Supplied   map[string]any `json:"supplied,omitempty"`
	Expect     *Expectation   `json:"expect,omitempty"`
}

type Actor struct {
	ID   string `json:"id,omitempty"`
	Kind string `json:"kind,omitempty"`
}

type Expectation struct {
	State   string `json:"state,omitempty"`
	Error   string `json:"error,omitempty"`
	Success *bool  `json:"success,omitempty"`
}

type Witness struct {
	Step      int    `json:"step"`
	Op        string `json:"op"`
	Entity    string `json:"entity"`
	ID        string `json:"id"`
	Command   string `json:"command,omitempty"`
	Reference string `json:"reference"`
	Runtime   string `json:"runtime"`
	State     string `json:"state,omitempty"`
	Expected  string `json:"expected,omitempty"`
	Match     bool   `json:"match"`
	Detail    string `json:"detail,omitempty"`
}

type ProofReport struct {
	PackageID  string            `json:"package_id"`
	Version    string            `json:"version"`
	Digest     string            `json:"digest,omitempty"`
	Strict     bool              `json:"strict"`
	OK         bool              `json:"ok"`
	Invariants []InvariantResult `json:"invariants"`
	Witnesses  []Witness         `json:"witnesses,omitempty"`
	Findings   []Finding         `json:"findings,omitempty"`
}

// AddFinding appends a finding produced outside the invariant catalog (for
// example an evolution check) and keeps OK conservative.
func (r *ProofReport) AddFinding(code string, severity Severity, message string) {
	r.Findings = append(r.Findings, Finding{Code: code, Severity: severity, Message: message})
	if severity == Error {
		r.OK = false
	}
}

// Prove compiles a package, evaluates the invariant catalog, executes an
// optional model script against the reference interpreter and the production
// in-memory runtime, and returns both the invariants and a step-level witness.
func Prove(pkg kernel.Package, script *Script, strict bool, waived []string) ProofReport {
	report := ProofReport{PackageID: pkg.ID, Version: pkg.Version, Strict: strict}
	static := Check(pkg)
	report.Findings = static.Findings
	report.Digest = static.Digest

	execution, execErr := runScript(pkg, script)
	report.Witnesses = execution.Witnesses
	hasScript := script != nil && len(script.Steps) > 0

	waiveSet := map[string]bool{}
	for _, id := range waived {
		waiveSet[strings.TrimSpace(id)] = true
	}

	for _, spec := range catalog {
		result := InvariantResult{ID: spec.ID, Title: spec.Title, Severity: spec.Severity}
		switch spec.ID {
		case "I1.compile":
			result.Status, result.Message = staticStatus(static, "compile.failed")
		case "I2.authority":
			result.Status, result.Message = staticStatus(static, "command.permission_missing", "command.capability_missing")
		case "I3.event-contract":
			result.Status, result.Message = staticStatus(static, "command.event_missing")
		case "I4.projection":
			result.Status, result.Message = staticStatus(static,
				"entity.workspace_missing", "workspace.sections_missing",
				"workspace.action_permission_missing", "workspace.action_permission_mismatch")
		case "I5.goal-accountability":
			result.Status, result.Message = staticStatus(static, "goal.owner_missing", "goal.metric_missing", "goal.metric_unknown")
		case "I6.expression-differential":
			result.Status, result.Message = expressionDifferential()
		case "I7.script-determinism":
			if !hasScript {
				result.Status, result.Message = Unchecked, "no model script supplied"
			} else if execution.Deterministic {
				result.Status, result.Message = Passed, fmt.Sprintf("%d steps reproduced identically", len(execution.Witnesses))
			} else {
				result.Status, result.Message = Failed, "reference interpreter produced a different trace on the second run"
			}
		case "I8.trace-equivalence":
			if !hasScript {
				result.Status, result.Message = Unchecked, "no model script supplied"
			} else if execErr != nil {
				result.Status, result.Message = Failed, execErr.Error()
			} else if execution.Mismatches == 0 {
				result.Status, result.Message = Passed, fmt.Sprintf("%d steps agree", len(execution.Witnesses))
			} else {
				result.Status, result.Message = Failed, fmt.Sprintf("%d step(s) diverge", execution.Mismatches)
			}
		default:
			result.Status, result.Message = Unchecked, "invariant not implemented"
		}
		if result.Status == Failed && spec.Severity == Warning {
			result.Status = Warned
		}
		if waiveSet[spec.ID] {
			result.Status = Waived
			result.Message = strings.TrimSpace(result.Message + " (waived)")
		}
		report.Invariants = append(report.Invariants, result)
	}
	report.OK = proofOK(report.Invariants, strict)
	return report
}

// ProveFile loads and proves a package file.
func ProveFile(path string, script *Script, strict bool, waived []string) (ProofReport, error) {
	compiled, err := model.Load(path)
	if err != nil {
		return ProofReport{PackageID: path, Strict: strict, Findings: []Finding{{
			Code: "load.failed", Severity: Error, Message: err.Error(),
		}}}, err
	}
	return Prove(compiled.Package, script, strict, waived), nil
}

// LoadScript reads a model script from disk.
func LoadScript(path string) (*Script, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var script Script
	if err := json.Unmarshal(raw, &script); err != nil {
		return nil, fmt.Errorf("script %s: %w", path, err)
	}
	for i, step := range script.Steps {
		switch step.Op {
		case "create", "execute", "get":
		default:
			return nil, fmt.Errorf("script step %d: unknown op %q (want create, execute or get)", i+1, step.Op)
		}
		if step.Entity == "" {
			return nil, fmt.Errorf("script step %d: entity is required", i+1)
		}
		if step.Op != "create" && step.ID == "" {
			return nil, fmt.Errorf("script step %d: id is required for %s", i+1, step.Op)
		}
		if step.Op == "execute" && step.Command == "" {
			return nil, fmt.Errorf("script step %d: command is required for execute", i+1)
		}
	}
	return &script, nil
}

func staticStatus(report Report, codes ...string) (InvariantStatus, string) {
	wanted := map[string]bool{}
	for _, code := range codes {
		wanted[code] = true
	}
	var messages []string
	found := false
	for _, finding := range report.Findings {
		if !wanted[finding.Code] {
			continue
		}
		found = true
		messages = append(messages, finding.Message)
	}
	if !found {
		return Passed, ""
	}
	return Failed, strings.Join(messages, "; ")
}

func proofOK(results []InvariantResult, strict bool) bool {
	for _, result := range results {
		if result.Status == Waived || result.Status == Passed {
			continue
		}
		if result.Status == Failed && result.Severity == Error {
			return false
		}
		if strict {
			return false
		}
	}
	return true
}

type executionResult struct {
	Witnesses     []Witness
	Mismatches    int
	Deterministic bool
}

func runScript(pkg kernel.Package, script *Script) (executionResult, error) {
	out := executionResult{Deterministic: true}
	if script == nil || len(script.Steps) == 0 {
		return out, nil
	}
	compiled, err := model.Compile(pkg)
	if err != nil {
		return out, fmt.Errorf("compile: %w", err)
	}
	ref := semantics.New(compiled.Package)
	live := runtime.NewEngine()
	if err := live.Load("proof", compiled); err != nil {
		return out, fmt.Errorf("load runtime: %w", err)
	}
	for i, step := range script.Steps {
		tenant := step.Tenant
		if tenant == "" {
			tenant = "proof"
		}
		if tenant != "proof" && live != nil {
			if err := live.Load(tenant, compiled); err != nil {
				return out, fmt.Errorf("load runtime tenant %s: %w", tenant, err)
			}
		}
		refResult := performReference(ref, tenant, step)
		liveResult := performRuntime(live, tenant, step)
		witness := Witness{
			Step: i + 1, Op: step.Op, Entity: step.Entity, ID: step.ID, Command: step.Command,
			Reference: refResult.outcome, Runtime: liveResult.outcome, State: refResult.state,
			Match: refResult.outcome == liveResult.outcome && refResult.state == liveResult.state,
		}
		if !witness.Match {
			witness.Detail = fmt.Sprintf("reference=%s/%s runtime=%s/%s", refResult.outcome, refResult.state, liveResult.outcome, liveResult.state)
			out.Mismatches++
		}
		if step.Expect != nil {
			expected, detail := checkExpectation(step.Expect, refResult)
			witness.Expected = expected
			if detail != "" {
				witness.Match = false
				witness.Detail = strings.TrimSpace(witness.Detail + " " + detail)
				out.Mismatches++
			}
		}
		out.Witnesses = append(out.Witnesses, witness)
	}

	// Rerun the reference interpreter from scratch. The interpreter has no wall
	// clock of its own, so an identical script must produce an identical trace
	// unless a package rule or the evaluator is nondeterministic.
	ref2 := semantics.New(compiled.Package)
	var first, second []string
	for _, witness := range out.Witnesses {
		first = append(first, witness.Reference+"/"+witness.State)
	}
	for _, step := range script.Steps {
		tenant := step.Tenant
		if tenant == "" {
			tenant = "proof"
		}
		result := performReference(ref2, tenant, step)
		second = append(second, result.outcome+"/"+result.state)
	}
	out.Deterministic = strings.Join(first, "|") == strings.Join(second, "|")
	return out, nil
}

type stepResult struct {
	outcome string
	state   string
	err     error
}

func performReference(m *semantics.Machine, tenant string, step Step) stepResult {
	switch step.Op {
	case "create":
		inst, err := m.Create(tenant, step.Entity, step.ID, step.Attributes)
		return stepResult{outcome: classifyReference(err), state: stateOfReference(inst, err), err: err}
	case "execute":
		inst, _, err := m.Execute(tenant, step.Entity, step.ID, step.Command, refActor(step.Actor), step.Supplied)
		return stepResult{outcome: classifyReference(err), state: stateOfReference(inst, err), err: err}
	case "get":
		inst, err := m.Get(tenant, step.Entity, step.ID)
		return stepResult{outcome: classifyReference(err), state: stateOfReference(inst, err), err: err}
	default:
		return stepResult{outcome: "bad_op"}
	}
}

func performRuntime(e *runtime.Engine, tenant string, step Step) stepResult {
	switch step.Op {
	case "create":
		inst, err := e.Create(tenant, step.Entity, step.ID, step.Attributes)
		return stepResult{outcome: classifyRuntime(err), state: stateOfRuntime(inst, err), err: err}
	case "execute":
		inst, _, err := e.ExecuteWithContext(tenant, step.Entity, step.ID, step.Command, runtime.Actor(refActor(step.Actor)), step.Supplied)
		return stepResult{outcome: classifyRuntime(err), state: stateOfRuntime(inst, err), err: err}
	case "get":
		inst, err := e.Get(tenant, step.Entity, step.ID)
		return stepResult{outcome: classifyRuntime(err), state: stateOfRuntime(inst, err), err: err}
	default:
		return stepResult{outcome: "bad_op"}
	}
}

func refActor(actor *Actor) semantics.Actor {
	if actor == nil {
		return semantics.Actor{ID: "proof", Kind: "human"}
	}
	id, kind := actor.ID, actor.Kind
	if id == "" {
		id = "proof"
	}
	if kind == "" {
		kind = "human"
	}
	return semantics.Actor{ID: id, Kind: kind}
}

func stateOfReference(inst *semantics.Instance, err error) string {
	if err != nil || inst == nil {
		return ""
	}
	return inst.State
}

func stateOfRuntime(inst *runtime.Instance, err error) string {
	if err != nil || inst == nil {
		return ""
	}
	return inst.State
}

func classifyReference(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, semantics.ErrNotFound):
		return "not_found"
	case errors.Is(err, semantics.ErrTransition):
		return "invalid_transition"
	case errors.Is(err, semantics.ErrValidation):
		return "validation"
	case errors.Is(err, semantics.ErrRule):
		return "rule"
	case errors.Is(err, semantics.ErrContract):
		return "contract"
	default:
		return "other"
	}
}

func classifyRuntime(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, runtime.ErrNotFound):
		return "not_found"
	case errors.Is(err, runtime.ErrTransition):
		return "invalid_transition"
	case errors.Is(err, runtime.ErrValidation):
		return "validation"
	case errors.Is(err, runtime.ErrRule):
		return "rule"
	case errors.Is(err, runtime.ErrContract):
		return "contract"
	default:
		return "other"
	}
}

func checkExpectation(expect *Expectation, result stepResult) (string, string) {
	parts := []string{}
	if expect.Success != nil {
		parts = append(parts, fmt.Sprintf("success=%v", *expect.Success))
	}
	if expect.Error != "" {
		parts = append(parts, "error="+expect.Error)
	}
	if expect.State != "" {
		parts = append(parts, "state="+expect.State)
	}
	expected := strings.Join(parts, " ")
	var failures []string
	if expect.Error != "" && result.outcome != expect.Error {
		failures = append(failures, fmt.Sprintf("expected error %s, got %s", expect.Error, result.outcome))
	}
	if expect.Error == "" && expect.Success != nil {
		success := result.outcome == "ok"
		if success != *expect.Success {
			failures = append(failures, fmt.Sprintf("expected success=%v, got %s", *expect.Success, result.outcome))
		}
	}
	if expect.State != "" && result.state != expect.State {
		failures = append(failures, fmt.Sprintf("expected state %s, got %s", expect.State, result.state))
	}
	return expected, strings.Join(failures, "; ")
}

func expressionDifferential() (InvariantStatus, string) {
	ctx := map[string]any{
		"now": "2026-12-01T00:00:00Z",
		"self": map[string]any{
			"amount": 10.0, "status": "open", "flag": true, "name": "Ada",
			"tags": []any{"x", "y"}, "optional": nil, "delta": -3.5,
		},
		"actor": map[string]any{"roles": []any{"manager"}},
	}
	expressions := []string{
		`self.amount > 0`,
		`self.amount >= 10 and self.status == 'open'`,
		`not self.flag`,
		`self.name in ['Ada', 'Bob']`,
		`actor.roles in ['manager', 'admin']`,
		`self.optional is null`,
		`len(self.name) > 2`,
		`contains(self.name, 'A')`,
		`has(self.tags, 'x')`,
		`round(self.amount / 3, 2) == 3.33`,
		`self.amount % 2 == 0`,
		`days_between('2026-11-01', '2026-12-01') == 30`,
	}
	var diverged []string
	for _, expr := range expressions {
		want, wantErr := erl.Eval(expr, ctx)
		got, gotErr := erlref.Eval(expr, ctx)
		if (wantErr != nil) != (gotErr != nil) || (wantErr == nil && want != got) {
			diverged = append(diverged, expr)
		}
	}
	if len(diverged) > 0 {
		return Failed, "ERL divergence: " + strings.Join(diverged, "; ")
	}
	return Passed, fmt.Sprintf("%d expressions agree", len(expressions))
}
