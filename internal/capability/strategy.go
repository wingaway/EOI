package capability

import (
	"fmt"
	"sort"
)

// Strategy is the explicit disposition of one capability in the portfolio.
// Every capability must have one, so "do nothing" is never an implicit answer.
type Strategy string

const (
	StrategyBuild    Strategy = "build"
	StrategyAugment  Strategy = "augment"
	StrategyAutomate Strategy = "automate"
	StrategyBuy      Strategy = "buy"
	StrategyPartner  Strategy = "partner"
	StrategyRetain   Strategy = "retain"
	StrategyRetire   Strategy = "retire"
)

// GapType distinguishes why a capability is short. A numeric gap alone cannot
// tell an operator whether to recruit, buy, renegotiate or retire.
type GapType string

const (
	GapNoProvider       GapType = "no_provider"
	GapSingleSource     GapType = "single_source"
	GapCapacity         GapType = "capacity_shortfall"
	GapMaturity         GapType = "maturity_below_target"
	GapContract         GapType = "contract_missing"
	GapCostRisk         GapType = "cost_or_risk"
	GapComposition      GapType = "composition_incomplete"
	GapConcentration    GapType = "provider_concentration"
	GapObservability    GapType = "no_slo_evidence"
	GapStrategicUnclear GapType = "strategic_unclear"

	// The six documentary gap families (05 §10) are represented explicitly as
	// well as through the more specific operational causes above. This keeps a
	// board-level report readable without hiding the actionable cause.
	GapCoverage     GapType = "coverage"
	GapQuality      GapType = "quality"
	GapAvailability GapType = "availability"
	GapResilience   GapType = "resilience"
	GapGovernance   GapType = "governance"
)

// CompositionMode is how a set of capabilities must be combined to deliver an
// outcome. Serial and conditional compositions have execution semantics, not
// merely labels.
type CompositionMode string

const (
	ComposeSerial      CompositionMode = "serial"
	ComposeParallel    CompositionMode = "parallel"
	ComposeConditional CompositionMode = "conditional"
)

type Composition struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Mode      CompositionMode `json:"mode"`
	Members   []string        `json:"members"`
	Condition string          `json:"condition,omitempty"`
	SLO       SLO             `json:"slo,omitempty"`
}

type SLO struct {
	Target float64 `json:"target,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	Window string  `json:"window,omitempty"`
}

// DimensionScores are the eight portfolio dimensions. They are evidence, not
// a single opaque "score": a capability can be strategically important and
// still score poorly on cost or reversibility.
type DimensionScores struct {
	StrategicFit  int `json:"strategic_fit"`
	Coverage      int `json:"coverage"`
	Quality       int `json:"quality"`
	Cost          int `json:"cost"`
	Risk          int `json:"risk"`
	TimeToValue   int `json:"time_to_value"`
	Scalability   int `json:"scalability"`
	Reversibility int `json:"reversibility"`
}

// PortfolioRecord is one row of the capability strategy map. Level is the
// L1-L4 hierarchy level, Maturity is L1-L5, and Disposition is mandatory.
type PortfolioRecord struct {
	Capability     string          `json:"capability"`
	Name           string          `json:"name"`
	Level          int             `json:"level"`
	Maturity       int             `json:"maturity"`
	TargetMaturity int             `json:"target_maturity"`
	Demand         int             `json:"demand"`
	Supply         int             `json:"supply"`
	Coverage       int             `json:"coverage"`
	Gaps           []GapType       `json:"gaps"`
	Disposition    Strategy        `json:"disposition"`
	Rationale      string          `json:"rationale"`
	Dimensions     DimensionScores `json:"dimensions"`
	SLO            SLO             `json:"slo,omitempty"`
	Compositions   []string        `json:"compositions,omitempty"`
}

// PortfolioAssessment is the complete map plus its composition plan. It
// replaces a bare "gaps" count with per-capability dispositions.
type PortfolioAssessment struct {
	TenantID         string            `json:"tenant_id"`
	Records          []PortfolioRecord `json:"records"`
	Compositions     []Composition     `json:"compositions"`
	Waves            []CompositionWave `json:"waves"`
	CriticalGaps     int               `json:"critical_gaps"`
	RetireCandidates int               `json:"retire_candidates"`
}

type CompositionWave struct {
	Index   int      `json:"index"`
	Mode    string   `json:"mode"`
	Members []string `json:"members"`
}

// AssessPortfolio turns definitions, providers, demand and compositions into a
// decision-complete map. It is deterministic so the same evidence yields the
// same board pack.
func AssessPortfolio(tenantID string, defs []Definition, providers []Manifest, demand map[string]int, compositions []Composition) PortfolioAssessment {
	out := PortfolioAssessment{TenantID: tenantID, Records: []PortfolioRecord{}, Compositions: compositions, Waves: []CompositionWave{}}
	byCap := map[string][]Manifest{}
	for _, p := range providers {
		if p.TenantID != "" && p.TenantID != tenantID {
			continue
		}
		for _, c := range p.Capabilities {
			byCap[c] = append(byCap[c], p)
		}
	}
	compByCap := map[string][]string{}
	for _, c := range compositions {
		for _, m := range c.Members {
			compByCap[m] = append(compByCap[m], c.ID)
		}
	}
	for _, d := range defs {
		record := PortfolioRecord{Capability: d.ID, Name: d.Name, Level: levelOf(d), Maturity: d.Maturity, TargetMaturity: d.TargetLevel, SLO: SLO{}}
		if record.Maturity == 0 {
			record.Maturity = 1
		}
		if record.TargetMaturity == 0 {
			record.TargetMaturity = record.Maturity
		}
		need := demand[d.ID]
		if need == 0 {
			need = 1
		}
		record.Demand = need
		record.Supply = len(byCap[d.ID])
		record.Coverage = 0
		if need > 0 {
			record.Coverage = minInt(100, record.Supply*100/need)
		}
		record.Compositions = compByCap[d.ID]
		record.Gaps = assessGaps(d, byCap[d.ID], need, record)
		record.Disposition, record.Rationale = dispositionOf(record, byCap[d.ID])
		record.Dimensions = dimensionsOf(record, byCap[d.ID])
		if hasGap(record.Gaps, GapNoProvider) || hasGap(record.Gaps, GapCapacity) {
			out.CriticalGaps++
		}
		if record.Disposition == StrategyRetire {
			out.RetireCandidates++
		}
		out.Records = append(out.Records, record)
	}
	sort.Slice(out.Records, func(i, j int) bool { return out.Records[i].Capability < out.Records[j].Capability })
	out.Waves, _ = PlanCompositions(compositions)
	return out
}

func assessGaps(d Definition, providers []Manifest, need int, record PortfolioRecord) []GapType {
	gaps := []GapType{}
	enabled := []Manifest{}
	for _, p := range providers {
		if p.Enabled {
			enabled = append(enabled, p)
		}
	}
	if len(enabled) == 0 {
		gaps = append(gaps, GapNoProvider, GapCoverage)
	} else if len(enabled) == 1 {
		gaps = append(gaps, GapSingleSource, GapResilience)
	}
	if len(enabled) < need {
		gaps = append(gaps, GapCapacity)
	}
	if record.Maturity < record.TargetMaturity {
		gaps = append(gaps, GapMaturity, GapQuality)
	}
	if !providersCoverEnvironments(d, enabled) {
		gaps = append(gaps, GapAvailability)
	}
	for _, p := range enabled {
		if d.Contract != nil && p.Quality == 0 {
			gaps = append(gaps, GapObservability)
			break
		}
	}
	if d.Contract == nil {
		gaps = append(gaps, GapContract, GapGovernance)
	}
	for _, p := range enabled {
		if riskRank(p.Risk) >= riskRank("high") {
			gaps = append(gaps, GapCostRisk)
			break
		}
	}
	if d.TargetLevel >= 3 && len(record.Compositions) == 0 {
		gaps = append(gaps, GapComposition)
	}
	if d.TargetLevel >= 4 && len(enabled) > 4 {
		gaps = append(gaps, GapConcentration)
	}
	return uniqueGaps(gaps)
}

func dispositionOf(record PortfolioRecord, providers []Manifest) (Strategy, string) {
	enabled := 0
	for _, p := range providers {
		if p.Enabled {
			enabled++
		}
	}
	if enabled == 0 {
		if record.TargetMaturity >= 3 {
			return StrategyBuild, "strategic capability with no enabled provider; build or acquire before committing demand"
		}
		return StrategyBuy, "commodity capability with no provider; buy a contract rather than build"
	}
	if enabled == 1 {
		if hasKind(providers, KindAgent) || hasKind(providers, KindSoftware) {
			if record.Coverage < 100 {
				return StrategyAutomate, "one digital provider is below demand; automate the repeatable work and keep a human owner for exceptions"
			}
			return StrategyAugment, "one digital provider is sufficient for volume; augment it with human judgment for edge cases"
		}
		if record.TargetMaturity >= 3 {
			return StrategyPartner, "single source for a strategic capability; add a partner or second source"
		}
		return StrategyBuy, "single commodity source; keep a market contract with exit terms"
	}
	if record.Maturity < record.TargetMaturity && hasKind(providers, KindHuman) {
		return StrategyAugment, "human providers carry the capability; augment with tooling or an agent before replacing accountability"
	}
	if record.Coverage < 100 && hasKind(providers, KindAgent) {
		return StrategyAutomate, "agent capacity is below demand; automate the repeatable portion and reserve human review for risk"
	}
	if record.Coverage > 200 && record.Maturity <= 1 {
		return StrategyRetire, "supply exceeds demand and maturity is low; retire or consolidate"
	}
	if record.Coverage < 100 || record.Maturity < record.TargetMaturity {
		if record.TargetMaturity >= 3 {
			return StrategyPartner, "coverage or maturity below target; partner to close the gap without fixed build cost"
		}
		return StrategyBuy, "coverage or maturity below target; buy incremental capacity"
	}
	return StrategyRetain, "coverage and maturity meet target; retain and monitor SLO"
}

func hasKind(providers []Manifest, kind string) bool {
	for _, p := range providers {
		if p.Enabled && p.Kind == kind {
			return true
		}
	}
	return false
}

func providersCoverEnvironments(d Definition, providers []Manifest) bool {
	if len(d.Environments) == 0 {
		return true
	}
	for _, p := range providers {
		if len(p.Environments) == 0 {
			continue
		}
		covered := true
		for _, want := range d.Environments {
			found := false
			for _, got := range p.Environments {
				if got == want {
					found = true
					break
				}
			}
			if !found {
				covered = false
				break
			}
		}
		if covered {
			return true
		}
	}
	return false
}

func dimensionsOf(record PortfolioRecord, providers []Manifest) DimensionScores {
	quality, cost, risk := 0, 0, 0
	for _, p := range providers {
		if !p.Enabled {
			continue
		}
		quality += p.Quality
		cost += int(p.CostPerCall)
		risk += riskRank(p.Risk)
	}
	if len(providers) > 0 {
		quality /= len(providers)
		cost /= len(providers)
		risk /= len(providers)
	}
	return DimensionScores{
		StrategicFit:  clamp(record.TargetMaturity*25, 0, 100),
		Coverage:      record.Coverage,
		Quality:       quality,
		Cost:          clamp(100-cost/100, 0, 100),
		Risk:          clamp(100-risk*25, 0, 100),
		TimeToValue:   clamp(record.Maturity*20, 0, 100),
		Scalability:   clamp(record.Supply*25, 0, 100),
		Reversibility: clamp(100-record.TargetMaturity*15, 0, 100),
	}
}

// PlanCompositions validates and orders compositions. Serial compositions
// become ordered waves; parallel compositions share one wave; a conditional
// composition requires a condition expression and is isolated in its own wave.
func PlanCompositions(compositions []Composition) ([]CompositionWave, error) {
	waves := []CompositionWave{}
	seen := map[string]bool{}
	for _, c := range compositions {
		if c.ID == "" || len(c.Members) == 0 {
			return waves, fmt.Errorf("%w: composition id and members are required", ErrInvalid)
		}
		if seen[c.ID] {
			return waves, fmt.Errorf("%w: duplicate composition %s", ErrInvalid, c.ID)
		}
		seen[c.ID] = true
		switch c.Mode {
		case ComposeSerial:
			for _, member := range c.Members {
				waves = append(waves, CompositionWave{Index: len(waves), Mode: string(ComposeSerial), Members: []string{member}})
			}
		case ComposeParallel:
			waves = append(waves, CompositionWave{Index: len(waves), Mode: string(ComposeParallel), Members: append([]string{}, c.Members...)})
		case ComposeConditional:
			if c.Condition == "" {
				return waves, fmt.Errorf("%w: conditional composition %s needs a condition", ErrInvalid, c.ID)
			}
			waves = append(waves, CompositionWave{Index: len(waves), Mode: string(ComposeConditional), Members: append([]string{}, c.Members...)})
		default:
			return waves, fmt.Errorf("%w: unknown composition mode %q", ErrInvalid, c.Mode)
		}
	}
	return waves, nil
}

func levelOf(d Definition) int {
	if d.Level > 0 {
		return d.Level
	}
	if d.TargetLevel > 0 {
		return d.TargetLevel
	}
	return 1
}

func hasGap(gaps []GapType, want GapType) bool {
	for _, gap := range gaps {
		if gap == want {
			return true
		}
	}
	return false
}

func uniqueGaps(in []GapType) []GapType {
	seen := map[GapType]bool{}
	out := []GapType{}
	for _, g := range in {
		if seen[g] {
			continue
		}
		seen[g] = true
		out = append(out, g)
	}
	return out
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
