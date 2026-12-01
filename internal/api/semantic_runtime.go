package api

import (
	"net/http"
	"strings"

	"eoi/internal/capability"
	"eoi/internal/kernel"
	"eoi/internal/operating"
	"eoi/internal/organization"
)

// capabilityPortfolioAssess is the explicit assessment endpoint. The legacy
// GET /capabilities/portfolio still returns a portfolio, but it now also uses
// the assessment path rather than a separate gap heuristic.
func (s *Server) capabilityPortfolioAssess(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.manage"); !ok {
		return
	}
	var body struct {
		Demand       map[string]int           `json:"demand"`
		Compositions []capability.Composition `json:"compositions"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	view, err := s.full.CapabilityPortfolioAssessment(r.Context(), tenant, body.Demand, body.Compositions)
	if err != nil {
		writeAppError(w, err)
		return
	}
	assessment, err := s.full.SaveCapabilityPortfolioRecord(r.Context(), tenant, *view)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"portfolio": view, "assessment": assessment})
}

func (s *Server) accountabilityAssignments(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.read"); !ok {
		return
	}
	out, err := s.full.ListAccountabilityAssignments(r.Context(), tenant, r.URL.Query().Get("capability"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "assignments": out})
}

func (s *Server) putAccountabilityAssignment(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.manage"); !ok {
		return
	}
	var body kernel.AccountabilityAssignment
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.PutAccountabilityAssignment(r.Context(), tenant, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) modelMigrationPreview(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "model.read"); !ok {
		return
	}
	out, err := s.full.PreviewModelMigration(r.Context(), tenant, r.URL.Query().Get("from"), r.PathValue("version"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) modelMigrationRun(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "model.manage")
	if !ok {
		return
	}
	var body struct {
		From    string `json:"from"`
		Mode    string `json:"mode"`
		Percent int    `json:"percent"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.RunModelMigration(r.Context(), tenant, body.From, r.PathValue("version"), body.Mode, body.Percent, p.ID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) stepOperatingObjective(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var body struct {
		Conditions operating.ConditionContext `json:"conditions"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.StepOperatingObjective(r.Context(), tenant, r.PathValue("objective"), body.Conditions)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) experienceModelSchema(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	permission := "data.read"
	install := strings.EqualFold(r.URL.Query().Get("install"), "true")
	if install {
		permission = "data.manage"
	}
	if _, ok := s.fullAuth(w, r, tenant, permission); !ok {
		return
	}
	out, err := s.full.GenerateExperienceSchema(r.Context(), tenant, install)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) consolidateGroup(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "organization.manage"); !ok {
		return
	}
	var body struct {
		Group        organization.Group                 `json:"group"`
		Transactions []organization.InternalTransaction `json:"transactions"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.ConsolidateGroup(r.Context(), tenant, body.Group, body.Transactions)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
