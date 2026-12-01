package intelligence

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

// The nine EOM domains are the only valid targets for enterprise facts. A
// fact that cannot be attached to a domain is not "understanding"; it is a
// note that must be reviewed by a human.
var eomDomains = []string{
	"strategy_model",
	"market_customer_model",
	"value_proposition_model",
	"business_model",
	"value_creation_model",
	"capability_architecture",
	"operating_structure",
	"governance_model",
	"performance_evolution_model",
}

var (
	ErrUnderstanding = errors.New("invalid enterprise understanding")
	ErrModelDraft    = errors.New("invalid model draft")
)

type Source struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	URI     string `json:"uri,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Excerpt string `json:"excerpt,omitempty"`
	Text    string `json:"text,omitempty"`
}

type FactInput struct {
	Domain     string   `json:"domain"`
	Statement  string   `json:"statement"`
	SourceIDs  []string `json:"source_ids"`
	Confidence int      `json:"confidence,omitempty"`
	Refs       []string `json:"refs,omitempty"`
}

type Fact struct {
	ID         string   `json:"id"`
	Domain     string   `json:"domain"`
	Statement  string   `json:"statement"`
	SourceIDs  []string `json:"source_ids"`
	Confidence int      `json:"confidence"`
	Refs       []string `json:"refs,omitempty"`
	Derived    bool     `json:"derived,omitempty"`
}

type DomainCoverage struct {
	Domain  string `json:"domain"`
	Facts   int    `json:"facts"`
	Covered bool   `json:"covered"`
}

type Gap struct {
	Domain      string `json:"domain"`
	Severity    string `json:"severity"`
	Description string `json:"description"`
}

type Understanding struct {
	ID          string           `json:"id"`
	TenantID    string           `json:"tenant_id"`
	Subject     string           `json:"subject"`
	Sources     []Source         `json:"sources"`
	Facts       []Fact           `json:"facts"`
	Coverage    []DomainCoverage `json:"coverage"`
	Gaps        []Gap            `json:"gaps"`
	Conflicts   []Conflict       `json:"conflicts,omitempty"`
	Confidence  int              `json:"confidence"`
	DerivedFrom string           `json:"derived_from,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
}

// Conflict records two sourced statements that cannot both be true. It is a
// first-class output: silently averaging contradictory facts is how a model
// becomes confident and wrong at the same time.
type Conflict struct {
	Domain      string   `json:"domain"`
	LeftFactID  string   `json:"left_fact_id"`
	RightFactID string   `json:"right_fact_id"`
	Left        string   `json:"left"`
	Right       string   `json:"right"`
	SourceIDs   []string `json:"source_ids,omitempty"`
	Reason      string   `json:"reason"`
}

type UnderstandRequest struct {
	TenantID  string      `json:"tenant_id"`
	Subject   string      `json:"subject"`
	Sources   []Source    `json:"sources"`
	Facts     []FactInput `json:"facts"`
	Documents []Document  `json:"documents,omitempty"`
}

// Document is the raw material for enterprise understanding. Text is accepted
// only when a matching Source with the same ID exists, so every extracted fact
// can be traced back to a concrete source.
type Document struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type domainKeyword struct {
	domain   string
	keywords []string
}

var domainKeywords = []domainKeyword{
	{"strategy_model", []string{"战略", "使命", "愿景", "strategy", "mission", "vision"}},
	{"market_customer_model", []string{"客户", "市场", "竞争", "customer", "market", "segment"}},
	{"value_proposition_model", []string{"价值主张", "产品", "服务", "差异化", "value proposition", "product", "service"}},
	{"business_model", []string{"收入", "成本", "定价", "利润", "revenue", "cost", "pricing", "margin"}},
	{"value_creation_model", []string{"采购", "生产", "交付", "销售", "供应链", "procure", "production", "delivery", "supply"}},
	{"capability_architecture", []string{"能力", "技能", "capability", "skill", "competency"}},
	{"operating_structure", []string{"组织", "活动", "资源", "地点", "organization", "operating", "resource", "site"}},
	{"governance_model", []string{"治理", "权限", "风险", "合规", "审批", "governance", "policy", "risk", "compliance"}},
	{"performance_evolution_model", []string{"指标", "目标", "结果", "绩效", "metric", "target", "outcome", "performance"}},
}

// Understand validates and normalizes enterprise facts. It deliberately does
// not infer facts that are absent: missing domains become explicit gaps, not
// invented model content.
func Understand(req UnderstandRequest) (*Understanding, error) {
	if strings.TrimSpace(req.TenantID) == "" || strings.TrimSpace(req.Subject) == "" {
		return nil, fmt.Errorf("%w: tenant and subject are required", ErrUnderstanding)
	}
	sources, sourceByID, err := normalizeSources(req.Sources)
	if err != nil {
		return nil, err
	}
	facts := req.Facts
	if len(facts) == 0 && len(req.Documents) > 0 {
		facts, err = extractFacts(req.Documents, sourceByID)
		if err != nil {
			return nil, err
		}
	}
	if len(facts) == 0 {
		return nil, fmt.Errorf("%w: at least one fact or document is required", ErrUnderstanding)
	}
	seen := map[string]bool{}
	outFacts := make([]Fact, 0, len(facts))
	covered := map[string]int{}
	for _, input := range facts {
		domain := strings.TrimSpace(input.Domain)
		if !validDomain(domain) {
			return nil, fmt.Errorf("%w: unknown EOM domain %q", ErrUnderstanding, domain)
		}
		statement := strings.TrimSpace(input.Statement)
		if statement == "" {
			return nil, fmt.Errorf("%w: fact statement is empty", ErrUnderstanding)
		}
		if len(input.SourceIDs) == 0 {
			return nil, fmt.Errorf("%w: fact %q has no source", ErrUnderstanding, statement)
		}
		for _, id := range input.SourceIDs {
			if _, ok := sourceByID[id]; !ok {
				return nil, fmt.Errorf("%w: fact %q references unknown source %s", ErrUnderstanding, statement, id)
			}
		}
		key := domain + "\x00" + strings.ToLower(statement)
		if seen[key] {
			continue
		}
		seen[key] = true
		confidence := input.Confidence
		if confidence == 0 {
			confidence = 60
		}
		if confidence < 0 || confidence > 100 {
			return nil, fmt.Errorf("%w: confidence must be 0..100", ErrUnderstanding)
		}
		outFacts = append(outFacts, Fact{
			ID: fmt.Sprintf("fact-%d", len(outFacts)+1), Domain: domain, Statement: statement,
			SourceIDs: append([]string(nil), input.SourceIDs...), Confidence: confidence,
			Refs: append([]string(nil), input.Refs...),
		})
		covered[domain]++
	}
	if len(outFacts) == 0 {
		return nil, fmt.Errorf("%w: no unique fact", ErrUnderstanding)
	}
	u := &Understanding{
		ID:       "understanding-" + time.Now().UTC().Format("20060102T150405.000000000"),
		TenantID: req.TenantID, Subject: req.Subject, Sources: sources, Facts: outFacts,
		Coverage: []DomainCoverage{}, Gaps: []Gap{}, CreatedAt: time.Now().UTC(),
	}
	total := 0
	for _, domain := range eomDomains {
		n := covered[domain]
		u.Coverage = append(u.Coverage, DomainCoverage{Domain: domain, Facts: n, Covered: n > 0})
		if n == 0 {
			severity := "medium"
			switch domain {
			case "strategy_model", "market_customer_model", "value_proposition_model", "capability_architecture", "governance_model":
				severity = "high"
			}
			u.Gaps = append(u.Gaps, Gap{Domain: domain, Severity: severity, Description: "no sourced fact covers this EOM domain; human input required"})
		}
	}
	for _, f := range outFacts {
		total += f.Confidence
	}
	u.Confidence = total / len(outFacts)
	u.Conflicts = detectConflicts(u.Facts)
	if len(u.Conflicts) > 0 {
		u.Confidence -= minInt(30, len(u.Conflicts)*10)
		if u.Confidence < 0 {
			u.Confidence = 0
		}
	}
	return u, nil
}

func detectConflicts(facts []Fact) []Conflict {
	out := []Conflict{}
	for i := 0; i < len(facts); i++ {
		for j := i + 1; j < len(facts); j++ {
			if facts[i].Domain != facts[j].Domain {
				continue
			}
			left := normalizeClaim(facts[i].Statement)
			right := normalizeClaim(facts[j].Statement)
			if left == "" || right == "" {
				continue
			}
			if hasNegation(facts[i].Statement) == hasNegation(facts[j].Statement) {
				continue
			}
			if left == right || strings.Contains(left, right) || strings.Contains(right, left) {
				sources := append([]string(nil), facts[i].SourceIDs...)
				sources = append(sources, facts[j].SourceIDs...)
				out = append(out, Conflict{
					Domain: facts[i].Domain, LeftFactID: facts[i].ID, RightFactID: facts[j].ID,
					Left: facts[i].Statement, Right: facts[j].Statement,
					SourceIDs: uniqueSourceIDs(sources), Reason: "one statement negates the other; human adjudication required",
				})
			}
		}
	}
	return out
}

func normalizeClaim(statement string) string {
	lower := strings.ToLower(statement)
	var b strings.Builder
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (r >= 0x4e00 && r <= 0x9fff) {
			b.WriteRune(r)
		}
	}
	value := b.String()
	for _, marker := range []string{"没有", "没有", "不得", "禁止", "不是", "无需", "未", "不", "no", "not", "never", "without"} {
		value = strings.ReplaceAll(value, marker, "")
	}
	return value
}

func hasNegation(statement string) bool {
	lower := strings.ToLower(statement)
	for _, marker := range []string{"没有", "不得", "禁止", "不是", "无需", "未", "不", " no ", " not ", "never", "without"} {
		if strings.Contains(" "+lower+" ", marker) {
			return true
		}
	}
	return false
}

func uniqueSourceIDs(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func normalizeSources(in []Source) ([]Source, map[string]Source, error) {
	byID := map[string]Source{}
	out := make([]Source, 0, len(in))
	for i, s := range in {
		if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.Title) == "" {
			return nil, nil, fmt.Errorf("%w: source %d id and title are required", ErrUnderstanding, i+1)
		}
		if _, ok := byID[s.ID]; ok {
			return nil, nil, fmt.Errorf("%w: duplicate source %s", ErrUnderstanding, s.ID)
		}
		if s.Kind == "" {
			s.Kind = "document"
		}
		byID[s.ID] = s
		out = append(out, s)
	}
	return out, byID, nil
}

// extractFacts is a conservative keyword extractor used when the caller only
// supplies documents. It is intentionally not presented as "AI understanding";
// confidence is low and humans must review the result.
func extractFacts(docs []Document, sourceByID map[string]Source) ([]FactInput, error) {
	var facts []FactInput
	for _, d := range docs {
		if _, ok := sourceByID[d.ID]; !ok {
			return nil, fmt.Errorf("%w: document %s has no matching source", ErrUnderstanding, d.ID)
		}
		for _, sentence := range splitSentences(d.Text) {
			domain := classifySentence(sentence)
			if domain == "" {
				continue
			}
			facts = append(facts, FactInput{Domain: domain, Statement: sentence, SourceIDs: []string{d.ID}, Confidence: 40})
		}
	}
	return facts, nil
}

func splitSentences(text string) []string {
	replacer := strings.NewReplacer("\r", "\n", "。", "\n", "！", "\n", "？", "\n", ".", "\n", "!", "\n", "?", "\n", ";", "\n", "；", "\n")
	var out []string
	for _, line := range strings.Split(replacer.Replace(text), "\n") {
		line = strings.TrimSpace(line)
		if len([]rune(line)) >= 4 {
			out = append(out, line)
		}
	}
	return out
}

func classifySentence(sentence string) string {
	lower := strings.ToLower(sentence)
	for _, dk := range domainKeywords {
		for _, kw := range dk.keywords {
			if strings.Contains(lower, strings.ToLower(kw)) {
				return dk.domain
			}
		}
	}
	return ""
}

func validDomain(domain string) bool {
	for _, d := range eomDomains {
		if d == domain {
			return true
		}
	}
	return false
}

// ModelDraft is a proposal, never a published model. The caller must still
// compile, obtain accountable approval and enter the normal release flow.
type ModelDraft struct {
	ID               string             `json:"id"`
	TenantID         string             `json:"tenant_id"`
	UnderstandingID  string             `json:"understanding_id"`
	AccountableOwner string             `json:"accountable_owner"`
	Status           string             `json:"status"`
	Package          kernel.Package     `json:"package"`
	Compilation      *model.Compilation `json:"compilation,omitempty"`
	Digest           string             `json:"digest,omitempty"`
	Gaps             []string           `json:"gaps,omitempty"`
	Derivation       string             `json:"derivation,omitempty"`
	CreatedAt        time.Time          `json:"created_at"`
}

type DraftOptions struct {
	ID               string
	AccountableOwner string
	Version          string
}

// draftAnchor is the enterprise-specific vocabulary of a draft. It is derived
// from the understanding's own facts (or proposed by an LLM and then
// sanitized), never hardcoded, so two enterprises cannot receive the same
// skeleton with only the tenant id changed.
type draftAnchor struct {
	Entity         string
	Open           string
	Close          string
	CapOpen        string
	CapClose       string
	MetricID       string
	MetricName     string
	GoalName       string
	WorkspaceTitle string
}

// DraftModel turns a reviewed understanding into a minimum executable model
// package. Missing domains are represented as explicit placeholders so the
// compiler can validate the structure without pretending the enterprise model
// is complete.
func DraftModel(u *Understanding, opts DraftOptions) (*ModelDraft, error) {
	return buildDraft(u, opts, deriveDraftAnchor(u), "deterministic")
}

func buildDraft(u *Understanding, opts DraftOptions, anchor draftAnchor, derivation string) (*ModelDraft, error) {
	if u == nil || strings.TrimSpace(u.ID) == "" || strings.TrimSpace(u.TenantID) == "" {
		return nil, fmt.Errorf("%w: understanding is required", ErrModelDraft)
	}
	if strings.TrimSpace(opts.AccountableOwner) == "" {
		return nil, fmt.Errorf("%w: accountable owner is required", ErrModelDraft)
	}
	if err := ValidateAccountableOwner(opts.AccountableOwner); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrModelDraft, err)
	}
	anchor = sanitizeAnchor(anchor)
	id := opts.ID
	if id == "" {
		id = "draft-" + strings.TrimSuffix(strings.TrimPrefix(u.ID, "understanding-"), "Z")
	}
	version := opts.Version
	if version == "" {
		version = "0.1.0"
	}
	pkg := kernel.Package{
		ID: id, Version: version,
		Description: "Model draft derived from understanding " + u.ID + "; not published",
		Entities: []kernel.Entity{{
			Name: anchor.Entity,
			Attributes: []kernel.Attribute{
				{Name: "name", Type: "string", Required: true},
				{Name: "owner", Type: "string", Required: true},
				{Name: "outcome", Type: "decimal"},
			},
			States: []string{"proposed", "active", "closed", "rejected"}, Initial: "proposed",
		}},
		Commands: []kernel.Command{
			{Name: anchor.Open, Entity: anchor.Entity, From: []string{"proposed"}, To: "active", Permission: anchor.CapOpen, Capability: anchor.CapOpen, Risk: "R2"},
			{Name: anchor.Close, Entity: anchor.Entity, From: []string{"active"}, To: "closed", Permission: anchor.CapClose, Capability: anchor.CapClose, Risk: "R2"},
		},
		Capabilities: []kernel.Capability{
			{ID: anchor.CapOpen, Environments: []string{"business", "human"}},
			{ID: anchor.CapClose, Environments: []string{"business", "human"}},
		},
		Metrics: []kernel.Metric{{ID: anchor.MetricID, Name: anchor.MetricName, Unit: "score", Target: 1}},
		Goals:   []kernel.Goal{{ID: "goal." + strings.ToLower(anchor.Entity), Name: anchor.GoalName, Owner: opts.AccountableOwner, Capability: anchor.CapOpen, Metric: anchor.MetricID, Target: 1}},
		Workspaces: []kernel.Workspace{{
			ID: "ws." + strings.ToLower(anchor.Entity), Name: anchor.WorkspaceTitle, Kind: "manager", Entity: anchor.Entity,
			Roles: []string{"manager"}, Fields: []string{"name", "owner", "outcome"},
			Actions:  []kernel.WorkspaceAction{{Name: anchor.Open, Permission: anchor.CapOpen}},
			Sections: []kernel.WorkspaceSection{{ID: "list", Title: anchor.WorkspaceTitle, Type: "list", Fields: []string{"name", "owner", "outcome"}, Actions: []string{anchor.Open}}},
		}},
		Policies: []kernel.Policy{{ID: "policy." + anchor.CapOpen, Name: anchor.Entity + " activation", Effect: "allow", Roles: []string{"manager"}, Permissions: []string{anchor.CapOpen}, Risk: "R2", MinTrust: 0, Environments: []string{"business"}}},
		DataContracts: []kernel.DataContract{{
			ID: strings.ToLower(anchor.Entity), Name: anchor.Entity, SystemOfRecord: "draft", Classification: "internal",
			Fields: []kernel.DataField{
				{Name: "name", Type: "string", Classification: "internal", Required: true},
				{Name: "owner", Type: "string", Classification: "internal", Required: true},
				{Name: "outcome", Type: "decimal", Classification: "internal"},
			},
		}},
		EOM: buildDraftEOM(u, id, version, anchor, opts.AccountableOwner),
	}
	report, err := model.CompileDetailed(pkg)
	draft := &ModelDraft{
		ID: id, TenantID: u.TenantID, UnderstandingID: u.ID, AccountableOwner: opts.AccountableOwner,
		Status: "proposed", Package: pkg, CreatedAt: time.Now().UTC(), Derivation: derivation,
	}
	for _, g := range u.Gaps {
		draft.Gaps = append(draft.Gaps, g.Domain+": "+g.Description)
	}
	if err != nil {
		draft.Status = "rejected"
		draft.Compilation = report
		return draft, fmt.Errorf("%w: %v", ErrModelDraft, err)
	}
	draft.Compilation = report
	draft.Digest = report.Digest
	return draft, nil
}

func buildDraftEOM(u *Understanding, pkgID, version string, anchor draftAnchor, owner string) *kernel.EnterpriseModel {
	elements := map[string][]kernel.EOMElement{}
	for _, domain := range eomDomains {
		facts := factsFor(u.Facts, domain)
		items := []kernel.EOMElement{}
		if len(facts) == 0 {
			items = append(items, kernel.EOMElement{
				ID: "eom." + shortDomain(domain) + ".gap", Name: "Unspecified " + shortDomain(domain),
				Description: "No sourced fact; requires human input", Owner: owner,
				Provenance: &kernel.EOMProvenance{SourceType: "unspecified", Approval: kernel.EOMApproval{Status: "pending"}},
			})
		} else {
			for i, f := range facts {
				if i >= 3 {
					break
				}
				name := f.Statement
				if len([]rune(name)) > 80 {
					name = string([]rune(name)[:80])
				}
				provenance := &kernel.EOMProvenance{
					SourceType: "inferred", Sources: append([]string(nil), f.SourceIDs...),
					Confidence: f.Confidence, Approval: kernel.EOMApproval{Status: "pending"},
				}
				items = append(items, kernel.EOMElement{
					ID: fmt.Sprintf("eom.%s.%d", shortDomain(domain), i+1), Name: name,
					Description: f.Statement, Owner: owner, Provenance: provenance,
				})
			}
		}
		elements[domain] = items
	}
	// Anchor the generated structure into the executable package. These
	// references are generated by this package, so they are always resolvable.
	strategy := elements["strategy_model"][0]
	valueProp := elements["value_proposition_model"][0]
	valueCreation := elements["value_creation_model"][0]
	capability := elements["capability_architecture"][0]
	operating := elements["operating_structure"][0]
	performance := elements["performance_evolution_model"][0]
	governance := elements["governance_model"][0]
	strategy.Refs = []string{"metric:" + anchor.MetricID}
	valueProp.Refs = []string{"capability:" + anchor.CapOpen}
	valueCreation.Refs = []string{"command:" + anchor.Open, "capability:" + anchor.CapOpen}
	capability.Refs = []string{"capability:" + anchor.CapOpen, "capability:" + anchor.CapClose}
	operating.Refs = []string{"entity:" + anchor.Entity, "workspace:ws." + strings.ToLower(anchor.Entity)}
	performance.Refs = []string{"metric:" + anchor.MetricID, "workspace:ws." + strings.ToLower(anchor.Entity)}
	governance.Refs = []string{"policy:policy." + anchor.CapOpen}
	elements["strategy_model"][0] = strategy
	elements["value_proposition_model"][0] = valueProp
	elements["value_creation_model"][0] = valueCreation
	elements["capability_architecture"][0] = capability
	elements["operating_structure"][0] = operating
	elements["performance_evolution_model"][0] = performance
	elements["governance_model"][0] = governance
	return &kernel.EnterpriseModel{
		ID: "eom." + pkgID, Version: version,
		StrategyModel: elements["strategy_model"], MarketCustomerModel: elements["market_customer_model"],
		ValuePropositionModel: elements["value_proposition_model"], BusinessModel: elements["business_model"],
		ValueCreationModel: elements["value_creation_model"], CapabilityArchitecture: elements["capability_architecture"],
		OperatingStructure: elements["operating_structure"], GovernanceModel: elements["governance_model"],
		PerformanceEvolution: elements["performance_evolution_model"],
		Links: []kernel.EOMLink{
			{From: strategy.ID, To: valueProp.ID, Kind: "DependsOn", Description: "strategy sets the value proposition"},
			{From: valueProp.ID, To: valueCreation.ID, Kind: "Creates", Description: "value proposition is created by activities"},
			{From: valueCreation.ID, To: capability.ID, Kind: "Requires", Description: "activities require capabilities"},
			{From: capability.ID, To: operating.ID, Kind: "Provides", Description: "capabilities are organized for operation"},
			{From: operating.ID, To: performance.ID, Kind: "Produces", Description: "operations produce outcomes"},
			{From: governance.ID, To: operating.ID, Kind: "DependsOn", Description: "governance sets operating boundaries"},
		},
	}
}

func factsFor(facts []Fact, domain string) []Fact {
	out := []Fact{}
	for _, f := range facts {
		if f.Domain == domain {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func shortDomain(domain string) string {
	switch domain {
	case "strategy_model":
		return "strategy"
	case "market_customer_model":
		return "market"
	case "value_proposition_model":
		return "value"
	case "business_model":
		return "business"
	case "value_creation_model":
		return "creation"
	case "capability_architecture":
		return "capability"
	case "operating_structure":
		return "operating"
	case "governance_model":
		return "governance"
	case "performance_evolution_model":
		return "performance"
	default:
		return strings.ReplaceAll(domain, "_", "-")
	}
}
