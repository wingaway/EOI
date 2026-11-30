package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"eoi/internal/intelligence"
	"eoi/internal/pg"
	"eoi/internal/toolgateway"
	"strconv"
)

// toolExecutor adapts the whitelist gateway to the agent loop. The gateway is
// still the only path to a tool, so an autonomous plan cannot bypass policy.
type toolExecutor struct {
	tools *toolgateway.Gateway
}

func (e toolExecutor) ExecuteTool(ctx context.Context, tenantID, agentID, tool string, args map[string]any) (any, int64, error) {
	if e.tools == nil {
		return nil, 0, errors.New("tool gateway is not configured")
	}
	return e.tools.Execute(ctx, toolgateway.Request{TenantID: tenantID, AgentID: agentID, Tool: tool, Args: args})
}

// llmPlanner turns the run's history into the next action. The model never
// executes anything; it only proposes, and the loop re-applies every gate.
type llmPlanner struct {
	completer intelligence.JSONCompleter
}

func (p llmPlanner) NextStep(ctx context.Context, run pg.AgentRun, profile pg.AgentProfile) (pg.AgentPlan, error) {
	history, _ := json.Marshal(run.Steps)
	system := "You are an autonomous enterprise agent. Choose exactly one next tool call, or finish. Return only JSON. Only use tools from the allowed list. Never invent tool names."
	user := strings.Join([]string{
		"Goal: " + run.Goal,
		"Allowed tools: " + strings.Join(profile.Tools, ", "),
		"Step budget: " + strconv.Itoa(profile.MaxSteps) + ", budget cents: " + strconv.FormatInt(profile.BudgetCents, 10),
		"Steps already taken: " + string(history),
	}, "\n")
	raw, err := p.completer.CompleteJSON(ctx, system, user, `{"tool":"tool.name","arguments":{},"done":false,"reason":"..."}`)
	if err != nil {
		return pg.AgentPlan{}, err
	}
	var plan pg.AgentPlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return pg.AgentPlan{}, err
	}
	return plan, nil
}

// autoAgentRun runs the plan/execute/replan loop until the agent finishes or a
// gate stops it. Without an LLM completer the endpoint refuses rather than
// pretending to be autonomous.
func (s *Server) autoAgentRun(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.manage"); !ok {
		return
	}
	completer := s.p5.llm()
	if completer == nil {
		writeError(w, http.StatusConflict, "no agent planner configured (set EOI_LLM_ENDPOINT/EOI_LLM_MODEL)")
		return
	}
	var body struct {
		MaxIterations int `json:"max_iterations"`
	}
	if r.ContentLength > 0 && !decodeJSON(w, r, &body) {
		return
	}
	run, err := s.full.RunAgentLoop(r.Context(), tenant, r.PathValue("run"), llmPlanner{completer: completer}, toolExecutor{tools: s.tools}, body.MaxIterations)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}
