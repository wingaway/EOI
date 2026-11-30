package governance

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var ErrSeparationOfDuties = errors.New("separation of duties violated")

// CheckSeparation enforces the four-eyes boundary at the decision point. The
// requester and approver must be different humans; role overlap is reported by
// the caller separately when a stronger model-change rule is required.
func CheckSeparation(requesterID, approverID string) error {
	if requesterID == "" || approverID == "" {
		return fmt.Errorf("%w: requester and approver are required", ErrSeparationOfDuties)
	}
	if requesterID == approverID {
		return fmt.Errorf("%w: %s cannot approve their own request", ErrSeparationOfDuties, requesterID)
	}
	return nil
}

type ChangeRequest struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenant_id"`
	ModelVersion string     `json:"model_version"`
	RequesterID  string     `json:"requester_id"`
	ApproverID   string     `json:"approver_id"`
	Status       string     `json:"status"`
	Reason       string     `json:"reason,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
}

type ChangeStore struct {
	mu    sync.RWMutex
	items map[string]ChangeRequest
}

func NewChangeStore() *ChangeStore {
	return &ChangeStore{items: map[string]ChangeRequest{}}
}

func (s *ChangeStore) Create(req ChangeRequest) (*ChangeRequest, error) {
	if req.ID == "" || req.TenantID == "" || req.ModelVersion == "" {
		return nil, fmt.Errorf("change id, tenant and model version are required")
	}
	if err := CheckSeparation(req.RequesterID, req.ApproverID); err != nil {
		return nil, err
	}
	if req.Status == "" {
		req.Status = "pending"
	}
	req.CreatedAt = time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	key := req.TenantID + "\x00" + req.ID
	if _, exists := s.items[key]; exists {
		return nil, fmt.Errorf("duplicate change %s", req.ID)
	}
	s.items[key] = req
	copy := req
	return &copy, nil
}

func (s *ChangeStore) Decide(tenantID, id, approverID string, approved bool) (*ChangeRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := tenantID + "\x00" + id
	req, ok := s.items[key]
	if !ok {
		return nil, fmt.Errorf("change %s not found", id)
	}
	if req.Status != "pending" {
		return nil, fmt.Errorf("change %s already %s", id, req.Status)
	}
	if err := CheckSeparation(req.RequesterID, approverID); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	req.ApproverID = approverID
	req.DecidedAt = &now
	if approved {
		req.Status = "approved"
	} else {
		req.Status = "rejected"
	}
	s.items[key] = req
	copy := req
	return &copy, nil
}

func (s *ChangeStore) List(tenantID string) []ChangeRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []ChangeRequest{}
	for _, req := range s.items {
		if req.TenantID == tenantID {
			out = append(out, req)
		}
	}
	return out
}
