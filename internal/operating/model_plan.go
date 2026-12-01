package operating

import (
	"fmt"
	"sort"
	"strings"
)

// ModelBlueprint is the subset of a compiled enterprise model that the
// operating layer needs in order to derive capability needs and an activity
// graph. The model compiler and the PostgreSQL adapter share it without making
// the operating package depend on the kernel package.
type ModelBlueprint struct {
	Goals          []ModelGoal          `json:"goals,omitempty"`
	Activities     []ModelActivity      `json:"activities,omitempty"`
	Orchestrations []ModelOrchestration `json:"orchestrations,omitempty"`
	Guardrails     []ModelGuardrail     `json:"guardrails,omitempty"`
	PolicyRefs     []string             `json:"policy_refs,omitempty"`
}

// ModelGuardrail is an EOM performance constraint promoted into the plan.
type ModelGuardrail struct {
	Name   string  `json:"name"`
	Metric string  `json:"metric"`
	Min    float64 `json:"min,omitempty"`
	Max    float64 `json:"max,omitempty"`
	Unit   string  `json:"unit,omitempty"`
}

type ModelGoal struct {
	ID         string `json:"id"`
	Metric     string `json:"metric,omitempty"`
	Capability string `json:"capability,omitempty"`
	Owner      string `json:"owner,omitempty"`
}

type ModelActivity struct {
	ID         string      `json:"id"`
	Name       string      `json:"name,omitempty"`
	Goal       string      `json:"goal,omitempty"`
	Capability string      `json:"capability,omitempty"`
	DependsOn  []string    `json:"depends_on,omitempty"`
	Condition  string      `json:"condition,omitempty"`
	Priority   int         `json:"priority,omitempty"`
	Tasks      []ModelTask `json:"tasks,omitempty"`
}

type ModelTask struct {
	ID         string   `json:"id"`
	Name       string   `json:"name,omitempty"`
	Capability string   `json:"capability"`
	DependsOn  []string `json:"depends_on,omitempty"`
	Condition  string   `json:"condition,omitempty"`
}

type ModelOrchestration struct {
	ID         string   `json:"id"`
	Goal       string   `json:"goal,omitempty"`
	Mode       string   `json:"mode,omitempty"`
	Activities []string `json:"activities"`
}

// DeriveCapabilityNeeds walks the goal, activity and orchestration graph of a
// compiled model and turns it into capability needs. A capability that a task
// depends on becomes an explicit dependency; activity dependencies propagate
// to every task in the dependent activity. This is why an objective no longer
// needs a hand-written "needs" list when an active model is present.
func DeriveCapabilityNeeds(obj Objective, blueprint *ModelBlueprint) ([]CapabilityNeed, error) {
	if strings.TrimSpace(obj.Metric) == "" && strings.TrimSpace(obj.ID) == "" {
		return nil, fmt.Errorf("%w: objective id or metric is required", ErrObjectiveInvalid)
	}
	if blueprint == nil {
		return nil, fmt.Errorf("%w: model blueprint is required", ErrObjectiveInvalid)
	}
	goal := ModelGoal{}
	for _, candidate := range blueprint.Goals {
		if (obj.ID != "" && candidate.ID == obj.ID) || (obj.Metric != "" && candidate.Metric == obj.Metric) {
			goal = candidate
			break
		}
	}
	activityByID := map[string]ModelActivity{}
	for _, activity := range blueprint.Activities {
		activityByID[activity.ID] = activity
	}
	selectedActivities := []ModelActivity{}
	if goal.ID != "" {
		for _, activity := range blueprint.Activities {
			if activity.Goal == goal.ID {
				selectedActivities = append(selectedActivities, activity)
			}
		}
	}
	if len(selectedActivities) == 0 {
		for _, orchestration := range blueprint.Orchestrations {
			if goal.ID != "" && orchestration.Goal != goal.ID {
				continue
			}
			for _, activityID := range orchestration.Activities {
				if activity, ok := activityByID[activityID]; ok {
					selectedActivities = append(selectedActivities, activity)
				}
			}
		}
	}
	needs := map[string]CapabilityNeed{}
	add := func(capability string, priority int, owner string) {
		capability = strings.TrimSpace(capability)
		if capability == "" {
			return
		}
		need := needs[capability]
		if need.Capability == "" {
			need = CapabilityNeed{Capability: capability, Owner: owner}
		}
		if priority > need.Priority {
			need.Priority = priority
		}
		if need.Owner == "" {
			need.Owner = owner
		}
		needs[capability] = need
	}
	addDependency := func(capability, dependency string) {
		capability = strings.TrimSpace(capability)
		dependency = strings.TrimSpace(dependency)
		if capability == "" || dependency == "" || capability == dependency {
			return
		}
		need := needs[capability]
		if need.Capability == "" {
			need.Capability = capability
		}
		for _, existing := range need.DependsOn {
			if existing == dependency {
				return
			}
		}
		need.DependsOn = append(need.DependsOn, dependency)
		needs[capability] = need
	}
	if goal.Capability != "" {
		add(goal.Capability, 1, goal.Owner)
	}
	if len(selectedActivities) == 0 {
		if len(needs) == 0 {
			return nil, fmt.Errorf("%w: no goal or activity matches objective %s", ErrObjectiveInvalid, obj.ID)
		}
	}
	for _, activity := range selectedActivities {
		add(activity.Capability, 1, "")
		taskCapabilities := map[string]string{}
		for _, task := range activity.Tasks {
			add(task.Capability, 1, "")
			taskCapabilities[task.ID] = task.Capability
		}
		for _, task := range activity.Tasks {
			for _, dependencyTask := range task.DependsOn {
				if dependencyCapability, ok := taskCapabilities[dependencyTask]; ok {
					addDependency(task.Capability, dependencyCapability)
				}
			}
		}
		for _, dependencyActivity := range activity.DependsOn {
			prerequisite, ok := activityByID[dependencyActivity]
			if !ok {
				return nil, fmt.Errorf("%w: activity %s depends on unknown activity %s", ErrObjectiveInvalid, activity.ID, dependencyActivity)
			}
			prerequisiteCapabilities := []string{}
			for _, task := range prerequisite.Tasks {
				if task.Capability != "" {
					prerequisiteCapabilities = append(prerequisiteCapabilities, task.Capability)
				}
			}
			if len(prerequisiteCapabilities) == 0 && prerequisite.Capability != "" {
				prerequisiteCapabilities = append(prerequisiteCapabilities, prerequisite.Capability)
			}
			for _, task := range activity.Tasks {
				for _, prerequisiteCapability := range prerequisiteCapabilities {
					addDependency(task.Capability, prerequisiteCapability)
				}
			}
		}
	}
	out := make([]CapabilityNeed, 0, len(needs))
	for _, need := range needs {
		sort.Strings(need.DependsOn)
		out = append(out, need)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].Capability < out[j].Capability
	})
	return out, nil
}
