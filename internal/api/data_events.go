package api

import (
	"fmt"
	"net/http"
	"strconv"

	"eoi/internal/data"
)

func (s *Server) appendDataEvent(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.manage"); !ok {
		return
	}
	var body struct {
		ID         string         `json:"id"`
		ContractID string         `json:"contract_id"`
		Operation  string         `json:"operation"`
		Payload    map[string]any `json:"payload"`
		Source     string         `json:"source"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	event, err := s.full.AppendDataEvent(r.Context(), data.ChangeEvent{
		ID: body.ID, TenantID: tenant, ContractID: body.ContractID,
		Operation: body.Operation, Payload: body.Payload, Source: body.Source,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, event)
}

func (s *Server) dataEvents(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	after := int64(0)
	if v := r.URL.Query().Get("after"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "after must be a non-negative integer")
			return
		}
		after = n
	}
	events, err := s.full.ListDataEvents(r.Context(), tenant, r.URL.Query().Get("contract"), after)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "events": events})
}

func (s *Server) dataEventReplay(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	events, err := s.full.ListDataEvents(r.Context(), tenant, r.URL.Query().Get("contract"), 0)
	if err != nil {
		writeAppError(w, err)
		return
	}
	replay := make([]map[string]any, 0, len(events))
	for _, e := range events {
		item := map[string]any{"sequence": e.Sequence, "operation": e.Operation}
		for k, v := range e.Payload {
			item[k] = v
		}
		replay = append(replay, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "replay": replay})
}

func (s *Server) dataFieldLineage(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	contractID := r.URL.Query().Get("contract")
	connectorID := r.URL.Query().Get("connector")
	contracts, err := s.full.ListDataContracts(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var contract *data.Contract
	for i := range contracts {
		if contracts[i].ID == contractID {
			contract = &contracts[i]
			break
		}
	}
	if contract == nil {
		writeError(w, http.StatusNotFound, "data contract not found")
		return
	}
	connectors, err := s.full.ListDataConnectors(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var connector *data.Connector
	for i := range connectors {
		if connectors[i].ID == connectorID {
			connector = &connectors[i]
			break
		}
	}
	if connector == nil {
		writeError(w, http.StatusNotFound, "data connector not found")
		return
	}
	if connector.Mapping.Fields == nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("connector %s has no field mapping", connectorID))
		return
	}
	lineage := data.BuildFieldLineage(tenant, *contract, connector.Mapping)
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": tenant, "contract_id": contractID, "connector_id": connectorID, "fields": lineage,
	})
}
