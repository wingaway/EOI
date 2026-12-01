package organization

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNode      = errors.New("invalid organization node")
	ErrTree      = errors.New("organization tree error")
	ErrCrossTree = errors.New("cross-organization access denied")
)

// Node is one organization in a tenant's ownership tree. A node may inherit
// its parent's model package and capabilities, but inheritance never crosses
// a tenant boundary.
type Node struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenant_id"`
	Name           string    `json:"name"`
	ParentID       string    `json:"parent_id,omitempty"`
	Kind           string    `json:"kind"`
	ModelPackageID string    `json:"model_package_id,omitempty"`
	Capabilities   []string  `json:"capabilities,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type ModelResolution struct {
	NodeID         string   `json:"node_id"`
	ModelPackageID string   `json:"model_package_id"`
	InheritedFrom  string   `json:"inherited_from,omitempty"`
	Chain          []string `json:"chain"`
}

// Policy is the execution policy for one organization node. Empty allow lists
// mean "no additional restriction"; non-empty lists are hard constraints.
type Policy struct {
	TenantID              string    `json:"tenant_id,omitempty"`
	NodeID                string    `json:"node_id"`
	AllowedCapabilities   []string  `json:"allowed_capabilities,omitempty"`
	DeniedPermissions     []string  `json:"denied_permissions,omitempty"`
	MaxConcurrentSessions int       `json:"max_concurrent_sessions,omitempty"`
	MaxDailyCalls         int       `json:"max_daily_calls,omitempty"`
	MaxAmountCents        int64     `json:"max_amount_cents,omitempty"`
	AllowedDataClasses    []string  `json:"allowed_data_classes,omitempty"`
	Environments          []string  `json:"environments,omitempty"`
	UpdatedAt             time.Time `json:"updated_at,omitempty"`
}

// Tree is a tenant-isolated ownership tree. It is intentionally not a global
// directory: listing nodes requires the tenant id, so one tenant cannot
// enumerate another tenant's structure.
type Tree struct {
	mu       sync.RWMutex
	nodes    map[string]map[string]Node   // tenant -> node id -> node
	members  map[string]map[string]Member // tenant -> member id -> member
	policies map[string]Policy            // node id -> local policy
}

func NewTree() *Tree {
	return &Tree{nodes: map[string]map[string]Node{}, members: map[string]map[string]Member{}, policies: map[string]Policy{}}
}

// NewTreeFromNodes rebuilds a tree from persisted rows. It is used by the PG
// store so validation, inheritance and cycle checks stay in one place.
func NewTreeFromNodes(nodes []Node) *Tree {
	t := NewTree()
	for _, n := range nodes {
		if t.nodes[n.TenantID] == nil {
			t.nodes[n.TenantID] = map[string]Node{}
		}
		t.nodes[n.TenantID][n.ID] = n
	}
	return t
}

// AddMember registers a person under an existing node. Membership is
// tenant-scoped and must point at a node in the same tree.
func (t *Tree) AddMember(m Member) (Member, error) {
	m, err := ValidateMember(m)
	if err != nil {
		return Member{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.nodes[m.TenantID][m.NodeID]; !ok {
		return Member{}, fmt.Errorf("%w: node %s does not exist in tenant", ErrTree, m.NodeID)
	}
	if t.members[m.TenantID] == nil {
		t.members[m.TenantID] = map[string]Member{}
	}
	now := time.Now().UTC()
	if existing, ok := t.members[m.TenantID][m.MemberID]; ok {
		m.CreatedAt = existing.CreatedAt
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now
	}
	m.UpdatedAt = now
	t.members[m.TenantID][m.MemberID] = m
	return m, nil
}

// ListMembers returns members for a tenant, optionally filtered by node.
func (t *Tree) ListMembers(tenant, nodeID string) []Member {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := []Member{}
	for _, m := range t.members[tenant] {
		if nodeID != "" && m.NodeID != nodeID {
			continue
		}
		out = append(out, m)
	}
	return out
}

// GetMember looks a member up without allowing cross-tenant enumeration.
func (t *Tree) GetMember(tenant, memberID string) (Member, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	m, ok := t.members[tenant][memberID]
	return m, ok
}

// MemberForUser resolves an OIDC/SCIM user to their active membership. A user
// may only act as the organization identity recorded here.
func (t *Tree) MemberForUser(tenant, userID string) (Member, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, m := range t.members[tenant] {
		if m.UserID == userID && m.Active {
			return m, true
		}
	}
	return Member{}, false
}

func (t *Tree) Add(n Node) (Node, error) {
	if strings.TrimSpace(n.ID) == "" || strings.TrimSpace(n.TenantID) == "" || strings.TrimSpace(n.Name) == "" {
		return Node{}, fmt.Errorf("%w: id, tenant and name are required", ErrNode)
	}
	if n.Kind == "" {
		n.Kind = "business_unit"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.nodes[n.TenantID] == nil {
		t.nodes[n.TenantID] = map[string]Node{}
	}
	if _, exists := t.nodes[n.TenantID][n.ID]; exists {
		return Node{}, fmt.Errorf("%w: node %s already exists", ErrTree, n.ID)
	}
	if n.ParentID != "" {
		parent, ok := t.nodes[n.TenantID][n.ParentID]
		if !ok {
			return Node{}, fmt.Errorf("%w: parent %s does not exist in tenant", ErrTree, n.ParentID)
		}
		if parent.TenantID != n.TenantID {
			return Node{}, ErrCrossTree
		}
		if t.wouldCycle(n.TenantID, n.ParentID, n.ID) {
			return Node{}, fmt.Errorf("%w: parent edge creates a cycle", ErrTree)
		}
	}
	n.CreatedAt = time.Now().UTC()
	t.nodes[n.TenantID][n.ID] = n
	return n, nil
}

func (t *Tree) wouldCycle(tenant, start, newID string) bool {
	seen := map[string]bool{}
	for cur := start; cur != ""; {
		if cur == newID || seen[cur] {
			return true
		}
		seen[cur] = true
		n, ok := t.nodes[tenant][cur]
		if !ok {
			return false
		}
		cur = n.ParentID
	}
	return false
}

func (t *Tree) Get(tenant, id string) (Node, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	n, ok := t.nodes[tenant][id]
	return n, ok
}

// Update changes a node's name, kind, model package or capabilities. Parent
// changes are rejected here because reparenting needs an explicit migration
// decision, not a silent tree mutation.
func (t *Tree) Update(tenant string, n Node) (Node, error) {
	if n.ID == "" || n.TenantID != tenant || n.Name == "" {
		return Node{}, fmt.Errorf("%w: tenant, id and name are required", ErrNode)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	existing, ok := t.nodes[tenant][n.ID]
	if !ok {
		return Node{}, fmt.Errorf("%w: node %s not found", ErrTree, n.ID)
	}
	if n.ParentID != existing.ParentID {
		return Node{}, fmt.Errorf("%w: reparenting requires a migration workflow", ErrTree)
	}
	if n.Kind == "" {
		n.Kind = existing.Kind
	}
	n.CreatedAt = existing.CreatedAt
	t.nodes[tenant][n.ID] = n
	return n, nil
}

// Delete removes a leaf node only. Deleting a parent with children would
// orphan inherited models and capabilities, so it is rejected.
func (t *Tree) Delete(tenant, id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.nodes[tenant][id]; !ok {
		return fmt.Errorf("%w: node %s not found", ErrTree, id)
	}
	for _, child := range t.nodes[tenant] {
		if child.ParentID == id {
			return fmt.Errorf("%w: node %s has children", ErrTree, id)
		}
	}
	delete(t.nodes[tenant], id)
	return nil
}

func (t *Tree) List(tenant string) []Node {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]Node, 0, len(t.nodes[tenant]))
	for _, n := range t.nodes[tenant] {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (t *Tree) Children(tenant, parentID string) []Node {
	all := t.List(tenant)
	out := []Node{}
	for _, n := range all {
		if n.ParentID == parentID {
			out = append(out, n)
		}
	}
	return out
}

// Chain returns the ancestor path from root to the node. It never returns
// nodes from another tenant, and a missing parent invalidates the path.
func (t *Tree) Chain(tenant, id string) ([]Node, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	nodes, ok := t.nodes[tenant]
	if !ok {
		return nil, fmt.Errorf("%w: tenant %s has no tree", ErrTree, tenant)
	}
	var out []Node
	seen := map[string]bool{}
	for cur := id; cur != ""; {
		if seen[cur] {
			return nil, fmt.Errorf("%w: cycle at %s", ErrTree, cur)
		}
		seen[cur] = true
		n, ok := nodes[cur]
		if !ok {
			return nil, fmt.Errorf("%w: node %s not found", ErrTree, cur)
		}
		out = append(out, n)
		cur = n.ParentID
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// ResolveModel returns the nearest explicit model package on the ancestor
// chain. A child may override a parent; otherwise it inherits.
func (t *Tree) ResolveModel(tenant, id string) (ModelResolution, error) {
	chain, err := t.Chain(tenant, id)
	if err != nil {
		return ModelResolution{}, err
	}
	res := ModelResolution{NodeID: id}
	for _, n := range chain {
		res.Chain = append(res.Chain, n.ID)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if chain[i].ModelPackageID != "" {
			res.ModelPackageID = chain[i].ModelPackageID
			if chain[i].ID != id {
				res.InheritedFrom = chain[i].ID
			}
			return res, nil
		}
	}
	return res, fmt.Errorf("%w: node %s has no model package on its chain", ErrTree, id)
}

// CapabilityScope is the visibility boundary for a node. It includes its own
// capabilities and those inherited from ancestors, never siblings.
type CapabilityScope struct {
	NodeID       string   `json:"node_id"`
	Capabilities []string `json:"capabilities"`
	Chain        []string `json:"chain"`
}

func (t *Tree) CapabilityScope(tenant, id string) (CapabilityScope, error) {
	chain, err := t.Chain(tenant, id)
	if err != nil {
		return CapabilityScope{}, err
	}
	seen := map[string]bool{}
	out := CapabilityScope{NodeID: id}
	for _, n := range chain {
		out.Chain = append(out.Chain, n.ID)
		for _, c := range n.Capabilities {
			if c == "" || seen[c] {
				continue
			}
			seen[c] = true
			out.Capabilities = append(out.Capabilities, c)
		}
	}
	sort.Strings(out.Capabilities)
	return out, nil
}

// CanAccess enforces that a node can only see itself, its ancestors and its
// descendants. Sibling and cross-tenant reads are denied.
func (t *Tree) CanAccess(tenant, from, target string) bool {
	fromChain, err := t.Chain(tenant, from)
	if err != nil {
		return false
	}
	for _, n := range fromChain {
		if n.ID == target {
			return true
		}
	}
	targetChain, err := t.Chain(tenant, target)
	if err != nil {
		return false
	}
	for _, n := range targetChain {
		if n.ID == from {
			return true
		}
	}
	return false
}
