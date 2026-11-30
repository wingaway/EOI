package api

import (
	"net/http"
)

func (s *Server) eepSessions(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	out, err := s.full.EEPSessions(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "sessions": out})
}

func (s *Server) eepSession(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	out, err := s.full.EEPSession(r.Context(), tenant, r.PathValue("session"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) transitionEEPSession(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "execution.request")
	if !ok {
		return
	}
	var body struct {
		Action string `json:"action"`
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.TransitionEEPSession(r.Context(), tenant, r.PathValue("session"), body.Action, p.ID, body.Reason)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) unknownResults(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	out, err := s.full.UnknownResults(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "unknown_results": out})
}

func (s *Server) reportUnknownResult(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.manage"); !ok {
		return
	}
	var body struct {
		SessionID string `json:"session_id"`
		RequestID string `json:"request_id"`
		Payload   string `json:"payload"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.full.ReportUnknownResult(r.Context(), tenant, body.SessionID, body.RequestID, body.Payload); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"tenant_id": tenant, "session_id": body.SessionID, "request_id": body.RequestID, "status": "open",
	})
}

func (s *Server) resolveUnknownResult(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "governance.manage")
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Status == "" {
		body.Status = "resolved"
	}
	if err := s.full.ResolveUnknownResult(r.Context(), tenant, r.PathValue("unknown"), p.ID, body.Status); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": tenant, "unknown_id": r.PathValue("unknown"),
		"status": body.Status, "resolved_by": p.ID,
	})
}
