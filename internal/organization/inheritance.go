package organization

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Ancestors returns the node's parent chain from immediate parent to root.
func (t *Tree) Ancestors(tenant, nodeID string) []Node {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := []Node{}
	seen := map[string]bool{}
	current := nodeID
	for current != "" {
		node, ok := t.nodes[tenant][current]
		if !ok || seen[current] {
			break
		}
		seen[current] = true
		out = append(out, node)
		current = node.ParentID
	}
	return out
}

// EffectivePolicy applies parent policy to a child. A child can narrow but
// never widen its parent's constraints: allowed lists intersect, denied lists
// union, and numeric ceilings take the smaller value.
func (t *Tree) EffectivePolicy(tenant, nodeID string, own Policy) Policy {
	chain := t.Ancestors(tenant, nodeID)
	out := own
	out.TenantID, out.NodeID = tenant, nodeID
	for _, node := range chain {
		parent := Policy{}
		if p, ok := t.policyFor(node.ID); ok {
			parent = p
		}
		out = narrowPolicy(out, parent)
	}
	return out
}

// policyFor is intentionally a small indirection: the PG store can populate
// policies through SetPolicy without the tree owning a second policy map.
func (t *Tree) policyFor(nodeID string) (Policy, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	p, ok := t.policies[nodeID]
	return p, ok
}

// SetPolicy records a node's own policy. It is not inherited until read through
// EffectivePolicy, so the stored value stays the local decision.
func (t *Tree) SetPolicy(p Policy) error {
	if strings.TrimSpace(p.TenantID) == "" || strings.TrimSpace(p.NodeID) == "" {
		return fmt.Errorf("%w: policy tenant and node are required", ErrNode)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.nodes[p.TenantID][p.NodeID]; !ok {
		return fmt.Errorf("%w: node %s does not exist", ErrTree, p.NodeID)
	}
	if t.policies == nil {
		t.policies = map[string]Policy{}
	}
	p.UpdatedAt = time.Now().UTC()
	t.policies[p.NodeID] = p
	return nil
}

func narrowPolicy(child, parent Policy) Policy {
	if len(parent.AllowedCapabilities) > 0 {
		if len(child.AllowedCapabilities) == 0 {
			child.AllowedCapabilities = append([]string{}, parent.AllowedCapabilities...)
		} else {
			child.AllowedCapabilities = intersection(child.AllowedCapabilities, parent.AllowedCapabilities)
		}
	}
	child.DeniedPermissions = union(child.DeniedPermissions, parent.DeniedPermissions)
	if len(parent.AllowedDataClasses) > 0 {
		if len(child.AllowedDataClasses) == 0 {
			child.AllowedDataClasses = append([]string{}, parent.AllowedDataClasses...)
		} else {
			child.AllowedDataClasses = intersection(child.AllowedDataClasses, parent.AllowedDataClasses)
		}
	}
	if len(parent.Environments) > 0 {
		if len(child.Environments) == 0 {
			child.Environments = append([]string{}, parent.Environments...)
		} else {
			child.Environments = intersection(child.Environments, parent.Environments)
		}
	}
	child.MaxConcurrentSessions = minPositive(child.MaxConcurrentSessions, parent.MaxConcurrentSessions)
	child.MaxDailyCalls = minPositive(child.MaxDailyCalls, parent.MaxDailyCalls)
	child.MaxAmountCents = minPositive64(child.MaxAmountCents, parent.MaxAmountCents)
	return child
}

// EffectiveRole returns the highest role the member holds on the path from the
// member's node to the root. A parent manager therefore has authority over a
// child node, while a child manager cannot escalate upward.
func (t *Tree) EffectiveRole(tenant, memberID string) (string, error) {
	member, ok := t.GetMember(tenant, memberID)
	if !ok || !member.Active {
		return "", fmt.Errorf("%w: active member %s not found", ErrTree, memberID)
	}
	best := member.Role
	rank := map[string]int{"viewer": 1, "member": 2, "manager": 3, "admin": 4, "owner": 5}
	for _, node := range t.Ancestors(tenant, member.NodeID) {
		for _, other := range t.ListMembers(tenant, node.ID) {
			if other.Active && other.Role != "" && rank[other.Role] > rank[best] {
				best = other.Role
			}
		}
	}
	return best, nil
}

// HasAuthorityOver answers whether a member's inherited role covers a target
// node. It is the only supported way to cross a node boundary.
func (t *Tree) HasAuthorityOver(tenant, memberID, targetNode string) bool {
	member, ok := t.GetMember(tenant, memberID)
	if !ok || !member.Active {
		return false
	}
	role, err := t.EffectiveRole(tenant, memberID)
	if err != nil {
		return false
	}
	if role == "owner" || role == "admin" {
		return true
	}
	for _, node := range t.Ancestors(tenant, targetNode) {
		if node.ID == member.NodeID {
			return role == "manager"
		}
	}
	return false
}

func intersection(a, b []string) []string {
	allowed := map[string]bool{}
	for _, value := range b {
		allowed[value] = true
	}
	out := []string{}
	for _, value := range a {
		if allowed[value] {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range append(append([]string{}, a...), b...) {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func minPositive(a, b int) int {
	if a == 0 {
		return b
	}
	if b == 0 || a < b {
		return a
	}
	return b
}

func minPositive64(a, b int64) int64 {
	if a == 0 {
		return b
	}
	if b == 0 || a < b {
		return a
	}
	return b
}
