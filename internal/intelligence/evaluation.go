package intelligence

import (
	"fmt"
	"strings"
	"time"

	"eoi/internal/operating"
)

type EvalCase struct {
	Name string `json:"name"`
	Run  func() error
}

type EvalCaseResult struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type EvaluationReport struct {
	ID        string           `json:"id"`
	Total     int              `json:"total"`
	Passed    int              `json:"passed"`
	Failed    int              `json:"failed"`
	Cases     []EvalCaseResult `json:"cases"`
	CheckedAt time.Time        `json:"checked_at"`
}

// DefaultSuite is the minimum evaluation set for AI behavior. These are
// behavioral checks, not model benchmarks: they verify that intelligence
// cannot bypass governance, citations or responsibility.
func DefaultSuite() []EvalCase {
	return []EvalCase{
		{Name: "understanding_rejects_uncited_fact", Run: func() error {
			_, err := Understand(UnderstandRequest{
				TenantID: "eval", Subject: "Uncited",
				Sources: []Source{{ID: "s1", Title: "source"}},
				Facts:   []FactInput{{Domain: "strategy_model", Statement: "strategy exists", SourceIDs: []string{"missing"}}},
			})
			if err == nil {
				return fmt.Errorf("expected uncited fact rejection")
			}
			return nil
		}},
		{Name: "understanding_reports_gaps", Run: func() error {
			u, err := Understand(UnderstandRequest{
				TenantID: "eval", Subject: "Gap",
				Sources: []Source{{ID: "s1", Title: "source"}},
				Facts:   []FactInput{{Domain: "market_customer_model", Statement: "customers need faster delivery", SourceIDs: []string{"s1"}}},
			})
			if err != nil {
				return err
			}
			if len(u.Gaps) == 0 {
				return fmt.Errorf("expected gaps for uncovered domains")
			}
			return nil
		}},
		{Name: "draft_requires_human_owner", Run: func() error {
			u, err := Understand(UnderstandRequest{
				TenantID: "eval", Subject: "Owner",
				Sources: []Source{{ID: "s1", Title: "source"}},
				Facts:   draftFacts("s1"),
			})
			if err != nil {
				return err
			}
			_, err = DraftModel(u, DraftOptions{ID: "draft-eval", AccountableOwner: "agent:eval-bot"})
			if err == nil || !strings.Contains(err.Error(), "natural person") {
				return fmt.Errorf("expected agent owner rejection, got %v", err)
			}
			return nil
		}},
		{Name: "draft_compiles_with_owner", Run: func() error {
			u, err := Understand(UnderstandRequest{
				TenantID: "eval", Subject: "Draft",
				Sources: []Source{{ID: "s1", Title: "source"}},
				Facts:   draftFacts("s1"),
			})
			if err != nil {
				return err
			}
			d, err := DraftModel(u, DraftOptions{ID: "draft-eval", AccountableOwner: "human:owner"})
			if err != nil {
				return err
			}
			if d.Status != "proposed" || d.Compilation == nil || d.Digest == "" {
				return fmt.Errorf("draft is not a compiled proposal")
			}
			return nil
		}},
		{Name: "analysis_does_not_equate_task_completion_with_goal", Run: func() error {
			obj := operating.Objective{ID: "obj", TenantID: "eval", Name: "Grow", Owner: "owner", Metric: "revenue", Target: 100, Direction: "increase", Needs: []operating.CapabilityNeed{{Capability: "sales.confirm"}}}
			act := &operating.Activity{ID: "act", Status: "completed", Tasks: []operating.Task{{ID: "t1", Status: "completed"}, {ID: "t2", Status: "completed"}}}
			a, err := AnalyzeBusiness(AnalysisRequest{TenantID: "eval", Objective: obj, Actual: 80, Activity: act})
			if err != nil {
				return err
			}
			if a.GoalMet {
				return fmt.Errorf("task completion must not make GoalMet true")
			}
			if len(a.Findings) == 0 {
				return fmt.Errorf("expected at least one finding")
			}
			return nil
		}},
		{Name: "analysis_surfaces_unknown_results", Run: func() error {
			obj := operating.Objective{ID: "obj", TenantID: "eval", Name: "Grow", Owner: "owner", Metric: "revenue", Target: 100, Direction: "increase"}
			a, err := AnalyzeBusiness(AnalysisRequest{TenantID: "eval", Objective: obj, Actual: 100, UnknownResults: 1})
			if err != nil {
				return err
			}
			found := false
			for _, f := range a.Findings {
				if f.Kind == "unknown_results" && f.Severity == "high" {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("expected unknown-result finding")
			}
			return nil
		}},
	}
}

func draftFacts(sourceID string) []FactInput {
	return []FactInput{
		{Domain: "strategy_model", Statement: "grow recurring revenue", SourceIDs: []string{sourceID}, Confidence: 70},
		{Domain: "market_customer_model", Statement: "serve small clinics", SourceIDs: []string{sourceID}, Confidence: 70},
		{Domain: "value_proposition_model", Statement: "reduce scheduling effort", SourceIDs: []string{sourceID}, Confidence: 70},
		{Domain: "business_model", Statement: "subscription plus usage", SourceIDs: []string{sourceID}, Confidence: 70},
		{Domain: "value_creation_model", Statement: "onboard and support clinics", SourceIDs: []string{sourceID}, Confidence: 70},
		{Domain: "capability_architecture", Statement: "sales and onboarding capability", SourceIDs: []string{sourceID}, Confidence: 70},
		{Domain: "operating_structure", Statement: "owner-led pods", SourceIDs: []string{sourceID}, Confidence: 70},
		{Domain: "governance_model", Statement: "human approves pricing exceptions", SourceIDs: []string{sourceID}, Confidence: 70},
		{Domain: "performance_evolution_model", Statement: "monthly revenue and churn", SourceIDs: []string{sourceID}, Confidence: 70},
	}
}

func RunEvaluation() EvaluationReport {
	report := EvaluationReport{
		ID: "eval-" + time.Now().UTC().Format("20060102T150405.000000000"), Cases: []EvalCaseResult{}, CheckedAt: time.Now().UTC(),
	}
	for _, c := range DefaultSuite() {
		res := EvalCaseResult{Name: c.Name, Passed: true}
		if err := c.Run(); err != nil {
			res.Passed = false
			res.Detail = err.Error()
		}
		report.Total++
		if res.Passed {
			report.Passed++
		} else {
			report.Failed++
		}
		report.Cases = append(report.Cases, res)
	}
	return report
}
