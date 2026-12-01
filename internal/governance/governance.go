package governance

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type Identity struct {
	TenantID string   `json:"tenant_id"`
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Roles    []string `json:"roles"`
}

type Decision struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
	Policy  string `json:"policy,omitempty"`
}

type PolicyRule struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Effect       string   `json:"effect"`
	Roles        []string `json:"roles"`
	Permissions  []string `json:"permissions"`
	Risk         string   `json:"risk"`
	DataClasses  []string `json:"data_classes"`
	MinTrust     int      `json:"min_trust"`
	Environments []string `json:"environments"`
}

type PolicyInput struct {
	Permission  string
	Resource    string
	Risk        string
	Environment string
	DataClasses []string
	Trust       int
}

type PolicyEngine struct {
	mu    sync.RWMutex
	rules []PolicyRule
}

func NewPolicyEngine(rules ...PolicyRule) *PolicyEngine {
	return &PolicyEngine{rules: append([]PolicyRule(nil), rules...)}
}

func (p *PolicyEngine) Put(rule PolicyRule) error {
	if rule.ID == "" || rule.Name == "" {
		return fmt.Errorf("policy id and name are required")
	}
	if rule.Effect != "allow" && rule.Effect != "deny" {
		return fmt.Errorf("policy effect must be allow or deny")
	}
	if rule.MinTrust < 0 || rule.MinTrust > 100 {
		return fmt.Errorf("policy min_trust must be 0..100")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.rules {
		if p.rules[i].ID == rule.ID {
			p.rules[i] = rule
			return nil
		}
	}
	p.rules = append(p.rules, rule)
	return nil
}

func (p *PolicyEngine) Rules() []PolicyRule {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]PolicyRule, len(p.rules))
	copy(out, p.rules)
	return out
}

func (p *PolicyEngine) Decide(id Identity, in PolicyInput) Decision {
	p.mu.RLock()
	rules := append([]PolicyRule(nil), p.rules...)
	p.mu.RUnlock()
	var allow *PolicyRule
	for i := range rules {
		rule := rules[i]
		if !policyMatches(id, rule, in) {
			continue
		}
		if rule.Effect == "deny" {
			return Decision{Allowed: false, Reason: "policy deny: " + rule.Name, Policy: rule.ID}
		}
		if allow == nil {
			allow = &rule
		}
	}
	if allow != nil {
		return Decision{Allowed: true, Reason: "policy allow: " + allow.Name, Policy: allow.ID}
	}
	// Backward-compatible default: if no allow policy exists, the role catalog
	// remains authoritative. If allow rules exist but none matched, fail closed.
	for _, rule := range rules {
		if rule.Effect == "allow" {
			return Decision{Allowed: false, Reason: "no matching allow policy"}
		}
	}
	return Decision{Allowed: true, Reason: "no policy restriction"}
}

func policyMatches(id Identity, rule PolicyRule, in PolicyInput) bool {
	if rule.MinTrust > in.Trust {
		return false
	}
	if len(rule.Permissions) > 0 && !contains(rule.Permissions, in.Permission) {
		return false
	}
	if len(rule.Roles) > 0 && !intersects(rule.Roles, id.Roles) {
		return false
	}
	if rule.Risk != "" && riskRank(in.Risk) < riskRank(rule.Risk) {
		return false
	}
	if len(rule.Environments) > 0 && in.Environment != "" && !contains(rule.Environments, in.Environment) {
		return false
	}
	if len(rule.DataClasses) > 0 {
		for _, class := range rule.DataClasses {
			if !contains(in.DataClasses, class) {
				return false
			}
		}
	}
	return true
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func intersects(a, b []string) bool {
	for _, x := range a {
		if contains(b, x) {
			return true
		}
	}
	return false
}

func riskRank(risk string) int {
	switch risk {
	case "R1":
		return 1
	case "R2":
		return 2
	case "R3":
		return 3
	case "R4":
		return 4
	default:
		return 0
	}
}

type Engine struct {
	mu    sync.RWMutex
	perms map[string]map[string]bool
}

func New() *Engine {
	return &Engine{perms: map[string]map[string]bool{}}
}

func (e *Engine) Allow(role, permission string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.perms[role] == nil {
		e.perms[role] = map[string]bool{}
	}
	e.perms[role][permission] = true
}

func (e *Engine) Decide(id Identity, permission string) Decision {
	if permission == "" {
		return Decision{Allowed: false, Reason: "empty permission"}
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, role := range id.Roles {
		if e.perms[role][permission] {
			return Decision{Allowed: true, Reason: "role " + role}
		}
	}
	return Decision{Allowed: false, Reason: "no role grants " + permission}
}

type Approval struct {
	ID         string `json:"id"`
	TenantID   string `json:"tenant_id,omitempty"`
	Subject    string `json:"subject"`
	Permission string `json:"permission"`
	ApproverID string `json:"approver_id"`
	Approved   bool   `json:"approved"`
}

type ApprovalStore struct {
	mu    sync.RWMutex
	items map[string]Approval
}

func NewApprovalStore() *ApprovalStore {
	return &ApprovalStore{items: map[string]Approval{}}
}

func (s *ApprovalStore) Add(a Approval) error {
	if a.ID == "" || a.TenantID == "" || a.Subject == "" || a.Permission == "" || a.ApproverID == "" {
		return fmt.Errorf("approval id, tenant, subject, permission and approver are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[a.ID]; ok {
		return fmt.Errorf("duplicate approval %s", a.ID)
	}
	s.items[a.ID] = a
	return nil
}

func (s *ApprovalStore) Valid(tenantID, subject, permission string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.items {
		if a.Approved && a.TenantID == tenantID && a.Subject == subject && a.Permission == permission {
			return true
		}
	}
	return false
}

func CheckDelegation(delegator Identity, permitted map[string]bool, requested []string) error {
	if delegator.ID == "" || len(requested) == 0 {
		return fmt.Errorf("delegator and requested permissions are required")
	}
	for _, p := range requested {
		if !permitted[p] {
			return fmt.Errorf("delegation exceeds delegator permission %s", p)
		}
	}
	return nil
}

type AuditEntry struct {
	Seq      int       `json:"seq"`
	TenantID string    `json:"tenant_id"`
	ActorID  string    `json:"actor_id"`
	Action   string    `json:"action"`
	Subject  string    `json:"subject"`
	Result   string    `json:"result"`
	PrevHash string    `json:"prev_hash"`
	Hash     string    `json:"hash"`
	At       time.Time `json:"at"`
}

type AuditLog struct {
	mu      sync.Mutex
	entries []AuditEntry
}

func NewAuditLog() *AuditLog { return &AuditLog{} }

func (l *AuditLog) Append(e AuditEntry) AuditEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	e.Seq = len(l.entries) + 1
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	if len(l.entries) > 0 {
		e.PrevHash = l.entries[len(l.entries)-1].Hash
	}
	e.Hash = entryHash(e)
	l.entries = append(l.entries, e)
	return e
}

func (l *AuditLog) Verify() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := ""
	for i, e := range l.entries {
		if e.Seq != i+1 || e.PrevHash != prev || e.Hash != entryHash(e) {
			return false
		}
		prev = e.Hash
	}
	return true
}

func (l *AuditLog) Entries() []AuditEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]AuditEntry, len(l.entries))
	copy(out, l.entries)
	return out
}

func entryHash(e AuditEntry) string {
	return EntryHash(e)
}

func EntryHash(e AuditEntry) string {
	payload := fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s", e.Seq, e.TenantID, e.ActorID, e.Action, e.Subject, e.Result, e.PrevHash)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}
