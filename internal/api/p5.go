package api

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"sync"
	"time"

	"eoi/internal/capability"
	"eoi/internal/device"
	"eoi/internal/intelligence"
	"eoi/internal/operating"
	"eoi/internal/organization"
)

// P5Store is the optional durable backing for the P5 organization tree, device
// registry and cross-tenant capability network. When present, those surfaces
// read and write PostgreSQL directly, so a restart or a second API instance
// cannot lose state.
type P5Store interface {
	AddOrganizationNode(ctx context.Context, tenantID string, n organization.Node) (organization.Node, error)
	GetOrganizationNode(ctx context.Context, tenantID, id string) (organization.Node, bool, error)
	UpdateOrganizationNode(ctx context.Context, tenantID string, n organization.Node) (organization.Node, error)
	DeleteOrganizationNode(ctx context.Context, tenantID, id string) error
	ListOrganizationNodes(ctx context.Context, tenantID string) ([]organization.Node, error)
	PutOrganizationPolicy(ctx context.Context, tenantID string, p organization.Policy) (*organization.Policy, error)
	ListOrganizationPolicies(ctx context.Context, tenantID string) ([]organization.Policy, error)
	AddOrganizationMember(ctx context.Context, tenantID string, m organization.Member) (organization.Member, error)
	ListOrganizationMembers(ctx context.Context, tenantID, nodeID string) ([]organization.Member, error)
	GetOrganizationMember(ctx context.Context, tenantID, memberID string) (organization.Member, bool, error)
	OrganizationMemberForUser(ctx context.Context, tenantID, userID string) (organization.Member, bool, error)

	RegisterDevice(ctx context.Context, tenantID string, d device.Device) (*device.Device, error)
	GetDevice(ctx context.Context, tenantID, id string) (*device.Device, bool, error)
	ListDevices(ctx context.Context, tenantID string) ([]device.Device, error)
	TrustDevice(ctx context.Context, tenantID, id string, trusted bool) (*device.Device, error)
	HeartbeatDevice(ctx context.Context, tenantID, id string) (*device.Device, error)
	IssueDeviceOfflineGrant(ctx context.Context, tenantID string, g device.OfflineGrant) (*device.OfflineGrant, error)
	DeviceOfflineGrants(ctx context.Context, tenantID, deviceID string) ([]device.OfflineGrant, error)
	RevokeDeviceOfflineGrant(ctx context.Context, tenantID, deviceID, grantID string) error
	AppendDeviceOutbox(ctx context.Context, tenantID, deviceID, kind string, payload any) (int64, error)
	SyncDevice(ctx context.Context, tenantID, deviceID string, results []device.LocalResult) (map[string]any, error)
	AckDeviceOutbox(ctx context.Context, tenantID, deviceID string, seq int64, success bool, detail string) error
	DeviceOfflineState(ctx context.Context, tenantID, deviceID string) (map[string]any, error)
	IssueDeviceChallenge(ctx context.Context, tenantID, deviceID, challenge string, expires time.Time) error
	ConsumeDeviceChallenge(ctx context.Context, tenantID, deviceID, challenge string, now time.Time) error

	PublishNetworkOffer(ctx context.Context, o capability.NetworkOffer) (*capability.NetworkOffer, error)
	ListVisibleOffers(ctx context.Context, viewerTenant string, now time.Time) (capability.NetworkView, error)
	GetVisibleOffer(ctx context.Context, viewerTenant, offerID string, now time.Time) (capability.NetworkOffer, bool, error)
	ShareNetworkOffer(ctx context.Context, offerID, ownerTenant, toTenant, grantedBy string, expires time.Time) (*capability.Share, error)
	RevokeNetworkShare(ctx context.Context, offerID, ownerTenant, toTenant string) error
}

// P5IntelligenceStore persists enterprise understanding and model drafts. It
// is optional so the in-memory P5 runtime still works without PostgreSQL.
type P5IntelligenceStore interface {
	SaveUnderstanding(ctx context.Context, u intelligence.Understanding) (*intelligence.Understanding, error)
	GetUnderstanding(ctx context.Context, tenantID, id string) (*intelligence.Understanding, error)
	ListUnderstandings(ctx context.Context, tenantID string) ([]intelligence.Understanding, error)
	SaveModelDraft(ctx context.Context, d intelligence.ModelDraft) (*intelligence.ModelDraft, error)
	GetModelDraft(ctx context.Context, tenantID, id string) (*intelligence.ModelDraft, error)
	ListModelDrafts(ctx context.Context, tenantID string) ([]intelligence.ModelDraft, error)
}

// P5Runtime holds the P5 surfaces that are intentionally separate from the
// operating runtime: enterprise understanding, organization trees, device
// registries and the capability network.
type P5Runtime struct {
	mu             sync.RWMutex
	understandings map[string]map[string]*intelligence.Understanding
	drafts         map[string]map[string]*intelligence.ModelDraft
	lastEval       *intelligence.EvaluationReport

	store         P5Store
	organizations *organization.Tree
	devices       *device.Registry
	grants        *device.Issuer
	agents        map[string]map[string]*device.LocalAgent
	sync          *device.ServerSync
	network       *capability.Network
	completer     intelligence.JSONCompleter
	challenges    map[string]map[string]*deviceChallenge
}

type deviceChallenge struct {
	Code    string
	Expires time.Time
	Used    bool
}

// SetCompleter enables the LLM-assisted understanding and draft paths. Without
// it both paths stay deterministic, so an offline deployment degrades instead
// of failing.
func (p *P5Runtime) SetCompleter(c intelligence.JSONCompleter) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.completer = c
}

func (p *P5Runtime) llm() intelligence.JSONCompleter {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.completer
}

func NewP5Runtime() *P5Runtime {
	return &P5Runtime{
		understandings: map[string]map[string]*intelligence.Understanding{},
		drafts:         map[string]map[string]*intelligence.ModelDraft{},
		organizations:  organization.NewTree(),
		devices:        device.NewRegistry(),
		grants:         device.NewIssuer(),
		agents:         map[string]map[string]*device.LocalAgent{},
		sync:           device.NewServerSync(),
		network:        capability.NewNetwork(),
		challenges:     map[string]map[string]*deviceChallenge{},
	}
}

func (s *Server) p5Routes() {
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/intelligence/understand", s.p5Understand)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/intelligence/understandings/{understanding}", s.p5Understanding)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/intelligence/drafts", s.p5Draft)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/intelligence/drafts/multi", s.p5DraftMulti)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/intelligence/drafts", s.p5Drafts)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/intelligence/drafts/{draft}", s.p5DraftGet)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/intelligence/analyze", s.p5Analyze)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/intelligence/evaluations", s.p5Evaluation)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/tools", s.p5Tools)

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/organizations", s.p5Organizations)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/organizations", s.p5OrganizationAdd)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/organizations/{node}", s.p5OrganizationGet)
	s.mux.HandleFunc("PATCH /v1/tenants/{tenant}/organizations/{node}", s.p5OrganizationUpdate)
	s.mux.HandleFunc("DELETE /v1/tenants/{tenant}/organizations/{node}", s.p5OrganizationDelete)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/organizations/{node}/model", s.p5OrganizationModel)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/organizations/{node}/scope", s.p5OrganizationScope)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/organizations/{node}/policy", s.p5OrganizationPolicy)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/organizations/{node}/policy", s.p5PutOrganizationPolicy)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/organizations/{node}/members", s.p5OrganizationMembers)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/organizations/{node}/members", s.p5OrganizationMemberAdd)

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/devices", s.p5Devices)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices", s.p5DeviceAdd)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/devices/{device}", s.p5DeviceGet)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices/{device}/trust", s.p5DeviceTrust)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices/{device}/heartbeat", s.p5DeviceHeartbeat)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices/{device}/challenge", s.p5DeviceChallenge)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/devices/{device}/grants", s.p5DeviceGrants)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices/{device}/grants", s.p5DeviceGrant)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices/{device}/grants/{grant}/revoke", s.p5DeviceGrantRevoke)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices/{device}/offline/execute", s.p5DeviceOfflineExecute)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices/{device}/offline/sync", s.p5DeviceOfflineSync)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/devices/{device}/offline/state", s.p5DeviceOfflineState)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/devices/{device}/outbox", s.p5DeviceOutboxAppend)

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/capability-network", s.p5NetworkVisible)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/capability-network/offers", s.p5NetworkPublish)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/capability-network/offers/{offer}", s.p5NetworkGet)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/capability-network/offers/{offer}/shares", s.p5NetworkShare)
	s.mux.HandleFunc("DELETE /v1/tenants/{tenant}/capability-network/offers/{offer}/shares/{viewer}", s.p5NetworkRevoke)
}

func (s *Server) p5auth(w http.ResponseWriter, r *http.Request, permission string) (string, string, bool) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, permission)
	if !ok {
		return "", "", false
	}
	return tenant, p.ActorID, true
}

func (s *Server) p5OrgTree(ctx context.Context, tenant string) (*organization.Tree, error) {
	if s.p5.store == nil {
		return s.p5.organizations, nil
	}
	nodes, err := s.p5.store.ListOrganizationNodes(ctx, tenant)
	if err != nil {
		return nil, err
	}
	return organization.NewTreeFromNodes(nodes), nil
}

func (s *Server) p5GetDevice(ctx context.Context, tenant, id string) (*device.Device, bool, error) {
	if s.p5.store == nil {
		d, ok := s.p5.devices.Get(tenant, id)
		return d, ok, nil
	}
	return s.p5.store.GetDevice(ctx, tenant, id)
}

func (s *Server) p5Understand(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.manage")
	if !ok {
		return
	}
	var req intelligence.UnderstandRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.TenantID = tenant
	var (
		u   *intelligence.Understanding
		err error
	)
	if completer := s.p5.llm(); completer != nil && len(req.Documents) > 0 {
		// Documents are unstructured input; the LLM extracts candidate facts and
		// the deterministic validator still owns domain and citation checks.
		u, err = intelligence.UnderstandWithLLM(r.Context(), req, completer)
		if err != nil {
			u = nil
		}
	}
	if u == nil {
		u, err = intelligence.Understand(req)
		if err != nil {
			writeAppError(w, err)
			return
		}
	}
	if store, ok := s.p5.store.(P5IntelligenceStore); ok {
		saved, err := store.SaveUnderstanding(r.Context(), *u)
		if err != nil {
			writeAppError(w, err)
			return
		}
		u = saved
	}
	s.p5.mu.Lock()
	if s.p5.understandings[tenant] == nil {
		s.p5.understandings[tenant] = map[string]*intelligence.Understanding{}
	}
	s.p5.understandings[tenant][u.ID] = u
	s.p5.mu.Unlock()
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) p5Understanding(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.read")
	if !ok {
		return
	}
	s.p5.mu.RLock()
	u, ok2 := s.p5.understandings[tenant][r.PathValue("understanding")]
	s.p5.mu.RUnlock()
	if !ok2 {
		if store, has := s.p5.store.(P5IntelligenceStore); has {
			stored, err := store.GetUnderstanding(r.Context(), tenant, r.PathValue("understanding"))
			if err == nil && stored != nil {
				writeJSON(w, http.StatusOK, stored)
				return
			}
		}
		writeError(w, http.StatusNotFound, "understanding not found")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) p5Draft(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.manage")
	if !ok {
		return
	}
	var body struct {
		UnderstandingID  string `json:"understanding_id"`
		ID               string `json:"id"`
		AccountableOwner string `json:"accountable_owner"`
		Version          string `json:"version"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := humanOwner(body.AccountableOwner); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.p5.mu.RLock()
	u := s.p5.understandings[tenant][body.UnderstandingID]
	s.p5.mu.RUnlock()
	if u == nil {
		if store, has := s.p5.store.(P5IntelligenceStore); has {
			stored, err := store.GetUnderstanding(r.Context(), tenant, body.UnderstandingID)
			if err == nil {
				u = stored
			}
		}
	}
	if u == nil {
		writeError(w, http.StatusNotFound, "understanding not found")
		return
	}
	draft, err := intelligence.DraftModelWithLLM(r.Context(), u, intelligence.DraftOptions{ID: body.ID, AccountableOwner: body.AccountableOwner, Version: body.Version}, s.p5.llm())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "draft": draft})
		return
	}
	if store, has := s.p5.store.(P5IntelligenceStore); has {
		saved, err := store.SaveModelDraft(r.Context(), *draft)
		if err != nil {
			writeAppError(w, err)
			return
		}
		draft = saved
	}
	s.p5.mu.Lock()
	if s.p5.drafts[tenant] == nil {
		s.p5.drafts[tenant] = map[string]*intelligence.ModelDraft{}
	}
	s.p5.drafts[tenant][draft.ID] = draft
	s.p5.mu.Unlock()
	writeJSON(w, http.StatusCreated, draft)
}

func (s *Server) p5DraftMulti(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.manage")
	if !ok {
		return
	}
	var body struct {
		UnderstandingID  string                         `json:"understanding_id"`
		ID               string                         `json:"id"`
		AccountableOwner string                         `json:"accountable_owner"`
		Version          string                         `json:"version"`
		Entities         []intelligence.DraftEntitySpec `json:"entities"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := humanOwner(body.AccountableOwner); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.p5.mu.RLock()
	u := s.p5.understandings[tenant][body.UnderstandingID]
	s.p5.mu.RUnlock()
	if u == nil {
		if store, has := s.p5.store.(P5IntelligenceStore); has {
			stored, err := store.GetUnderstanding(r.Context(), tenant, body.UnderstandingID)
			if err == nil {
				u = stored
			}
		}
	}
	if u == nil {
		writeError(w, http.StatusNotFound, "understanding not found")
		return
	}
	draft, err := intelligence.DraftModelMulti(u, intelligence.DraftOptions{ID: body.ID, AccountableOwner: body.AccountableOwner, Version: body.Version}, body.Entities)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "draft": draft})
		return
	}
	if store, has := s.p5.store.(P5IntelligenceStore); has {
		saved, err := store.SaveModelDraft(r.Context(), *draft)
		if err != nil {
			writeAppError(w, err)
			return
		}
		draft = saved
	}
	s.p5.mu.Lock()
	if s.p5.drafts[tenant] == nil {
		s.p5.drafts[tenant] = map[string]*intelligence.ModelDraft{}
	}
	s.p5.drafts[tenant][draft.ID] = draft
	s.p5.mu.Unlock()
	writeJSON(w, http.StatusCreated, draft)
}

func (s *Server) p5Drafts(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.read")
	if !ok {
		return
	}
	s.p5.mu.RLock()
	out := []*intelligence.ModelDraft{}
	for _, d := range s.p5.drafts[tenant] {
		out = append(out, d)
	}
	s.p5.mu.RUnlock()
	if store, has := s.p5.store.(P5IntelligenceStore); has {
		stored, err := store.ListModelDrafts(r.Context(), tenant)
		if err == nil {
			for i := range stored {
				out = append(out, &stored[i])
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "drafts": out})
}

func (s *Server) p5DraftGet(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.read")
	if !ok {
		return
	}
	s.p5.mu.RLock()
	d := s.p5.drafts[tenant][r.PathValue("draft")]
	s.p5.mu.RUnlock()
	if d == nil {
		if store, has := s.p5.store.(P5IntelligenceStore); has {
			stored, err := store.GetModelDraft(r.Context(), tenant, r.PathValue("draft"))
			if err == nil && stored != nil {
				writeJSON(w, http.StatusOK, stored)
				return
			}
		}
		writeError(w, http.StatusNotFound, "draft not found")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) p5Analyze(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.analyze")
	if !ok {
		return
	}
	var body struct {
		Objective      operating.Objective `json:"objective"`
		Actual         float64             `json:"actual"`
		Activity       *operating.Activity `json:"activity,omitempty"`
		UnknownResults int                 `json:"unknown_results,omitempty"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	a, err := intelligence.AnalyzeBusiness(intelligence.AnalysisRequest{
		TenantID: tenant, Objective: body.Objective, Actual: body.Actual, Activity: body.Activity, UnknownResults: body.UnknownResults,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) p5Evaluation(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.read")
	if !ok {
		return
	}
	report := intelligence.RunEvaluation()
	s.p5.mu.Lock()
	s.p5.lastEval = &report
	s.p5.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "report": report})
}

func (s *Server) p5Tools(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "intelligence.read")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "tools": s.tools.Names()})
}

func (s *Server) p5Organizations(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.read")
	if !ok {
		return
	}
	if s.p5.store != nil {
		nodes, err := s.p5.store.ListOrganizationNodes(r.Context(), tenant)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "nodes": nodes})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "nodes": s.p5.organizations.List(tenant)})
}

func (s *Server) p5OrganizationAdd(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.manage")
	if !ok {
		return
	}
	var n organization.Node
	if !decodeJSON(w, r, &n) {
		return
	}
	n.TenantID = tenant
	var out organization.Node
	var err error
	if s.p5.store != nil {
		out, err = s.p5.store.AddOrganizationNode(r.Context(), tenant, n)
	} else {
		out, err = s.p5.organizations.Add(n)
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) p5OrganizationGet(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.read")
	if !ok {
		return
	}
	var n organization.Node
	var ok2 bool
	var err error
	if s.p5.store != nil {
		n, ok2, err = s.p5.store.GetOrganizationNode(r.Context(), tenant, r.PathValue("node"))
	} else {
		n, ok2 = s.p5.organizations.Get(tenant, r.PathValue("node"))
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	if !ok2 {
		writeError(w, http.StatusNotFound, "organization node not found")
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) p5OrganizationUpdate(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.manage")
	if !ok {
		return
	}
	var n organization.Node
	if !decodeJSON(w, r, &n) {
		return
	}
	n.TenantID = tenant
	n.ID = r.PathValue("node")
	var out organization.Node
	var err error
	if s.p5.store != nil {
		out, err = s.p5.store.UpdateOrganizationNode(r.Context(), tenant, n)
	} else {
		out, err = s.p5.organizations.Update(tenant, n)
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) p5OrganizationDelete(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.manage")
	if !ok {
		return
	}
	var err error
	if s.p5.store != nil {
		err = s.p5.store.DeleteOrganizationNode(r.Context(), tenant, r.PathValue("node"))
	} else {
		err = s.p5.organizations.Delete(tenant, r.PathValue("node"))
	}
	if err != nil {
		if errors.Is(err, organization.ErrTree) || errors.Is(err, organization.ErrNode) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "node": r.PathValue("node")})
}

func (s *Server) p5OrganizationModel(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.read")
	if !ok {
		return
	}
	tree, err := s.p5OrgTree(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	res, err := tree.ResolveModel(tenant, r.PathValue("node"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) p5OrganizationScope(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.read")
	if !ok {
		return
	}
	tree, err := s.p5OrgTree(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	scope, err := tree.CapabilityScope(tenant, r.PathValue("node"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, scope)
}

func (s *Server) p5OrganizationPolicy(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.read")
	if !ok {
		return
	}
	if s.p5.store == nil {
		writeError(w, http.StatusNotImplemented, "organization policy store is not configured")
		return
	}
	policies, err := s.p5.store.ListOrganizationPolicies(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	for _, policy := range policies {
		if policy.NodeID == r.PathValue("node") {
			writeJSON(w, http.StatusOK, policy)
			return
		}
	}
	writeError(w, http.StatusNotFound, "organization policy not found")
}

func (s *Server) p5PutOrganizationPolicy(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.manage")
	if !ok {
		return
	}
	if s.p5.store == nil {
		writeError(w, http.StatusNotImplemented, "organization policy store is not configured")
		return
	}
	var policy organization.Policy
	if !decodeJSON(w, r, &policy) {
		return
	}
	policy.NodeID = r.PathValue("node")
	stored, err := s.p5.store.PutOrganizationPolicy(r.Context(), tenant, policy)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stored)
}

func (s *Server) p5Devices(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.read")
	if !ok {
		return
	}
	if s.p5.store != nil {
		devices, err := s.p5.store.ListDevices(r.Context(), tenant)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "devices": devices})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "devices": s.p5.devices.List(tenant)})
}

func (s *Server) p5DeviceAdd(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	var d device.Device
	if !decodeJSON(w, r, &d) {
		return
	}
	d.TenantID = tenant
	var out *device.Device
	var err error
	if s.p5.store != nil {
		out, err = s.p5.store.RegisterDevice(r.Context(), tenant, d)
	} else {
		out, err = s.p5.devices.Register(d)
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) p5DeviceGet(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.read")
	if !ok {
		return
	}
	d, ok2, err := s.p5GetDevice(r.Context(), tenant, r.PathValue("device"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	if !ok2 {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) p5DeviceTrust(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	var body struct {
		Trusted bool `json:"trusted"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	var d *device.Device
	var err error
	if s.p5.store != nil {
		d, err = s.p5.store.TrustDevice(r.Context(), tenant, r.PathValue("device"), body.Trusted)
	} else {
		d, err = s.p5.devices.Trust(tenant, r.PathValue("device"), body.Trusted)
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) p5DeviceHeartbeat(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	var d *device.Device
	var err error
	if s.p5.store != nil {
		d, err = s.p5.store.HeartbeatDevice(r.Context(), tenant, r.PathValue("device"))
	} else {
		d, err = s.p5.devices.Heartbeat(tenant, r.PathValue("device"))
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) p5DeviceGrants(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.read")
	if !ok {
		return
	}
	if store, has := s.p5.store.(P5Store); has && store != nil {
		grants, err := store.DeviceOfflineGrants(r.Context(), tenant, r.PathValue("device"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "grants": grants})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "grants": s.p5.grants.Snapshot(tenant, r.PathValue("device"))})
}

func (s *Server) p5DeviceGrant(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	d, ok2, err := s.p5GetDevice(r.Context(), tenant, r.PathValue("device"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	if !ok2 || !d.Trusted {
		writeError(w, http.StatusBadRequest, "device must be registered and trusted before issuing an offline grant")
		return
	}
	var body struct {
		ID         string `json:"id"`
		OperatorID string `json:"operator_id"`
		Capability string `json:"capability"`
		EntityID   string `json:"entity_id"`
		Command    string `json:"command"`
		MaxActions int    `json:"max_actions"`
		ExpiresIn  int    `json:"expires_in_seconds"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.ExpiresIn <= 0 || body.ExpiresIn > 86400 {
		body.ExpiresIn = 3600
	}
	g, err := s.p5.grants.Issue(device.OfflineGrant{
		ID: body.ID, TenantID: tenant, DeviceID: d.ID, OperatorID: body.OperatorID, Capability: body.Capability,
		EntityID: body.EntityID, Command: body.Command, MaxActions: body.MaxActions,
		ExpiresAt: time.Now().UTC().Add(time.Duration(body.ExpiresIn) * time.Second),
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	if store := s.p5.store; store != nil {
		stored, err := store.IssueDeviceOfflineGrant(r.Context(), tenant, *g)
		if err != nil {
			writeAppError(w, err)
			return
		}
		g = stored
	}
	s.p5.mu.Lock()
	if s.p5.agents[tenant] == nil {
		s.p5.agents[tenant] = map[string]*device.LocalAgent{}
	}
	agent := s.p5.agents[tenant][d.ID]
	if agent == nil {
		var err error
		agent, err = device.NewLocalAgent(*d, s.p5.grants.Snapshot(tenant, d.ID), d.ID, g.OperatorID)
		if err != nil {
			s.p5.mu.Unlock()
			writeAppError(w, err)
			return
		}
		s.p5.agents[tenant][d.ID] = agent
	} else {
		agent.AddGrant(*g)
	}
	s.p5.mu.Unlock()
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) p5DeviceGrantRevoke(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	if err := s.p5.grants.Revoke(tenant, r.PathValue("grant")); err != nil {
		writeAppError(w, err)
		return
	}
	if store := s.p5.store; store != nil {
		if err := store.RevokeDeviceOfflineGrant(r.Context(), tenant, r.PathValue("device"), r.PathValue("grant")); err != nil {
			writeAppError(w, err)
			return
		}
	}
	s.p5.mu.Lock()
	if agent := s.p5.agents[tenant][r.PathValue("device")]; agent != nil {
		agent.Revoke(r.PathValue("grant"))
	}
	s.p5.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked", "grant": r.PathValue("grant")})
}

// p5OrganizationMembers lists the people bound to one unit. Node membership is
// tenant-scoped; the node id is part of the path so a caller cannot enumerate
// another unit's roster by accident.
func (s *Server) p5OrganizationMembers(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.read")
	if !ok {
		return
	}
	nodeID := r.PathValue("node")
	members := []organization.Member{}
	if s.p5.store != nil {
		list, err := s.p5.store.ListOrganizationMembers(r.Context(), tenant, nodeID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		members = list
	} else {
		members = s.p5.organizations.ListMembers(tenant, nodeID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "node_id": nodeID, "members": members})
}

func (s *Server) p5OrganizationMemberAdd(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "organization.manage")
	if !ok {
		return
	}
	var body struct {
		MemberID string `json:"member_id"`
		UserID   string `json:"user_id"`
		Name     string `json:"name"`
		Role     string `json:"role"`
		Title    string `json:"title"`
		Active   *bool  `json:"active"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	m := organization.Member{
		TenantID: tenant, MemberID: body.MemberID, NodeID: r.PathValue("node"),
		UserID: body.UserID, Name: body.Name, Role: body.Role, Title: body.Title, Active: true,
	}
	if body.Active != nil {
		m.Active = *body.Active
	}
	var out organization.Member
	var err error
	if s.p5.store != nil {
		out, err = s.p5.store.AddOrganizationMember(r.Context(), tenant, m)
	} else {
		out, err = s.p5.organizations.AddMember(m)
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// p5DeviceChallenge issues a single-use nonce. The device signs it with its
// Ed25519 private key; the server never stores a private key.
func (s *Server) p5DeviceChallenge(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	d, found, err := s.p5GetDevice(r.Context(), tenant, r.PathValue("device"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}
	if !d.Trusted {
		writeError(w, http.StatusForbidden, "device is not trusted")
		return
	}
	if _, err := device.ParsePublicKey(d.PublicKey); err != nil {
		writeError(w, http.StatusConflict, "device has no usable Ed25519 public key")
		return
	}
	code, err := device.NewChallenge()
	if err != nil {
		writeAppError(w, err)
		return
	}
	expires := time.Now().UTC().Add(5 * time.Minute)
	if err := s.issueDeviceChallenge(r.Context(), tenant, d.ID, code, expires); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"device_id": d.ID, "challenge": code, "expires_at": expires, "algorithm": "ed25519",
	})
}

func (s *Server) issueDeviceChallenge(ctx context.Context, tenant, deviceID, code string, expires time.Time) error {
	if s.p5.store != nil {
		return s.p5.store.IssueDeviceChallenge(ctx, tenant, deviceID, code, expires)
	}
	s.p5.mu.Lock()
	defer s.p5.mu.Unlock()
	if s.p5.challenges[tenant] == nil {
		s.p5.challenges[tenant] = map[string]*deviceChallenge{}
	}
	s.p5.challenges[tenant][deviceID] = &deviceChallenge{Code: code, Expires: expires}
	return nil
}

func (s *Server) consumeDeviceChallenge(ctx context.Context, tenant, deviceID, code string) error {
	if s.p5.store != nil {
		return s.p5.store.ConsumeDeviceChallenge(ctx, tenant, deviceID, code, time.Now().UTC())
	}
	s.p5.mu.Lock()
	defer s.p5.mu.Unlock()
	c := s.p5.challenges[tenant][deviceID]
	if c == nil || c.Code != code || c.Used || !time.Now().UTC().Before(c.Expires) {
		return errors.New("challenge is unknown, expired or already used")
	}
	c.Used = true
	return nil
}

func (s *Server) p5DeviceOfflineExecute(w http.ResponseWriter, r *http.Request) {
	tenant, actor, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	var body struct {
		Action          device.LocalAction `json:"action"`
		SimulateFailure bool               `json:"simulate_failure"`
		// Signed actions carry the server nonce and the Ed25519 signature over
		// device.ActionMessage. Legacy unsigned calls are only accepted when the
		// deployment has not turned signature enforcement on.
		Challenge string `json:"challenge"`
		Signature string `json:"signature"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Action.ID == "" {
		writeError(w, http.StatusBadRequest, "action id is required")
		return
	}
	if body.Action.OperatorID == "" {
		body.Action.OperatorID = actor
	}
	d, found, err := s.p5GetDevice(r.Context(), tenant, r.PathValue("device"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	mode := "protocol_rehearsal"
	// A device provisioned with a real Ed25519 key must sign, even when the
	// deployment-wide switch is off; legacy/rehearsal devices without a usable
	// key still work until EOI_REQUIRE_DEVICE_SIGNATURE is turned on.
	var deviceKey ed25519.PublicKey
	hasDeviceKey := false
	if found {
		if key, keyErr := device.ParsePublicKey(d.PublicKey); keyErr == nil {
			deviceKey, hasDeviceKey = key, true
		}
	}
	if s.requireDeviceSignature || hasDeviceKey || body.Signature != "" || body.Challenge != "" {
		if !found {
			writeError(w, http.StatusNotFound, "device not found")
			return
		}
		if !d.Trusted {
			writeError(w, http.StatusForbidden, "device is not trusted")
			return
		}
		if body.Signature == "" || body.Challenge == "" {
			writeError(w, http.StatusUnauthorized, "device signature and challenge are required")
			return
		}
		if !hasDeviceKey {
			writeError(w, http.StatusConflict, "device has no usable Ed25519 public key")
			return
		}
		if err := device.VerifyAction(deviceKey, d.ID, body.Challenge, body.Action, body.Signature); err != nil {
			writeError(w, http.StatusForbidden, err.Error())
			return
		}
		if err := s.consumeDeviceChallenge(r.Context(), tenant, d.ID, body.Challenge); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		mode = "verified"
	}
	s.p5.mu.Lock()
	agent := s.p5.agents[tenant][r.PathValue("device")]
	s.p5.mu.Unlock()
	if agent == nil {
		if !found {
			writeError(w, http.StatusNotFound, "device not found")
			return
		}
		agent, err = device.NewLocalAgent(*d, s.p5.grants.Snapshot(tenant, d.ID), d.ID, body.Action.OperatorID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		s.p5.mu.Lock()
		if s.p5.agents[tenant] == nil {
			s.p5.agents[tenant] = map[string]*device.LocalAgent{}
		}
		if existing := s.p5.agents[tenant][d.ID]; existing != nil {
			agent = existing
		} else {
			s.p5.agents[tenant][d.ID] = agent
		}
		s.p5.mu.Unlock()
	}
	exec := func(action device.LocalAction) (map[string]any, error) {
		if body.SimulateFailure {
			return nil, errors.New("simulated device timeout")
		}
		return map[string]any{"accepted": true, "action_id": action.ID, "device_id": action.DeviceID}, nil
	}
	result := agent.Execute(body.Action, exec, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"mode": mode, "result": result, "outbox": agent.Outbox()})
}

func (s *Server) p5DeviceOfflineSync(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	s.p5.mu.RLock()
	agent := s.p5.agents[tenant][r.PathValue("device")]
	s.p5.mu.RUnlock()
	results := []device.LocalResult{}
	if agent != nil {
		results = agent.Outbox()
	}
	acks := s.p5.sync.Apply(results)
	if store := s.p5.store; store != nil {
		bundle, err := store.SyncDevice(r.Context(), tenant, r.PathValue("device"), results)
		if err != nil {
			writeAppError(w, err)
			return
		}
		bundle["acks"] = acks
		writeJSON(w, http.StatusOK, bundle)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "acks": acks, "outbox": results})
}

func (s *Server) p5DeviceOutboxAppend(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.manage")
	if !ok {
		return
	}
	store := s.p5.store
	if store == nil {
		writeError(w, http.StatusNotImplemented, "persistent device outbox is not configured")
		return
	}
	var body struct {
		Kind    string `json:"kind"`
		Payload any    `json:"payload"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	seq, err := store.AppendDeviceOutbox(r.Context(), tenant, r.PathValue("device"), body.Kind, body.Payload)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"tenant_id": tenant, "device_id": r.PathValue("device"), "seq": seq})
}

func (s *Server) p5DeviceOfflineState(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "device.read")
	if !ok {
		return
	}
	if s.p5.store == nil {
		writeError(w, http.StatusNotImplemented, "persistent device state is not configured")
		return
	}
	state, err := s.p5.store.DeviceOfflineState(r.Context(), tenant, r.PathValue("device"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) p5NetworkVisible(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "capability.network.read")
	if !ok {
		return
	}
	if s.p5.store != nil {
		view, err := s.p5.store.ListVisibleOffers(r.Context(), tenant, time.Now().UTC())
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
		return
	}
	writeJSON(w, http.StatusOK, s.p5.network.Visible(tenant, time.Now().UTC()))
}

func (s *Server) p5NetworkPublish(w http.ResponseWriter, r *http.Request) {
	tenant, actor, ok := s.p5auth(w, r, "capability.network.manage")
	if !ok {
		return
	}
	var o capability.NetworkOffer
	if !decodeJSON(w, r, &o) {
		return
	}
	o.OwnerTenant = tenant
	if o.Status == "" {
		o.Status = "published"
	}
	var out *capability.NetworkOffer
	var err error
	if s.p5.store != nil {
		out, err = s.p5.store.PublishNetworkOffer(r.Context(), o)
	} else {
		out, err = s.p5.network.Publish(o)
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"offer": out, "published_by": actor})
}

func (s *Server) p5NetworkGet(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "capability.network.read")
	if !ok {
		return
	}
	var o capability.NetworkOffer
	var visible bool
	var err error
	if s.p5.store != nil {
		o, visible, err = s.p5.store.GetVisibleOffer(r.Context(), tenant, r.PathValue("offer"), time.Now().UTC())
	} else {
		o, visible = s.p5.network.Get(tenant, r.PathValue("offer"), time.Now().UTC())
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	if !visible {
		writeError(w, http.StatusForbidden, "offer is not shared with this tenant")
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) p5NetworkShare(w http.ResponseWriter, r *http.Request) {
	tenant, actor, ok := s.p5auth(w, r, "capability.network.manage")
	if !ok {
		return
	}
	var body struct {
		ToTenant         string `json:"to_tenant"`
		ExpiresInMinutes int    `json:"expires_in_minutes"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	var expires time.Time
	if body.ExpiresInMinutes > 0 {
		expires = time.Now().UTC().Add(time.Duration(body.ExpiresInMinutes) * time.Minute)
	}
	var share *capability.Share
	var err error
	if s.p5.store != nil {
		share, err = s.p5.store.ShareNetworkOffer(r.Context(), r.PathValue("offer"), tenant, body.ToTenant, actor, expires)
	} else {
		share, err = s.p5.network.Share(r.PathValue("offer"), tenant, body.ToTenant, actor, expires)
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, share)
}

func (s *Server) p5NetworkRevoke(w http.ResponseWriter, r *http.Request) {
	tenant, _, ok := s.p5auth(w, r, "capability.network.manage")
	if !ok {
		return
	}
	var err error
	if s.p5.store != nil {
		err = s.p5.store.RevokeNetworkShare(r.Context(), r.PathValue("offer"), tenant, r.PathValue("viewer"))
	} else {
		err = s.p5.network.RevokeShare(r.PathValue("offer"), tenant, r.PathValue("viewer"))
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func humanOwner(raw string) error {
	return intelligence.ValidateAccountableOwner(raw)
}
