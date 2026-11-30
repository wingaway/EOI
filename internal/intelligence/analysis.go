package intelligence

import (
	"fmt"
	"strings"
	"time"

	"eoi/internal/operating"
)

// BusinessAnalysis is an evidence-bound reading of an objective's actual
// result. It is not a dashboard: every finding names the metric, task or
// guardrail that produced it and gives a bounded recommendation.
type BusinessAnalysis struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	ObjectiveID string    `json:"objective_id"`
	Metric      string    `json:"metric"`
	Target      float64   `json:"target"`
	Actual      float64   `json:"actual"`
	Variance    float64   `json:"variance"`
	Direction   string    `json:"direction"`
	GoalMet     bool      `json:"goal_met"`
	Findings    []Finding `json:"findings"`
	Confidence  int       `json:"confidence"`
	CreatedAt   time.Time `json:"created_at"`
}

type Finding struct {
	ID             string   `json:"id"`
	Kind           string   `json:"kind"`
	Severity       string   `json:"severity"`
	Statement      string   `json:"statement"`
	Evidence       []string `json:"evidence"`
	Recommendation string   `json:"recommendation"`
}

type AnalysisRequest struct {
	TenantID       string              `json:"tenant_id"`
	Objective      operating.Objective `json:"objective"`
	Actual         float64             `json:"actual"`
	Activity       *operating.Activity `json:"activity,omitempty"`
	UnknownResults int                 `json:"unknown_results,omitempty"`
}

// AnalyzeBusiness computes a finding set from the objective's actual result,
// guardrails and task execution state. Task completion is reported as context,
// never as proof that the objective was met.
func AnalyzeBusiness(req AnalysisRequest) (*BusinessAnalysis, error) {
	if strings.TrimSpace(req.TenantID) == "" || strings.TrimSpace(req.Objective.ID) == "" {
		return nil, fmt.Errorf("business analysis: tenant and objective are required")
	}
	if req.Objective.Metric == "" {
		return nil, fmt.Errorf("business analysis: objective metric is required")
	}
	outcome := operating.EvaluateObjective(&req.Objective, req.Actual, req.Activity)
	a := &BusinessAnalysis{
		ID: "analysis-" + time.Now().UTC().Format("20060102T150405.000000000"), TenantID: req.TenantID,
		ObjectiveID: req.Objective.ID, Metric: outcome.Metric, Target: outcome.Target, Actual: outcome.Actual,
		Variance: outcome.Variance, Direction: outcome.Direction, GoalMet: outcome.GoalMet,
		Findings: []Finding{}, CreatedAt: time.Now().UTC(),
	}
	add := func(kind, severity, statement, recommendation string, evidence ...string) {
		a.Findings = append(a.Findings, Finding{
			ID: fmt.Sprintf("finding-%d", len(a.Findings)+1), Kind: kind, Severity: severity,
			Statement: statement, Recommendation: recommendation, Evidence: evidence,
		})
	}
	metricEvidence := fmt.Sprintf("metric:%s target=%.2f actual=%.2f variance=%.2f direction=%s", outcome.Metric, outcome.Target, outcome.Actual, outcome.Variance, outcome.Direction)
	if !outcome.GoalMet {
		add("goal_miss", "high", "Objective is not met by the measured actual value",
			"review the capability mix, execution capacity and the target before changing the model", metricEvidence)
	} else {
		add("goal_met", "info", "Objective is met by the measured actual value",
			"preserve the current operating model until the next measured cycle", metricEvidence)
	}
	for _, g := range outcome.Guardrails {
		if !g.Passed {
			add("guardrail_breach", "high", "Guardrail "+g.Name+" is breached",
				"stop or de-scope the activity; do not compensate by accepting a worse outcome", metricEvidence, "guardrail:"+g.Name+" "+g.Detail)
		}
	}
	if req.Activity != nil {
		add("task_context", "info", "Task execution is context, not the objective result",
			"keep task completion and business outcome separate in review", fmt.Sprintf("tasks:total=%d completed=%d failed=%d blocked=%d", outcome.Total, outcome.Completed, outcome.Failed, outcome.Blocked))
		if outcome.Blocked > 0 {
			add("blocked_tasks", "high", "Tasks are blocked",
				"resolve the blocking dependency or escalate to a human owner before retrying", fmt.Sprintf("tasks:blocked=%d", outcome.Blocked))
		}
		if outcome.Failed > 0 {
			add("failed_tasks", "medium", "Tasks have failed",
				"inspect the failed capability and evidence before re-planning", fmt.Sprintf("tasks:failed=%d", outcome.Failed))
		}
	}
	if req.UnknownResults > 0 {
		add("unknown_results", "high", "Execution results are unknown",
			"do not automatically retry write actions; open an unknown-result review", fmt.Sprintf("unknown_results:%d", req.UnknownResults))
	}
	if req.Actual == 0 {
		add("missing_actual", "medium", "The objective has no measured actual value",
			"collect a real outcome before declaring success or failure", metricEvidence)
	}
	a.Confidence = 80
	if len(a.Findings) > 0 {
		a.Confidence = 75
	}
	return a, nil
}
