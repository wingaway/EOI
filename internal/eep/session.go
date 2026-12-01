package eep

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Session is the execution envelope. A Task says what should happen; a
// Session records who requested it, under which Grant, through which adapter,
// and what evidence was produced.
type Session struct {
	ID                 string     `json:"id"`
	TenantID           string     `json:"tenant_id"`
	RequestID          string     `json:"request_id"`
	GrantID            string     `json:"grant_id,omitempty"`
	RequesterID        string     `json:"requester_id,omitempty"`
	ActorID            string     `json:"actor_id"`
	AuthorizerID       string     `json:"authorizer_id,omitempty"`
	OwnerID            string     `json:"owner_id,omitempty"`
	AdapterKind        string     `json:"adapter_kind"`
	Capability         string     `json:"capability,omitempty"`
	EntityType         string     `json:"entity_type,omitempty"`
	EntityID           string     `json:"entity_id,omitempty"`
	Command            string     `json:"command,omitempty"`
	ModelVersion       string     `json:"model_version,omitempty"`
	Status             string     `json:"status"`
	State              string     `json:"state,omitempty"`
	ExecutionStatus    string     `json:"execution_status,omitempty"`
	BusinessResult     string     `json:"business_result,omitempty"`
	VerificationStatus string     `json:"verification_status,omitempty"`
	VerifiedBy         string     `json:"verified_by,omitempty"`
	VerifiedAt         *time.Time `json:"verified_at,omitempty"`
	VerificationNote   string     `json:"verification_note,omitempty"`
	Confidence         int        `json:"confidence,omitempty"`
	ErrorCode          string     `json:"error_code,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	Events             []Event    `json:"events,omitempty"`
	Evidence           []Evidence `json:"evidence,omitempty"`
	Result             *Result    `json:"result,omitempty"`
}

const (
	SessionRequested  = "requested"
	SessionAuthorized = "authorized"
	SessionRunning    = "running"
	SessionWaiting    = "waiting"
	SessionSuspended  = "suspended"
	SessionSucceeded  = "succeeded"
	SessionFailed     = "failed"
	SessionCancelled  = "cancelled"
	SessionRejected   = "rejected"
)

var sessionTransitions = map[string][]string{
	SessionRequested:  {SessionAuthorized, SessionRejected, SessionCancelled, SessionFailed},
	SessionAuthorized: {SessionRunning, SessionWaiting, SessionRejected, SessionCancelled, SessionFailed},
	SessionRunning:    {SessionWaiting, SessionSuspended, SessionSucceeded, SessionFailed, SessionCancelled},
	SessionWaiting:    {SessionRunning, SessionSuspended, SessionCancelled, SessionFailed},
	SessionSuspended:  {SessionRunning, SessionWaiting, SessionCancelled, SessionFailed},
	SessionSucceeded:  {},
	SessionFailed:     {},
	SessionCancelled:  {},
	SessionRejected:   {},
}

func CanTransitionSession(from, to string) bool {
	for _, allowed := range sessionTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

// Transition advances one session through the EEP state machine and appends a
// durable event. Terminal sessions cannot be revived.
func (s *Session) Transition(to, actor, reason string, at time.Time) error {
	if !CanTransitionSession(s.Status, to) {
		return fmt.Errorf("%w: %s -> %s", ErrSessionState, s.Status, to)
	}
	seq := 1
	for _, ev := range s.Events {
		if ev.Seq >= seq {
			seq = ev.Seq + 1
		}
	}
	detail := reason
	if actor != "" {
		detail = actor + ": " + reason
	}
	s.Events = append(s.Events, Event{Seq: seq, Type: to, Detail: detail, At: at})
	s.Status = to
	s.UpdatedAt = at
	switch to {
	case SessionSucceeded:
		s.ExecutionStatus = "success"
		s.VerificationStatus = "unverified"
	case SessionFailed:
		s.ExecutionStatus = "failure"
		s.VerificationStatus = "unverified"
	case SessionRejected:
		s.ExecutionStatus = "denied"
		s.VerificationStatus = "not_applicable"
	case SessionCancelled:
		s.ExecutionStatus = "cancelled"
		s.VerificationStatus = "not_applicable"
	case SessionWaiting, SessionSuspended:
		s.ExecutionStatus = "pending"
		s.VerificationStatus = "unverified"
	}
	return nil
}

// MarkVerified records an independent business verification. Execution success
// is not business success: only this method may move a session to verified.
func (s *Session) MarkVerified(verifierID, businessResult, note string, at time.Time) error {
	if s.Status != SessionSucceeded {
		return fmt.Errorf("%w: only succeeded sessions can be verified", ErrSessionState)
	}
	if s.VerificationStatus == "verified" {
		return fmt.Errorf("%w: session %s is already verified", ErrSessionState, s.ID)
	}
	if verifierID == "" {
		return fmt.Errorf("%w: verifier is required", ErrPolicy)
	}
	if verifierID == s.ActorID || verifierID == s.RequesterID {
		return fmt.Errorf("%w: verifier must be independent from executor and requester", ErrGrantScope)
	}
	if businessResult != "met" && businessResult != "not_met" {
		return fmt.Errorf("%w: business_result must be met or not_met", ErrPolicy)
	}
	seq := 1
	for _, ev := range s.Events {
		if ev.Seq >= seq {
			seq = ev.Seq + 1
		}
	}
	s.VerificationStatus = "verified"
	s.BusinessResult = businessResult
	s.VerifiedBy = verifierID
	s.VerifiedAt = &at
	s.VerificationNote = note
	s.UpdatedAt = at
	s.Events = append(s.Events, Event{Seq: seq, Type: "verified", Detail: verifierID + ": " + businessResult + " " + note, At: at})
	return nil
}

type Event struct {
	Seq    int       `json:"seq"`
	Type   string    `json:"type"`
	Detail string    `json:"detail,omitempty"`
	At     time.Time `json:"at"`
}

type Evidence struct {
	ID     string    `json:"id"`
	Kind   string    `json:"kind"`
	URI    string    `json:"uri,omitempty"`
	SHA256 string    `json:"sha256,omitempty"`
	Detail string    `json:"detail,omitempty"`
	At     time.Time `json:"at"`
}

type AdapterResult struct {
	Status       string     `json:"status"`
	State        string     `json:"state,omitempty"`
	Evidence     []Evidence `json:"evidence,omitempty"`
	ProviderJobs []string   `json:"provider_jobs,omitempty"`
	Detail       string     `json:"detail,omitempty"`
}

// Adapter is the one protocol shared by Human, Agent, Software and Device
// execution environments. Adapters execute; they never authorize.
type Adapter interface {
	Kind() string
	Execute(session Session, req Request) (AdapterResult, error)
}

type AdapterRegistry struct {
	mu       sync.RWMutex
	adapters map[string]Adapter
}

func NewAdapterRegistry() *AdapterRegistry {
	return &AdapterRegistry{adapters: map[string]Adapter{}}
}

func (r *AdapterRegistry) Register(adapter Adapter) error {
	if adapter == nil {
		return fmt.Errorf("adapter is nil")
	}
	kind := adapter.Kind()
	switch kind {
	case "human", "agent", "software", "device":
	default:
		return fmt.Errorf("unknown adapter kind %q", kind)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.adapters[kind]; exists {
		return fmt.Errorf("duplicate adapter kind %s", kind)
	}
	r.adapters[kind] = adapter
	return nil
}

func (r *AdapterRegistry) Get(kind string) (Adapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	adapter, ok := r.adapters[kind]
	return adapter, ok
}

func (r *AdapterRegistry) Kinds() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.adapters))
	for kind := range r.adapters {
		out = append(out, kind)
	}
	sort.Strings(out)
	return out
}

type UnknownResult struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	SessionID  string     `json:"session_id"`
	RequestID  string     `json:"request_id"`
	Status     string     `json:"status"`
	Payload    string     `json:"payload,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
	ResolvedBy string     `json:"resolved_by,omitempty"`
}

var ErrUnknownResultResolved = errors.New("unknown result already resolved")

type UnknownQueue struct {
	mu    sync.Mutex
	items map[string]UnknownResult
}

func NewUnknownQueue() *UnknownQueue {
	return &UnknownQueue{items: map[string]UnknownResult{}}
}

func (q *UnknownQueue) Add(item UnknownResult) error {
	if item.ID == "" || item.TenantID == "" || item.SessionID == "" || item.RequestID == "" {
		return fmt.Errorf("unknown result id, tenant, session and request are required")
	}
	if item.Status == "" {
		item.Status = "open"
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, exists := q.items[item.ID]; exists {
		return fmt.Errorf("duplicate unknown result %s", item.ID)
	}
	q.items[item.ID] = item
	return nil
}

func (q *UnknownQueue) List(tenantID string) []UnknownResult {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := []UnknownResult{}
	for _, item := range q.items {
		if item.TenantID == tenantID && item.Status == "open" {
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (q *UnknownQueue) Resolve(tenantID, id, resolvedBy, status string) (*UnknownResult, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, ok := q.items[id]
	if !ok || item.TenantID != tenantID {
		return nil, fmt.Errorf("unknown result %s not found", id)
	}
	if item.Status != "open" {
		return nil, ErrUnknownResultResolved
	}
	now := time.Now().UTC()
	item.Status = status
	item.ResolvedAt = &now
	item.ResolvedBy = resolvedBy
	q.items[id] = item
	return &item, nil
}
