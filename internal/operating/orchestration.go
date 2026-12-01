package operating

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// RuntimeTask is the scheduling view of a plan task. It is separate from the
// declarative Task so a plan can be replayed without mutating the model.
type RuntimeTask struct {
	ID          string   `json:"id"`
	ActivityID  string   `json:"activity_id,omitempty"`
	Capability  string   `json:"capability"`
	Owner       string   `json:"owner,omitempty"`
	Priority    int      `json:"priority"`
	DependsOn   []string `json:"depends_on,omitempty"`
	Condition   string   `json:"condition,omitempty"`
	Status      string   `json:"status"`
	Attempts    int      `json:"attempts"`
	MaxAttempts int      `json:"max_attempts"`
}

// RuntimeState is the mutable scheduling state of one objective execution.
// ReplanCount and Failed are first-class so an escalation can explain itself.
type RuntimeState struct {
	ObjectiveID  string                  `json:"objective_id"`
	ModelVersion string                  `json:"model_version,omitempty"`
	Tasks        map[string]*RuntimeTask `json:"tasks"`
	Order        []string                `json:"order"`
	Running      []string                `json:"running"`
	Completed    map[string]bool         `json:"completed"`
	Failed       map[string]string       `json:"failed"`
	MaxParallel  int                     `json:"max_parallel"`
	Mode         string                  `json:"mode,omitempty"`
	ReplanCount  int                     `json:"replan_count"`
}

// RuntimeDecision is what the scheduler asks the executor to do this tick.
type RuntimeDecision struct {
	Start    []string `json:"start"`
	Preempt  []string `json:"preempt"`
	Escalate []string `json:"escalate"`
	Blocked  []string `json:"blocked"`
	Replan   bool     `json:"replan"`
	Reason   string   `json:"reason,omitempty"`
}

// ConditionContext supplies metric values for conditional activities. Keeping
// it explicit prevents arbitrary code in a model package from becoming code
// execution in the scheduler.
type ConditionContext map[string]float64

// BuildRuntimeState flattens a plan into executable tasks. Tasks without
// dependencies start ready; tasks with dependencies start pending.
func BuildRuntimeState(plan *Plan, obj *Objective) *RuntimeState {
	state := &RuntimeState{Tasks: map[string]*RuntimeTask{}, Completed: map[string]bool{}, Failed: map[string]string{}}
	if obj != nil {
		state.ObjectiveID = obj.ID
		state.ModelVersion = obj.ModelVersion
		state.MaxParallel = obj.MaxParallel
	}
	if plan != nil {
		state.Mode = plan.OrchestrationMode
		if strings.EqualFold(state.Mode, "serial") {
			state.MaxParallel = 1
		}
	}
	if plan == nil {
		return state
	}
	for _, activity := range plan.Activities {
		for _, task := range activity.Tasks {
			status := task.Status
			if status == "" {
				status = "pending"
			}
			rt := &RuntimeTask{
				ID: task.ID, ActivityID: task.ActivityID, Capability: task.Capability, Owner: task.Owner,
				Priority: task.Priority, DependsOn: append([]string{}, task.DependsOn...), Condition: task.Condition,
				Status: status, MaxAttempts: task.MaxAttempts,
			}
			if rt.MaxAttempts <= 0 {
				rt.MaxAttempts = 3
			}
			if len(rt.DependsOn) == 0 {
				rt.Status = "ready"
			}
			state.Tasks[rt.ID] = rt
			state.Order = append(state.Order, rt.ID)
		}
	}
	if state.MaxParallel <= 0 {
		state.MaxParallel = 4
	}
	return state
}

// Step computes the next scheduling action. It marks blocked tasks when a
// dependency failed, evaluates conditions, respects capacity, and preempts the
// lowest-priority running task when a more important task is ready.
func (s *RuntimeState) Step(ctx ConditionContext) RuntimeDecision {
	decision := RuntimeDecision{}
	if s.Tasks == nil {
		s.Tasks = map[string]*RuntimeTask{}
	}
	if s.Completed == nil {
		s.Completed = map[string]bool{}
	}
	if s.Failed == nil {
		s.Failed = map[string]string{}
	}
	if s.MaxParallel <= 0 {
		s.MaxParallel = 4
	}

	for _, id := range s.Order {
		task := s.Tasks[id]
		if task == nil || task.Status == "completed" || task.Status == "failed" || task.Status == "skipped" || task.Status == "running" {
			continue
		}
		if blockedBy := s.blockingDependency(task); blockedBy != "" {
			task.Status = "blocked"
			decision.Blocked = append(decision.Blocked, task.ID)
			if task.Owner != "" {
				decision.Escalate = append(decision.Escalate, task.Owner)
			}
			decision.Replan = true
			continue
		}
		if !s.dependenciesComplete(task) {
			continue
		}
		if task.Condition != "" {
			ok, err := EvalCondition(task.Condition, ctx)
			if err != nil {
				task.Status = "blocked"
				decision.Blocked = append(decision.Blocked, task.ID)
				decision.Escalate = append(decision.Escalate, firstNonEmpty(task.Owner, "owner:"+s.ObjectiveID))
				decision.Replan = true
				decision.Reason = "condition error on " + task.ID + ": " + err.Error()
				continue
			}
			if !ok {
				task.Status = "skipped"
				decision.Reason = "condition false, skipped " + task.ID
				continue
			}
		}
		task.Status = "ready"
	}

	ready := []*RuntimeTask{}
	for _, id := range s.Order {
		if task := s.Tasks[id]; task != nil && task.Status == "ready" {
			ready = append(ready, task)
		}
	}
	sort.SliceStable(ready, func(i, j int) bool {
		if ready[i].Priority != ready[j].Priority {
			return ready[i].Priority > ready[j].Priority
		}
		return ready[i].ID < ready[j].ID
	})
	if strings.EqualFold(s.Mode, "serial") {
		order := map[string]int{}
		for index, id := range s.Order {
			order[id] = index
		}
		sort.SliceStable(ready, func(i, j int) bool { return order[ready[i].ID] < order[ready[j].ID] })
	}

	free := s.MaxParallel - len(s.Running)
	for _, task := range ready {
		if free > 0 {
			task.Status = "running"
			s.Running = append(s.Running, task.ID)
			decision.Start = append(decision.Start, task.ID)
			free--
			continue
		}
		victim := s.lowestPriorityRunning()
		if victim == nil || victim.Priority >= task.Priority {
			break
		}
		s.removeRunning(victim.ID)
		victim.Status = "ready"
		task.Status = "running"
		s.Running = append(s.Running, task.ID)
		decision.Preempt = append(decision.Preempt, victim.ID)
		decision.Start = append(decision.Start, task.ID)
		decision.Reason = "preempted " + victim.ID + " for " + task.ID
	}
	if len(decision.Start) > 0 && decision.Reason == "" {
		decision.Reason = fmt.Sprintf("started %d task(s) within capacity %d", len(decision.Start), s.MaxParallel)
	}
	if len(decision.Start) == 0 && len(s.Running) == 0 {
		for _, id := range s.Order {
			if s.Tasks[id].Status == "pending" || s.Tasks[id].Status == "ready" {
				decision.Replan = true
				decision.Reason = "scheduler deadlock with no running task"
				break
			}
		}
	}
	if decision.Replan {
		s.ReplanCount++
	}
	decision.Escalate = uniqueStrings(decision.Escalate)
	return decision
}

// Complete records a task outcome. A transient failure returns the task to
// ready until MaxAttempts; a permanent failure blocks dependents on the next
// step and forces a replan.
func (s *RuntimeState) Complete(id, outcome, detail string) RuntimeDecision {
	decision := RuntimeDecision{}
	task := s.Tasks[id]
	if task == nil {
		decision.Reason = "unknown task " + id
		return decision
	}
	s.removeRunning(id)
	switch strings.ToLower(outcome) {
	case "completed", "success", "succeeded":
		task.Status = "completed"
		s.Completed[id] = true
		decision.Reason = "completed " + id
	default:
		task.Attempts++
		if task.Attempts >= task.MaxAttempts {
			task.Status = "failed"
			s.Failed[id] = firstNonEmpty(detail, "failed after retries")
			decision.Replan = true
			decision.Reason = "task " + id + " exhausted retries"
			if task.Owner != "" {
				decision.Escalate = append(decision.Escalate, task.Owner)
			}
		} else {
			task.Status = "ready"
			decision.Reason = fmt.Sprintf("retry %d/%d for %s", task.Attempts, task.MaxAttempts, id)
		}
	}
	if decision.Replan {
		s.ReplanCount++
	}
	return decision
}

func (s *RuntimeState) dependenciesComplete(task *RuntimeTask) bool {
	for _, dep := range task.DependsOn {
		if !s.Completed[dep] {
			return false
		}
	}
	return true
}

func (s *RuntimeState) blockingDependency(task *RuntimeTask) string {
	for _, dep := range task.DependsOn {
		if detail, ok := s.Failed[dep]; ok {
			return dep + ": " + detail
		}
		if dependency := s.Tasks[dep]; dependency != nil && (dependency.Status == "failed" || dependency.Status == "blocked") {
			return dep
		}
	}
	return ""
}

func (s *RuntimeState) lowestPriorityRunning() *RuntimeTask {
	var lowest *RuntimeTask
	for _, id := range s.Running {
		task := s.Tasks[id]
		if task == nil {
			continue
		}
		if lowest == nil || task.Priority < lowest.Priority || (task.Priority == lowest.Priority && task.ID > lowest.ID) {
			lowest = task
		}
	}
	return lowest
}

func (s *RuntimeState) removeRunning(id string) {
	out := s.Running[:0]
	for _, running := range s.Running {
		if running != id {
			out = append(out, running)
		}
	}
	s.Running = out
}

// EvalCondition evaluates the small, deterministic condition language allowed
// in a model package. It supports boolean literals, numeric comparisons and
// && conjunction; anything else is rejected rather than guessed.
func EvalCondition(expr string, ctx ConditionContext) (bool, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true, nil
	}
	if strings.Contains(expr, "&&") {
		for _, part := range strings.Split(expr, "&&") {
			ok, err := EvalCondition(part, ctx)
			if err != nil || !ok {
				return ok, err
			}
		}
		return true, nil
	}
	if expr == "true" {
		return true, nil
	}
	if expr == "false" {
		return false, nil
	}
	for _, operator := range []string{">=", "<=", "==", "!=", ">", "<"} {
		index := strings.Index(expr, operator)
		if index < 0 {
			continue
		}
		key := strings.TrimSpace(expr[:index])
		raw := strings.TrimSpace(expr[index+len(operator):])
		key = strings.TrimPrefix(key, "$")
		value, ok := ctx[key]
		if !ok {
			return false, fmt.Errorf("unknown condition key %q", key)
		}
		target, err := strconv.ParseFloat(strings.Trim(raw, `"'`), 64)
		if err != nil {
			return false, fmt.Errorf("condition value %q is not numeric", raw)
		}
		switch operator {
		case ">=":
			return value >= target, nil
		case "<=":
			return value <= target, nil
		case "==":
			return value == target, nil
		case "!=":
			return value != target, nil
		case ">":
			return value > target, nil
		case "<":
			return value < target, nil
		}
	}
	return false, fmt.Errorf("unsupported condition %q", expr)
}
