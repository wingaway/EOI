package api

import (
	"context"
	"net/http"
)

func (s *Server) createAuditExportJob(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "audit.read"); !ok {
		return
	}
	var body struct {
		Format string `json:"format"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &body) {
		return
	}
	if body.Format == "" {
		body.Format = r.URL.Query().Get("format")
	}
	job, err := s.archive.Enqueue(tenant, body.Format)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The export runs after the request returns; callers poll the job.
	go func() { _, _ = s.archive.ProcessOne(context.Background()) }()
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) auditExportJobs(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "audit.read"); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "jobs": s.archive.Jobs(tenant)})
}

func (s *Server) auditExportJob(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "audit.read"); !ok {
		return
	}
	job, err := s.archive.Job(r.PathValue("job"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if job.TenantID != tenant {
		writeError(w, http.StatusNotFound, "audit export job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}
