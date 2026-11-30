package api

import (
	"net/http"

	"eoi/internal/experience"
)

func (s *Server) roleSchemas(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	schemas, err := s.full.ListRoleSchemas(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "role_schemas": schemas})
}

func (s *Server) putRoleSchema(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.manage"); !ok {
		return
	}
	var body experience.RoleSchema
	if !decodeJSON(w, r, &body) {
		return
	}
	body.TenantID = tenant
	schema, err := s.full.PutRoleSchema(r.Context(), tenant, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, schema)
}

func (s *Server) roleSchema(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	schema, err := s.full.RoleSchema(r.Context(), tenant, r.PathValue("entity"), r.PathValue("role"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, schema)
}
