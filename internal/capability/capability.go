package capability

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

const (
	KindHuman    = "human"
	KindAgent    = "agent"
	KindSoftware = "software"
	KindDevice   = "device"
)

var ErrInvalid = errors.New("invalid capability")

type Manifest struct {
	ID           string   `json:"id"`
	TenantID     string   `json:"tenant_id"`
	Kind         string   `json:"kind"`
	Capabilities []string `json:"capabilities"`
	Environments []string `json:"environments"`
	Permissions  []string `json:"permissions"`
	Risk         string   `json:"risk"`
	Quality      int      `json:"quality,omitempty"`
	CostPerCall  int64    `json:"cost_per_call,omitempty"`
	Utilization  int      `json:"utilization,omitempty"`
	Enabled      bool     `json:"enabled,omitempty"`
}

type Definition struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Category     string    `json:"category"`
	Description  string    `json:"description"`
	Risk         string    `json:"risk"`
	Environments []string  `json:"environments"`
	TargetLevel  int       `json:"target_level"`
	Level        int       `json:"level,omitempty"`
	Maturity     int       `json:"maturity,omitempty"`
	Contract     *Contract `json:"contract,omitempty"`
}

type Score struct {
	Capability     string `json:"capability"`
	Demand         int    `json:"demand"`
	Supply         int    `json:"supply"`
	Coverage       int    `json:"coverage"`
	TargetLevel    int    `json:"target_level"`
	Gap            int    `json:"gap"`
	Priority       string `json:"priority"`
	Recommendation string `json:"recommendation"`
}

type Map struct {
	TenantID    string  `json:"tenant_id"`
	Scores      []Score `json:"scores"`
	Gaps        int     `json:"gaps"`
	TotalDemand int     `json:"total_demand"`
	TotalSupply int     `json:"total_supply"`
}

// BuildMap computes a conservative capability map. Demand is supplied by the
// caller (for example open tasks per capability); supply counts enabled
// providers that declare the capability.
func BuildMap(tenantID string, defs []Definition, providers []Manifest, demand map[string]int) Map {
	m := Map{TenantID: tenantID, Scores: []Score{}}
	providerByCap := map[string]int{}
	for _, p := range providers {
		if p.TenantID != "" && p.TenantID != tenantID {
			continue
		}
		for _, c := range p.Capabilities {
			providerByCap[c]++
		}
	}
	for _, d := range defs {
		supply := providerByCap[d.ID]
		need := demand[d.ID]
		if need == 0 {
			need = 1
		}
		coverage := 0
		if need > 0 {
			coverage = minInt(100, supply*100/need)
		}
		s := Score{Capability: d.ID, Demand: need, Supply: supply, Coverage: coverage, TargetLevel: d.TargetLevel}
		if supply < need {
			s.Gap = need - supply
			s.Priority = "high"
			if supply == 0 {
				s.Priority = "critical"
			}
			s.Recommendation = "add or enable a provider for " + d.Name
		} else if d.TargetLevel > 0 && coverage < d.TargetLevel*20 {
			s.Priority = "medium"
			s.Recommendation = "improve coverage toward target level " + itoa(d.TargetLevel)
		} else {
			s.Priority = "low"
			s.Recommendation = "maintain"
		}
		m.Scores = append(m.Scores, s)
		m.TotalDemand += need
		m.TotalSupply += supply
		if s.Gap > 0 {
			m.Gaps++
		}
	}
	sort.Slice(m.Scores, func(i, j int) bool { return m.Scores[i].Capability < m.Scores[j].Capability })
	return m
}

type Binding struct {
	Capability      string    `json:"capability"`
	Providers       []string  `json:"providers"`
	Selected        *Manifest `json:"selected,omitempty"`
	Reason          string    `json:"reason"`
	ContractVersion string    `json:"contract_version,omitempty"`
	Score           int       `json:"score,omitempty"`
	SelectedAt      time.Time `json:"selected_at,omitempty"`
	ExpiresAt       time.Time `json:"expires_at,omitempty"`
}

type Portfolio struct {
	TenantID  string    `json:"tenant_id"`
	Bindings  []Binding `json:"bindings"`
	Gaps      []string  `json:"gaps"`
	TotalCost int64     `json:"total_cost"`
}

// BuildPortfolio materializes capability -> provider bindings. It prefers
// enabled providers with higher quality, then lower cost, then lower risk.
func BuildPortfolio(tenantID string, defs []Definition, providers []Manifest) Portfolio {
	p := Portfolio{TenantID: tenantID, Bindings: []Binding{}, Gaps: []string{}}
	for _, d := range defs {
		b := Binding{Capability: d.ID, Providers: []string{}}
		if d.Contract != nil {
			b.ContractVersion = d.Contract.Version
		}
		var candidates []Manifest
		for _, m := range providers {
			if m.TenantID != "" && m.TenantID != tenantID {
				continue
			}
			if !m.Enabled || !contains(m.Capabilities, d.ID) {
				continue
			}
			candidates = append(candidates, m)
			b.Providers = append(b.Providers, m.ID)
		}
		if len(candidates) == 0 {
			b.Reason = "no enabled provider"
			p.Gaps = append(p.Gaps, d.ID)
		} else {
			sort.Slice(candidates, func(i, j int) bool {
				if candidates[i].Quality != candidates[j].Quality {
					return candidates[i].Quality > candidates[j].Quality
				}
				if candidates[i].CostPerCall != candidates[j].CostPerCall {
					return candidates[i].CostPerCall < candidates[j].CostPerCall
				}
				return riskRank(candidates[i].Risk) <= riskRank(candidates[j].Risk)
			})
			selected := candidates[0]
			b.Selected = &selected
			b.Score = selected.Quality
			b.Reason = fmt.Sprintf("selected quality=%d cost=%d risk=%s from %d candidates", selected.Quality, selected.CostPerCall, selected.Risk, len(candidates))
			b.SelectedAt = time.Now().UTC()
			b.ExpiresAt = b.SelectedAt.Add(24 * time.Hour)
			p.TotalCost += selected.CostPerCall
		}
		p.Bindings = append(p.Bindings, b)
	}
	return p
}

type Catalog struct {
	mu   sync.RWMutex
	defs map[string]Definition
}

func NewCatalog() *Catalog { return &Catalog{defs: map[string]Definition{}} }

func (c *Catalog) Put(d Definition) error {
	if d.ID == "" || d.Name == "" {
		return fmt.Errorf("%w: capability definition id and name are required", ErrInvalid)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.defs[d.ID] = d
	return nil
}

func (c *Catalog) List() []Definition {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Definition, 0, len(c.defs))
	for _, d := range c.defs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

type Requirement struct {
	TenantID    string
	Capability  string
	Environment string
	Kind        string
	MaxRisk     string
}

func (r Requirement) Validate() error {
	if r.TenantID == "" || r.Capability == "" {
		return fmt.Errorf("%w: tenant and capability are required", ErrInvalid)
	}
	if r.Kind != "" && !validKind(r.Kind) {
		return fmt.Errorf("%w: provider kind %s", ErrInvalid, r.Kind)
	}
	return nil
}

type Registry struct {
	mu    sync.RWMutex
	items map[string]Manifest
}

func NewRegistry() *Registry {
	return &Registry{items: map[string]Manifest{}}
}

func (r *Registry) Register(m Manifest) error {
	if m.ID == "" || m.TenantID == "" {
		return fmt.Errorf("%w: provider id and tenant are required", ErrInvalid)
	}
	if !validKind(m.Kind) {
		return fmt.Errorf("%w: provider kind %s", ErrInvalid, m.Kind)
	}
	key := m.TenantID + "\x00" + m.ID
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[key]; ok {
		return fmt.Errorf("%w: duplicate provider %s", ErrInvalid, m.ID)
	}
	r.items[key] = m
	return nil
}

func (r *Registry) Match(req Requirement) []Manifest {
	if err := req.Validate(); err != nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Manifest
	for _, m := range r.items {
		if m.TenantID != req.TenantID {
			continue
		}
		if req.Kind != "" && m.Kind != req.Kind {
			continue
		}
		if !contains(m.Capabilities, req.Capability) {
			continue
		}
		if req.Environment != "" && !contains(m.Environments, req.Environment) {
			continue
		}
		if req.MaxRisk != "" && riskRank(m.Risk) > riskRank(req.MaxRisk) {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func validKind(kind string) bool {
	return kind == KindHuman || kind == KindAgent || kind == KindSoftware || kind == KindDevice
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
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
