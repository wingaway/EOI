package device

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrDevice = errors.New("invalid device")
	ErrGrant  = errors.New("invalid offline grant")
	ErrAction = errors.New("device action rejected")
)

type Device struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	Name         string    `json:"name"`
	Kind         string    `json:"kind"`
	PublicKey    string    `json:"public_key"`
	Fingerprint  string    `json:"fingerprint"`
	Capabilities []string  `json:"capabilities,omitempty"`
	Challenge    string    `json:"challenge,omitempty"`
	ChallengeAt  time.Time `json:"challenge_at,omitempty"`
	// ChallengeExpiresAt / ChallengeUsed make the challenge a real nonce: a
	// signature is accepted once, before it expires, and never twice.
	ChallengeExpiresAt time.Time    `json:"challenge_expires_at,omitempty"`
	ChallengeUsed      bool         `json:"challenge_used,omitempty"`
	Trusted            bool         `json:"trusted"`
	TrustLevel         string       `json:"trust_level,omitempty"` // hardware, os, software
	Attestation        *Attestation `json:"attestation,omitempty"`
	Status             string       `json:"status"`
	LastHeartbeat      time.Time    `json:"last_heartbeat,omitempty"`
	CreatedAt          time.Time    `json:"created_at"`
}

type Registry struct {
	mu      sync.RWMutex
	devices map[string]map[string]*Device
}

func NewRegistry() *Registry {
	return &Registry{devices: map[string]map[string]*Device{}}
}

// NewRegistryFromDevices rebuilds the registry from persisted rows so the
// registration and trust rules remain shared between memory and PG stores.
func NewRegistryFromDevices(devices []Device) *Registry {
	r := NewRegistry()
	for i := range devices {
		d := devices[i]
		if r.devices[d.TenantID] == nil {
			r.devices[d.TenantID] = map[string]*Device{}
		}
		r.devices[d.TenantID][d.ID] = &d
	}
	return r
}

func (r *Registry) Register(d Device) (*Device, error) {
	if strings.TrimSpace(d.ID) == "" || strings.TrimSpace(d.TenantID) == "" || strings.TrimSpace(d.Name) == "" {
		return nil, fmt.Errorf("%w: id, tenant and name are required", ErrDevice)
	}
	if strings.TrimSpace(d.PublicKey) == "" {
		return nil, fmt.Errorf("%w: public key is required", ErrDevice)
	}
	if d.Kind == "" {
		d.Kind = "edge_agent"
	}
	sum := sha256.Sum256([]byte(d.PublicKey))
	d.Fingerprint = hex.EncodeToString(sum[:])
	d.Status = "registered"
	d.CreatedAt = time.Now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.devices[d.TenantID] == nil {
		r.devices[d.TenantID] = map[string]*Device{}
	}
	if _, ok := r.devices[d.TenantID][d.ID]; ok {
		return nil, fmt.Errorf("%w: device %s already registered", ErrDevice, d.ID)
	}
	copy := d
	r.devices[d.TenantID][d.ID] = &copy
	return &copy, nil
}

func (r *Registry) Trust(tenant, id string, trusted bool) (*Device, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.devices[tenant][id]
	if !ok {
		return nil, fmt.Errorf("%w: device %s not found", ErrDevice, id)
	}
	d.Trusted = trusted
	if trusted {
		d.Status = "trusted"
	} else {
		d.Status = "untrusted"
	}
	copy := *d
	return &copy, nil
}

func (r *Registry) Heartbeat(tenant, id string) (*Device, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.devices[tenant][id]
	if !ok {
		return nil, fmt.Errorf("%w: device %s not found", ErrDevice, id)
	}
	if !d.Trusted {
		return nil, fmt.Errorf("%w: device %s is not trusted", ErrDevice, id)
	}
	d.LastHeartbeat = time.Now().UTC()
	d.Status = "online"
	copy := *d
	return &copy, nil
}

func (r *Registry) Get(tenant, id string) (*Device, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.devices[tenant][id]
	if !ok {
		return nil, false
	}
	copy := *d
	return &copy, true
}

func (r *Registry) List(tenant string) []Device {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []Device{}
	for _, d := range r.devices[tenant] {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// OfflineGrant is authorization issued while online. It carries a hard expiry
// and action budget so an offline device cannot create or extend authority.
type OfflineGrant struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id"`
	DeviceID   string    `json:"device_id"`
	OperatorID string    `json:"operator_id"`
	Capability string    `json:"capability"`
	EntityID   string    `json:"entity_id,omitempty"`
	Command    string    `json:"command"`
	MaxActions int       `json:"max_actions"`
	Used       int       `json:"used"`
	Revoked    bool      `json:"revoked"`
	ExpiresAt  time.Time `json:"expires_at"`
	IssuedAt   time.Time `json:"issued_at"`
}

type Issuer struct {
	mu     sync.Mutex
	grants map[string]map[string]OfflineGrant
}

func NewIssuer() *Issuer {
	return &Issuer{grants: map[string]map[string]OfflineGrant{}}
}

func (i *Issuer) Issue(g OfflineGrant) (*OfflineGrant, error) {
	if strings.TrimSpace(g.ID) == "" || strings.TrimSpace(g.TenantID) == "" || strings.TrimSpace(g.DeviceID) == "" ||
		strings.TrimSpace(g.OperatorID) == "" || strings.TrimSpace(g.Capability) == "" || strings.TrimSpace(g.Command) == "" {
		return nil, fmt.Errorf("%w: incomplete grant", ErrGrant)
	}
	if g.MaxActions <= 0 {
		g.MaxActions = 1
	}
	if g.ExpiresAt.IsZero() || !g.ExpiresAt.After(time.Now().UTC()) {
		return nil, fmt.Errorf("%w: expiry must be in the future", ErrGrant)
	}
	g.IssuedAt = time.Now().UTC()
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.grants[g.TenantID] == nil {
		i.grants[g.TenantID] = map[string]OfflineGrant{}
	}
	if _, ok := i.grants[g.TenantID][g.ID]; ok {
		return nil, fmt.Errorf("%w: grant %s already exists", ErrGrant, g.ID)
	}
	copy := g
	i.grants[g.TenantID][g.ID] = copy
	return &copy, nil
}

func (i *Issuer) Revoke(tenant, id string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	g, ok := i.grants[tenant][id]
	if !ok {
		return fmt.Errorf("%w: grant %s not found", ErrGrant, id)
	}
	g.Revoked = true
	i.grants[tenant][id] = g
	return nil
}

func (i *Issuer) Snapshot(tenant, deviceID string) []OfflineGrant {
	i.mu.Lock()
	defer i.mu.Unlock()
	out := []OfflineGrant{}
	for _, g := range i.grants[tenant] {
		if g.DeviceID == deviceID {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

type LocalAction struct {
	ID         string         `json:"id"`
	GrantID    string         `json:"grant_id"`
	DeviceID   string         `json:"device_id"`
	OperatorID string         `json:"operator_id"`
	Capability string         `json:"capability"`
	EntityID   string         `json:"entity_id,omitempty"`
	Command    string         `json:"command"`
	Payload    map[string]any `json:"payload,omitempty"`
	At         time.Time      `json:"at"`
}

type LocalResult struct {
	ActionID   string         `json:"action_id"`
	GrantID    string         `json:"grant_id"`
	DeviceID   string         `json:"device_id"`
	OperatorID string         `json:"operator_id"`
	Status     string         `json:"status"` // ack | conflict | rejected | unknown
	Detail     string         `json:"detail,omitempty"`
	Output     map[string]any `json:"output,omitempty"`
	SyncedAt   time.Time      `json:"synced_at,omitempty"`
}

type Executor func(LocalAction) (map[string]any, error)

// LocalAgent executes only pre-issued grants. Its checks are local and
// deterministic: no network call can mint authority while offline.
type LocalAgent struct {
	DeviceID   string
	OperatorID string
	Device     Device
	mu         sync.Mutex
	grants     map[string]OfflineGrant
	outbox     map[string]LocalResult
}

func NewLocalAgent(d Device, grants []OfflineGrant, deviceID, operatorID string) (*LocalAgent, error) {
	if d.ID != deviceID || !d.Trusted {
		return nil, fmt.Errorf("%w: trusted device binding required", ErrDevice)
	}
	a := &LocalAgent{DeviceID: deviceID, OperatorID: operatorID, Device: d, grants: map[string]OfflineGrant{}, outbox: map[string]LocalResult{}}
	for _, g := range grants {
		if g.DeviceID != deviceID {
			continue
		}
		a.grants[g.ID] = g
	}
	return a, nil
}

// Check performs the five offline checks before any physical action. It never
// consults a remote service, and it never creates a new grant.
func (a *LocalAgent) Check(action LocalAction, now time.Time) (OfflineGrant, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.CheckLocked(action, now)
}

// AddGrant extends the local offline snapshot while online. It never changes
// the device or operator binding and refuses to reduce a grant's budget.
func (a *LocalAgent) AddGrant(g OfflineGrant) {
	if g.DeviceID != a.DeviceID || g.OperatorID != a.OperatorID {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if existing, ok := a.grants[g.ID]; ok {
		if existing.Used > g.Used {
			g.Used = existing.Used
		}
	}
	a.grants[g.ID] = g
}

func (a *LocalAgent) Revoke(grantID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	g, ok := a.grants[grantID]
	if !ok {
		return
	}
	g.Revoked = true
	a.grants[grantID] = g
}

// Execute performs one action. A write whose result cannot be observed is
// recorded as unknown and is never retried automatically.
func (a *LocalAgent) Execute(action LocalAction, exec Executor, now time.Time) LocalResult {
	if action.At.IsZero() {
		action.At = now.UTC()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	g, err := a.CheckLocked(action, now)
	result := LocalResult{ActionID: action.ID, GrantID: action.GrantID, DeviceID: action.DeviceID, OperatorID: action.OperatorID}
	if err != nil {
		result.Status = "rejected"
		result.Detail = err.Error()
		a.outbox[action.ID] = result
		return result
	}
	g.Used++
	a.grants[g.ID] = g
	output, execErr := exec(action)
	if execErr != nil {
		result.Status = "unknown"
		result.Detail = "execution result unknown: " + execErr.Error() + "; manual review required, no automatic retry"
	} else {
		result.Status = "ack"
		result.Output = output
	}
	a.outbox[action.ID] = result
	return result
}

func (a *LocalAgent) CheckLocked(action LocalAction, now time.Time) (OfflineGrant, error) {
	g, ok := a.grants[action.GrantID]
	if !ok {
		return OfflineGrant{}, fmt.Errorf("%w: grant not present locally", ErrAction)
	}
	if g.Revoked {
		return OfflineGrant{}, fmt.Errorf("%w: grant revoked", ErrAction)
	}
	if !g.ExpiresAt.After(now) {
		return OfflineGrant{}, fmt.Errorf("%w: grant expired", ErrAction)
	}
	if action.DeviceID != a.DeviceID || g.DeviceID != a.DeviceID {
		return OfflineGrant{}, fmt.Errorf("%w: device_ref does not match", ErrAction)
	}
	if action.OperatorID == "" || action.OperatorID != a.OperatorID || g.OperatorID != a.OperatorID {
		return OfflineGrant{}, fmt.Errorf("%w: operator_ref does not match", ErrAction)
	}
	if action.Capability != g.Capability || action.Command != g.Command {
		return OfflineGrant{}, fmt.Errorf("%w: action does not match grant", ErrAction)
	}
	if g.EntityID != "" && action.EntityID != "" && g.EntityID != action.EntityID {
		return OfflineGrant{}, fmt.Errorf("%w: entity does not match grant", ErrAction)
	}
	if g.Used >= g.MaxActions {
		return OfflineGrant{}, fmt.Errorf("%w: grant action budget exhausted", ErrAction)
	}
	return g, nil
}

// Outbox returns the unsynced result set, sorted for deterministic delivery.
func (a *LocalAgent) Outbox() []LocalResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]LocalResult, 0, len(a.outbox))
	for _, r := range a.outbox {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ActionID < out[j].ActionID })
	return out
}

// SyncResult is the idempotent acknowledgement returned by the server.
type SyncResult struct {
	ActionID string `json:"action_id"`
	Status   string `json:"status"` // accepted | conflict | rejected
	Detail   string `json:"detail,omitempty"`
}

// ServerSync applies an outbox exactly once. Replaying the same status returns
// accepted; replaying a different status returns conflict and is not applied.
type ServerSync struct {
	mu       sync.Mutex
	received map[string]string
}

func NewServerSync() *ServerSync {
	return &ServerSync{received: map[string]string{}}
}

func (s *ServerSync) Apply(results []LocalResult) []SyncResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SyncResult, 0, len(results))
	for _, r := range results {
		if r.Status != "ack" && r.Status != "unknown" && r.Status != "rejected" && r.Status != "conflict" {
			out = append(out, SyncResult{ActionID: r.ActionID, Status: "rejected", Detail: "unknown local status"})
			continue
		}
		if prior, ok := s.received[r.ActionID]; ok {
			if prior == r.Status {
				out = append(out, SyncResult{ActionID: r.ActionID, Status: "accepted", Detail: "idempotent replay"})
			} else {
				out = append(out, SyncResult{ActionID: r.ActionID, Status: "conflict", Detail: "status changed for the same action"})
			}
			continue
		}
		s.received[r.ActionID] = r.Status
		status := "accepted"
		if r.Status == "rejected" {
			status = "rejected"
		}
		out = append(out, SyncResult{ActionID: r.ActionID, Status: status})
	}
	return out
}
