package operating

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Objective is the operational layer's "why": a measurable target, optional
// guardrails and the capabilities the enterprise needs. It does not carry
// pre-built TaskSpecs; PlanFromObjective derives the activity graph.
type Objective struct {
	ID          string           `json:"id"`
	TenantID    string           `json:"tenant_id,omitempty"`
	Name        string           `json:"name"`
	Owner       string           `json:"owner"`
	Metric      string           `json:"metric"`
	Target      float64          `json:"target"`
	Direction   string           `json:"direction,omitempty"`
	Guardrails  []Guardrail      `json:"guardrails,omitempty"`
	PolicyRefs  []string         `json:"policy_refs,omitempty"`
	Needs       []CapabilityNeed `json:"needs"`
	MaxParallel int              `json:"max_parallel,omitempty"`
	Status      string           `json:"status,omitempty"`
	// OrchestrationMode carries the model's declared execution shape into the
	// runtime: serial, parallel or conditional. An empty value means parallel.
	OrchestrationMode string `json:"orchestration_mode,omitempty"`
	// EOMID/ModelVersion/Derivation record which enterprise model produced the
	// plan. An empty Derivation means the plan came from ad-hoc capability
	// needs rather than the EOM, and that difference is auditable.
	EOMID        string `json:"eom_id,omitempty"`
	ModelVersion string `json:"model_version,omitempty"`
	Derivation   string `json:"derivation,omitempty"`
}

type Guardrail struct {
	Name   string  `json:"name"`
	Metric string  `json:"metric"`
	Min    float64 `json:"min,omitempty"`
	Max    float64 `json:"max,omitempty"`
	Unit   string  `json:"unit,omitempty"`
}

type CapabilityNeed struct {
	Capability string   `json:"capability"`
	DependsOn  []string `json:"depends_on,omitempty"`
	Priority   int      `json:"priority,omitempty"`
	Risk       string   `json:"risk,omitempty"`
	Owner      string   `json:"owner,omitempty"`
	MinQuality int      `json:"min_quality,omitempty"`
}

// CapabilityOffer is the planner's view of an executable provider. It is
// deliberately small so both the in-memory planner and PostgreSQL-backed
// runtime can use the same selection logic.
type CapabilityOffer struct {
	Capability   string `json:"capability"`
	ProviderID   string `json:"provider_id"`
	ProviderKind string `json:"provider_kind"`
	Owner        string `json:"owner,omitempty"`
	Quality      int    `json:"quality,omitempty"`
	CostPerCall  int64  `json:"cost_per_call,omitempty"`
	Risk         string `json:"risk,omitempty"`
	Enabled      bool   `json:"enabled,omitempty"`
}

type Execution struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenant_id,omitempty"`
	TaskID       string     `json:"task_id"`
	ActivityID   string     `json:"activity_id,omitempty"`
	ProviderID   string     `json:"provider_id,omitempty"`
	ProviderKind string     `json:"provider_kind,omitempty"`
	Status       string     `json:"status"`
	RequestID    string     `json:"request_id,omitempty"`
	GrantID      string     `json:"grant_id,omitempty"`
	Outcome      string     `json:"outcome,omitempty"`
	StartedAt    time.Time  `json:"started_at,omitempty"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	Evidence     []Evidence `json:"evidence,omitempty"`
}

type Evidence struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	URI    string `json:"uri,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type GuardrailResult struct {
	Name   string  `json:"name"`
	Metric string  `json:"metric,omitempty"`
	Passed bool    `json:"passed"`
	Detail string  `json:"detail,omitempty"`
	Actual float64 `json:"actual,omitempty"`
}

type Attribution struct {
	TaskID     string `json:"task_id"`
	Capability string `json:"capability"`
	Detail     string `json:"detail,omitempty"`
}

var ErrObjectiveInvalid = errors.New("invalid objective")

// PlanFromObjective derives one activity and a task graph from an objective
// plus available providers. A task is "what to do"; execution is deliberately
// not stored on the task.
func (p *Planner) PlanFromObjective(obj Objective, offers []CapabilityOffer) (*Plan, error) {
	return p.PlanFromObjectiveWithBlueprint(obj, nil, offers)
}

// PlanFromObjectiveWithBlueprint derives the plan from the active model's
// goal/activity graph when one is supplied. With an explicit blueprint and no
// hand-written needs, capability needs are derived from the model itself.
func (p *Planner) PlanFromObjectiveWithBlueprint(obj Objective, blueprint *ModelBlueprint, offers []CapabilityOffer) (*Plan, error) {
	if strings.TrimSpace(obj.ID) == "" || strings.TrimSpace(obj.Name) == "" ||
		strings.TrimSpace(obj.Owner) == "" || strings.TrimSpace(obj.Metric) == "" {
		return nil, fmt.Errorf("%w: id, name, owner and metric are required", ErrObjectiveInvalid)
	}
	if len(obj.Needs) == 0 && blueprint != nil {
		derived, err := DeriveCapabilityNeeds(obj, blueprint)
		if err != nil {
			return nil, err
		}
		obj.Needs = derived
	}
	if blueprint != nil {
		obj.Guardrails = mergeGuardrails(obj.Guardrails, blueprint.Guardrails)
		if len(blueprint.PolicyRefs) > 0 {
			obj.PolicyRefs = uniqueStrings(blueprint.PolicyRefs)
		}
		if obj.OrchestrationMode == "" {
			obj.OrchestrationMode = blueprintMode(blueprint, obj.ID)
		}
	}
	if len(obj.Needs) == 0 {
		return nil, fmt.Errorf("%w: at least one capability need is required", ErrObjectiveInvalid)
	}
	if obj.Direction == "" {
		obj.Direction = "increase"
	}
	switch obj.Direction {
	case "increase", "decrease", "achieve":
	default:
		return nil, fmt.Errorf("%w: direction %s", ErrObjectiveInvalid, obj.Direction)
	}
	offerByCapability := map[string]CapabilityOffer{}
	for _, offer := range offers {
		if !offer.Enabled {
			continue
		}
		current, ok := offerByCapability[offer.Capability]
		if !ok || betterOffer(offer, current) {
			offerByCapability[offer.Capability] = offer
		}
	}

	needSet := map[string]CapabilityNeed{}
	for _, need := range obj.Needs {
		if strings.TrimSpace(need.Capability) == "" {
			return nil, fmt.Errorf("%w: capability need is empty", ErrObjectiveInvalid)
		}
		if _, exists := needSet[need.Capability]; exists {
			return nil, fmt.Errorf("%w: duplicate capability need %s", ErrObjectiveInvalid, need.Capability)
		}
		needSet[need.Capability] = need
	}
	for _, need := range obj.Needs {
		for _, dep := range need.DependsOn {
			if _, exists := needSet[dep]; !exists {
				return nil, fmt.Errorf("%w: %s depends on unknown capability %s", ErrObjectiveInvalid, need.Capability, dep)
			}
			if dep == need.Capability {
				return nil, fmt.Errorf("%w: %s depends on itself", ErrObjectiveInvalid, need.Capability)
			}
		}
		if offer, ok := offerByCapability[need.Capability]; !ok {
			return nil, fmt.Errorf("%w: no enabled provider for %s", ErrObjectiveInvalid, need.Capability)
		} else if need.MinQuality > 0 && offer.Quality < need.MinQuality {
			return nil, fmt.Errorf("%w: provider %s quality %d below minimum %d", ErrObjectiveInvalid, offer.ProviderID, offer.Quality, need.MinQuality)
		}
	}

	activities, err := buildPlanActivities(obj, blueprint, offerByCapability)
	if err != nil {
		return nil, err
	}
	if len(activities) == 0 {
		return nil, fmt.Errorf("%w: no executable activity", ErrObjectiveInvalid)
	}
	plan := &Plan{
		Goal: Goal{
			ID: obj.ID, TenantID: obj.TenantID, Name: obj.Name, Owner: obj.Owner,
			Metric: obj.Metric, Target: obj.Target, Status: "active",
		},
		Activity: activities[0], Activities: activities, Objective: &obj,
		OrchestrationMode: obj.OrchestrationMode,
	}
	plan.Outcome = combineOutcome(&obj, activities)
	return plan, nil
}

func blueprintMode(blueprint *ModelBlueprint, goalID string) string {
	if blueprint == nil {
		return "parallel"
	}
	for _, orchestration := range blueprint.Orchestrations {
		if goalID != "" && orchestration.Goal != "" && orchestration.Goal != goalID {
			continue
		}
		mode := strings.ToLower(strings.TrimSpace(orchestration.Mode))
		switch mode {
		case "serial", "sequential":
			return "serial"
		case "conditional":
			return "conditional"
		case "parallel", "":
			return "parallel"
		}
	}
	return "parallel"
}

func mergeGuardrails(current []Guardrail, fromModel []ModelGuardrail) []Guardrail {
	out := append([]Guardrail(nil), current...)
	seen := map[string]bool{}
	for _, g := range current {
		seen[g.Name+"\x00"+g.Metric] = true
	}
	for _, g := range fromModel {
		key := g.Name + "\x00" + g.Metric
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Guardrail{Name: g.Name, Metric: g.Metric, Min: g.Min, Max: g.Max, Unit: g.Unit})
	}
	return out
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func buildPlanActivities(obj Objective, blueprint *ModelBlueprint, offers map[string]CapabilityOffer) ([]Activity, error) {
	if blueprint != nil {
		activities, err := buildModelActivities(obj, blueprint, offers)
		if err != nil {
			return nil, err
		}
		if len(activities) > 0 {
			return activities, nil
		}
	}
	act := Activity{
		ID: "activity:" + obj.ID, TenantID: obj.TenantID, GoalID: obj.ID,
		Status: "pending", CreatedAt: time.Now().UTC(),
	}
	for _, need := range obj.Needs {
		offer, ok := offers[need.Capability]
		if !ok {
			return nil, fmt.Errorf("%w: no enabled provider for %s", ErrObjectiveInvalid, need.Capability)
		}
		task := Task{
			ID: "task:" + obj.ID + ":" + need.Capability, ActivityID: act.ID,
			Name: "Execute " + need.Capability, Owner: taskOwner(obj, need, offer), Capability: need.Capability,
			Priority: need.Priority, Risk: need.Risk, MaxAttempts: 3,
		}
		for _, dep := range need.DependsOn {
			task.DependsOn = append(task.DependsOn, "task:"+obj.ID+":"+dep)
		}
		task.Status = taskStatus(task.DependsOn)
		act.Tasks = append(act.Tasks, task)
	}
	sortTasks(act.Tasks)
	return []Activity{act}, nil
}

func buildModelActivities(obj Objective, blueprint *ModelBlueprint, offers map[string]CapabilityOffer) ([]Activity, error) {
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
	selected := []ModelActivity{}
	for _, activity := range blueprint.Activities {
		if goal.ID != "" && activity.Goal == goal.ID {
			selected = append(selected, activity)
		}
	}
	if len(selected) == 0 {
		for _, orchestration := range blueprint.Orchestrations {
			if goal.ID != "" && orchestration.Goal != goal.ID {
				continue
			}
			for _, activityID := range orchestration.Activities {
				if activity, ok := activityByID[activityID]; ok {
					selected = append(selected, activity)
				}
			}
		}
	}
	if len(selected) == 0 {
		return nil, nil
	}
	taskIDs := map[string]map[string]string{}
	for _, activity := range selected {
		taskIDs[activity.ID] = map[string]string{}
		for _, task := range activity.Tasks {
			taskIDs[activity.ID][task.ID] = "task:" + obj.ID + ":" + activity.ID + ":" + task.ID
		}
	}
	out := make([]Activity, 0, len(selected))
	for index, activity := range selected {
		built := Activity{
			ID: "activity:" + obj.ID + ":" + activity.ID, TenantID: obj.TenantID, GoalID: obj.ID,
			Status: "pending", CreatedAt: time.Now().UTC(), Condition: activity.Condition, Priority: activity.Priority,
		}
		priority := len(selected) - index
		if activity.Priority > 0 {
			priority = activity.Priority
		}
		if len(activity.Tasks) == 0 {
			if activity.Capability == "" {
				continue
			}
			activity.Tasks = []ModelTask{{ID: activity.ID, Name: activity.Name, Capability: activity.Capability}}
			taskIDs[activity.ID][activity.ID] = "task:" + obj.ID + ":" + activity.ID + ":" + activity.ID
		}
		for _, modelTask := range activity.Tasks {
			offer, ok := offers[modelTask.Capability]
			if !ok {
				return nil, fmt.Errorf("%w: no enabled provider for %s", ErrObjectiveInvalid, modelTask.Capability)
			}
			task := Task{
				ID: taskIDs[activity.ID][modelTask.ID], ActivityID: built.ID,
				Name: modelTask.Name, Owner: taskOwner(obj, CapabilityNeed{Capability: modelTask.Capability}, offer),
				Capability: modelTask.Capability, Priority: priority, MaxAttempts: 3,
				Condition: firstNonEmpty(modelTask.Condition, activity.Condition),
			}
			if task.Name == "" {
				task.Name = "Execute " + modelTask.Capability
			}
			for _, dependency := range modelTask.DependsOn {
				if fullID, ok := taskIDs[activity.ID][dependency]; ok {
					task.DependsOn = append(task.DependsOn, fullID)
				}
			}
			built.Tasks = append(built.Tasks, task)
		}
		for _, dependencyActivity := range activity.DependsOn {
			prerequisite, ok := taskIDs[dependencyActivity]
			if !ok {
				return nil, fmt.Errorf("%w: activity %s depends on unknown activity %s", ErrObjectiveInvalid, activity.ID, dependencyActivity)
			}
			for i := range built.Tasks {
				for _, fullID := range prerequisite {
					built.Tasks[i].DependsOn = append(built.Tasks[i].DependsOn, fullID)
				}
			}
		}
		for i := range built.Tasks {
			built.Tasks[i].Status = taskStatus(built.Tasks[i].DependsOn)
		}
		sortTasks(built.Tasks)
		out = append(out, built)
	}
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func taskOwner(obj Objective, need CapabilityNeed, offer CapabilityOffer) string {
	if need.Owner != "" {
		return need.Owner
	}
	if offer.Owner != "" {
		return offer.Owner
	}
	return obj.Owner
}

func taskStatus(dependencies []string) string {
	if len(dependencies) == 0 {
		return "ready"
	}
	return "pending"
}

func sortTasks(tasks []Task) {
	sort.SliceStable(tasks, func(i, j int) bool {
		if tasks[i].Priority != tasks[j].Priority {
			return tasks[i].Priority > tasks[j].Priority
		}
		return tasks[i].ID < tasks[j].ID
	})
}

func combineOutcome(obj *Objective, activities []Activity) Outcome {
	out := EvaluateObjective(obj, 0, &activities[0])
	out.Total, out.Completed, out.Failed, out.Blocked = 0, 0, 0, 0
	out.Attribution = []Attribution{}
	for i := range activities {
		counts := Evaluate(&activities[i])
		out.Total += counts.Total
		out.Completed += counts.Completed
		out.Failed += counts.Failed
		out.Blocked += counts.Blocked
		for _, task := range activities[i].Tasks {
			out.Attribution = append(out.Attribution, Attribution{TaskID: task.ID, Capability: task.Capability})
		}
	}
	return out
}

func betterOffer(a, b CapabilityOffer) bool {
	if a.Quality != b.Quality {
		return a.Quality > b.Quality
	}
	if a.CostPerCall != b.CostPerCall {
		return a.CostPerCall < b.CostPerCall
	}
	return riskRank(a.Risk) <= riskRank(b.Risk)
}

func riskRank(r string) int {
	switch r {
	case "R1":
		return 1
	case "R2":
		return 2
	case "R3":
		return 3
	case "R4":
		return 4
	case "R5":
		return 5
	default:
		return 0
	}
}

// EvaluateObjective combines task execution counts with the actual measured
// result. Task completion alone never proves that an objective was met.
func EvaluateObjective(obj *Objective, actual float64, act *Activity) Outcome {
	out := Evaluate(act)
	if obj == nil {
		return out
	}
	out.Metric = obj.Metric
	out.Target = obj.Target
	out.Actual = actual
	out.Variance = actual - obj.Target
	out.Direction = obj.Direction
	met := false
	switch obj.Direction {
	case "decrease":
		met = actual <= obj.Target
	case "achieve":
		met = actual >= obj.Target
	default:
		met = actual >= obj.Target
	}
	out.GoalMet = met
	out.Guardrails = []GuardrailResult{}
	for _, g := range obj.Guardrails {
		res := GuardrailResult{Name: g.Name, Metric: g.Metric, Actual: actual, Passed: true}
		if g.Max != 0 && actual > g.Max {
			res.Passed = false
			res.Detail = fmt.Sprintf("actual %.2f exceeds max %.2f", actual, g.Max)
		}
		if g.Min != 0 && actual < g.Min {
			res.Passed = false
			res.Detail = fmt.Sprintf("actual %.2f below min %.2f", actual, g.Min)
		}
		if !res.Passed {
			out.GoalMet = false
		}
		out.Guardrails = append(out.Guardrails, res)
	}
	out.Attribution = []Attribution{}
	if act != nil {
		for _, t := range act.Tasks {
			out.Attribution = append(out.Attribution, Attribution{TaskID: t.ID, Capability: t.Capability})
		}
	}
	out.EvaluatedAt = time.Now().UTC()
	return out
}
