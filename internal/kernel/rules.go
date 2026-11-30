package kernel

import (
	"fmt"
	"sort"
	"strings"

	"eoi/internal/erl"
)

// RuleViolation is returned when a model rule rejects an execution. It is a
// typed error so the API can map it to a deterministic 4xx instead of treating
// it as an internal failure.
type RuleViolation struct {
	RuleID  string
	Entity  string
	Command string
	Message string
}

func (v *RuleViolation) Error() string {
	msg := v.Message
	if msg == "" {
		msg = "model rule rejected the operation"
	}
	return fmt.Sprintf("rule %s: %s", v.RuleID, msg)
}

// EventContractFor returns the contract that governs an entity/command pair.
// A contract scoped only by entity applies to every command on that entity.
func (p Package) EventContractFor(entity, command string) (EventContract, bool) {
	var best EventContract
	bestScore := -1
	for _, ev := range p.Events {
		if ev.Entity != "" && ev.Entity != entity {
			continue
		}
		if ev.Command != "" && ev.Command != command {
			continue
		}
		score := 0
		if ev.Entity != "" {
			score++
		}
		if ev.Command != "" {
			score++
		}
		if score > bestScore {
			best = ev
			bestScore = score
		}
	}
	return best, bestScore >= 0
}

// EvaluateRuntimeRules evaluates entity constraints, command preconditions,
// and package rules against a runtime context. Context roots are self,
// command, actor, grant, tenant, now and risk. Any malformed expression is a
// denial: rules are safety controls, not best-effort hints.
func (p Package) EvaluateRuntimeRules(entity, command string, ctx map[string]any) error {
	if e, ok := p.Entity(entity); ok {
		for i, constraint := range e.Constraints {
			ok, err := erl.Eval(constraint, ctx)
			if err != nil {
				return &RuleViolation{RuleID: fmt.Sprintf("%s.constraint[%d]", entity, i), Entity: entity, Command: command, Message: err.Error()}
			}
			if !ok {
				return &RuleViolation{RuleID: fmt.Sprintf("%s.constraint[%d]", entity, i), Entity: entity, Command: command, Message: constraint}
			}
		}
	}
	if cmd, ok := p.Command(entity, command); ok {
		for i, pre := range cmd.Preconditions {
			ok, err := erl.Eval(pre, ctx)
			if err != nil {
				return &RuleViolation{RuleID: fmt.Sprintf("%s.precondition[%d]", command, i), Entity: entity, Command: command, Message: err.Error()}
			}
			if !ok {
				return &RuleViolation{RuleID: fmt.Sprintf("%s.precondition[%d]", command, i), Entity: entity, Command: command, Message: pre}
			}
		}
	}
	rules := make([]Rule, 0, len(p.Rules))
	for _, r := range p.Rules {
		if r.Entity != "" && r.Entity != entity {
			continue
		}
		if r.Command != "" && r.Command != command {
			continue
		}
		rules = append(rules, r)
	}
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].Priority > rules[j].Priority })
	for _, r := range rules {
		effect := strings.TrimSpace(r.Effect)
		if effect == "" {
			effect = "deny"
		}
		ok, err := erl.Eval(r.Expression, ctx)
		if err != nil {
			return &RuleViolation{RuleID: r.ID, Entity: entity, Command: command, Message: err.Error()}
		}
		violated := false
		switch effect {
		case "deny":
			violated = ok
		case "allow", "require":
			violated = !ok
		default:
			violated = true
		}
		if violated {
			msg := r.Message
			if msg == "" {
				msg = r.Expression
			}
			return &RuleViolation{RuleID: r.ID, Entity: entity, Command: command, Message: msg}
		}
	}
	return nil
}
