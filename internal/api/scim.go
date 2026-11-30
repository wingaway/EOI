package api

import (
	"net/http"

	"eoi/internal/enterprise"
)

const scimListSchema = "urn:ietf:params:scim:api:messages:2.0:ListResponse"

func scimUserResponse(u *enterprise.SCIMUser) map[string]any {
	return map[string]any{
		"schemas":    []string{"urn:ietf:params:scim:schemas:core:2.0:User"},
		"id":         u.ID,
		"externalId": u.ExternalID,
		"userName":   u.UserName,
		"active":     u.Active,
		"emails":     u.Emails,
		"groups":     u.Groups,
		"meta": map[string]any{
			"resourceType": "User",
			"created":      u.CreatedAt,
			"lastModified": u.UpdatedAt,
		},
	}
}

func (s *Server) scimUsers(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "platform.admin"); !ok {
		return
	}
	users, err := s.full.ListSCIMUsers(r.Context(), tenant, r.URL.Query().Get("filter"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	resources := make([]map[string]any, 0, len(users))
	for i := range users {
		resources = append(resources, scimUserResponse(&users[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"schemas":      []string{scimListSchema},
		"totalResults": len(resources),
		"startIndex":   1,
		"itemsPerPage": len(resources),
		"Resources":    resources,
	})
}

func (s *Server) putSCIMUser(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "platform.admin"); !ok {
		return
	}
	var body struct {
		ID         string   `json:"id"`
		ExternalID string   `json:"externalId"`
		UserName   string   `json:"userName"`
		Active     *bool    `json:"active"`
		Emails     []string `json:"emails"`
		Groups     []string `json:"groups"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	u := enterprise.SCIMUser{
		TenantID: tenant, ID: body.ID, ExternalID: body.ExternalID,
		UserName: body.UserName, Active: true, Emails: body.Emails, Groups: body.Groups,
	}
	if body.Active != nil {
		u.Active = *body.Active
	}
	if id := r.PathValue("user"); id != "" {
		u.ID = id
	}
	saved, err := s.full.PutSCIMUser(r.Context(), tenant, u)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, scimUserResponse(saved))
}

func (s *Server) scimUser(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "platform.admin"); !ok {
		return
	}
	u, err := s.full.SCIMUser(r.Context(), tenant, r.PathValue("user"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, scimUserResponse(u))
}

func (s *Server) deleteSCIMUser(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "platform.admin"); !ok {
		return
	}
	u, err := s.full.DeactivateSCIMUser(r.Context(), tenant, r.PathValue("user"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, scimUserResponse(u))
}

func (s *Server) putSCIMGroup(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "platform.admin"); !ok {
		return
	}
	var body struct {
		ID          string   `json:"id"`
		DisplayName string   `json:"displayName"`
		Name        string   `json:"name"`
		Members     []string `json:"members"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	name := body.DisplayName
	if name == "" {
		name = body.Name
	}
	g := enterprise.SCIMGroup{TenantID: tenant, ID: body.ID, Name: name, Members: body.Members}
	if id := r.PathValue("group"); id != "" {
		g.ID = id
	}
	saved, err := s.full.PutSCIMGroup(r.Context(), tenant, g)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:Group"},
		"id":      saved.ID, "displayName": saved.Name, "members": saved.Members,
	})
}
