package data

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

var ErrInvalid = errors.New("invalid data contract")

type Authority struct {
	DataType string
	System   string
}

type Field struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Classification string `json:"classification"`
	Required       bool   `json:"required"`
}

type Contract struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	SystemOfRecord string  `json:"system_of_record"`
	Classification string  `json:"classification"`
	Fields         []Field `json:"fields"`
}

func (c Contract) Validate(input map[string]any) error {
	for _, f := range c.Fields {
		v, ok := input[f.Name]
		if f.Required && (!ok || v == nil || v == "") {
			return fmt.Errorf("%w: required field %s is missing for %s", ErrInvalid, f.Name, c.ID)
		}
	}
	return nil
}

type Registry struct {
	mu        sync.RWMutex
	authority map[string]string
	contracts map[string]Contract
}

func NewRegistry() *Registry {
	return &Registry{authority: map[string]string{}, contracts: map[string]Contract{}}
}

func (r *Registry) Declare(a Authority) error {
	if a.DataType == "" || a.System == "" {
		return fmt.Errorf("%w: data type and system are required", ErrInvalid)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.authority[a.DataType]; ok {
		return fmt.Errorf("%w: data type %s already owned by %s", ErrInvalid, a.DataType, old)
	}
	r.authority[a.DataType] = a.System
	return nil
}

func (r *Registry) SystemOfRecord(dataType string) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	system, ok := r.authority[dataType]
	if !ok {
		return "", fmt.Errorf("%w: unknown data type %s", ErrInvalid, dataType)
	}
	return system, nil
}

func (r *Registry) PutContract(c Contract) error {
	if c.ID == "" || c.Name == "" || c.SystemOfRecord == "" {
		return fmt.Errorf("%w: contract id, name and system_of_record are required", ErrInvalid)
	}
	seen := map[string]bool{}
	for _, f := range c.Fields {
		if strings.TrimSpace(f.Name) == "" || strings.TrimSpace(f.Type) == "" {
			return fmt.Errorf("%w: contract %s has an invalid field", ErrInvalid, c.ID)
		}
		if seen[f.Name] {
			return fmt.Errorf("%w: contract %s duplicate field %s", ErrInvalid, c.ID, f.Name)
		}
		seen[f.Name] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.contracts[c.ID] = c
	return nil
}

func (r *Registry) Contract(id string) (Contract, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.contracts[id]
	return c, ok
}

func (r *Registry) Contracts() []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Contract, 0, len(r.contracts))
	for _, c := range r.contracts {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

type Mapping struct {
	ConnectorID string            `json:"connector_id"`
	Fields      map[string]string `json:"fields"`
}

func (m Mapping) Translate(input map[string]any, required []string) (map[string]any, error) {
	out := map[string]any{}
	for external, canonical := range m.Fields {
		if v, ok := input[external]; ok {
			out[canonical] = v
		}
	}
	for _, name := range required {
		v, ok := out[name]
		if !ok || v == nil || v == "" {
			return nil, fmt.Errorf("%w: required canonical field %s is missing", ErrInvalid, name)
		}
	}
	return out, nil
}

type AccessRequest struct {
	ID             string   `json:"id"`
	TenantID       string   `json:"tenant_id"`
	ActorID        string   `json:"actor_id"`
	Purpose        string   `json:"purpose"`
	Contract       string   `json:"contract"`
	Fields         []string `json:"fields"`
	Classification string   `json:"classification"`
}

type AccessDecision struct {
	RequestID string   `json:"request_id"`
	Allowed   bool     `json:"allowed"`
	Reason    string   `json:"reason"`
	Masked    []string `json:"masked,omitempty"`
	At        string   `json:"at,omitempty"`
}

func Decide(req AccessRequest, allowed bool, roles []string, trusted bool) AccessDecision {
	d := AccessDecision{RequestID: req.ID, Allowed: allowed}
	for _, f := range req.Fields {
		if strings.HasPrefix(f, "pii.") || strings.HasPrefix(f, "secret.") {
			d.Masked = append(d.Masked, f)
		}
	}
	if req.Purpose == "" {
		d.Allowed = false
		d.Reason = "purpose is required"
		return d
	}
	if req.Classification == "restricted" && !trusted {
		d.Allowed = false
		d.Reason = "restricted data requires a trusted actor"
		return d
	}
	if !allowed {
		d.Reason = "role cannot read this contract"
		return d
	}
	d.Reason = "purpose-bound access granted to " + strings.Join(roles, ",")
	return d
}
