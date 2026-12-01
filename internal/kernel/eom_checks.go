package kernel

import (
	"fmt"
	"sort"
	"strings"
)

// EOMFinding is one result of the nine enterprise-model checks. Blocking
// findings stop a release; warnings are visible but do not pretend the model
// is structurally invalid.
type EOMFinding struct {
	Check    string `json:"check"`
	Domain   string `json:"domain,omitempty"`
	Element  string `json:"element,omitempty"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// EOMCheck summarizes one of the nine checks from the EOM specification.
type EOMCheck struct {
	ID       string `json:"id"`
	Passed   bool   `json:"passed"`
	Blocking bool   `json:"blocking"`
	Detail   string `json:"detail,omitempty"`
}

// EOMValidation is the release-gate view of an enterprise model. It is more
// than a boolean: the compiler and the console can show exactly which
// business invariant failed and whether it should stop a release.
type EOMValidation struct {
	Passed   bool         `json:"passed"`
	Blocking int          `json:"blocking"`
	Warnings int          `json:"warnings"`
	Checks   []EOMCheck   `json:"checks"`
	Findings []EOMFinding `json:"findings,omitempty"`
}

var eomCheckOrder = []string{
	"strategic_alignment",
	"value_creation_completeness",
	"capability_coverage",
	"accountability_coverage",
	"behavioral_completeness",
	"data_completeness",
	"execution_feasibility",
	"governance_consistency",
	"outcome_measurability",
}

// ValidateEnterpriseModel runs the nine EOM checks and returns a structured
// report. Structural validation (domains, refs, graph) remains mandatory.
func (e EnterpriseModel) ValidateEnterpriseModel(pkg Package) EOMValidation {
	report := EOMValidation{Passed: true, Checks: []EOMCheck{}, Findings: []EOMFinding{}}
	if err := e.Validate(pkg); err != nil {
		report.add("structural", "", "", "blocking", err.Error())
		report.finish()
		return report
	}

	byDomain := map[string][]EOMElement{}
	allElements := map[string]EOMElement{}
	for _, domain := range eomDomainNames {
		items := e.Domain(domain)
		byDomain[domain] = items
		for _, item := range items {
			allElements[item.ID] = item
		}
	}
	refsOf := func(kind string, items []EOMElement) map[string]bool {
		out := map[string]bool{}
		for _, item := range items {
			for _, ref := range item.Refs {
				k, name := splitRef(ref)
				if k == kind && name != "" {
					out[name] = true
				}
			}
		}
		return out
	}
	capabilities := map[string]bool{}
	for _, c := range pkg.Capabilities {
		capabilities[c.ID] = true
	}
	for _, c := range pkg.CapabilityCatalog {
		capabilities[c.ID] = true
	}
	commands := map[string]Command{}
	for _, c := range pkg.Commands {
		commands[c.Name] = c
	}
	metrics := map[string]Metric{}
	for _, m := range pkg.Metrics {
		metrics[m.ID] = m
	}
	entities := map[string]bool{}
	for _, entity := range pkg.Entities {
		entities[entity.Name] = true
	}
	policies := map[string]bool{}
	for _, p := range pkg.Policies {
		policies[p.ID] = true
	}

	// 1. Strategic alignment: strategy must point at a measurable goal/metric.
	strategyMetrics := refsOf("metric", byDomain["strategy_model"])
	strategyGoals := refsOf("goal", byDomain["strategy_model"])
	for _, item := range byDomain["strategy_model"] {
		if len(item.Refs) == 0 {
			report.add("strategic_alignment", "strategy_model", item.ID, "warning",
				"strategy element has no goal or metric reference")
		}
	}
	report.check("strategic_alignment", len(strategyMetrics)+len(strategyGoals) > 0, false,
		fmt.Sprintf("%d strategy metric/goal references", len(strategyMetrics)+len(strategyGoals)))

	// 2. Value creation completeness: every executable activity must resolve to
	// a command or capability. This is the minimum for "can run".
	valueActivities := byDomain["value_creation_model"]
	activityWithAction := 0
	for _, item := range valueActivities {
		hasAction := false
		for _, ref := range item.Refs {
			kind, name := splitRef(ref)
			if (kind == "command" && commands[name].Name != "") || (kind == "capability" && capabilities[name]) {
				hasAction = true
				break
			}
		}
		if hasAction {
			activityWithAction++
		} else {
			report.add("value_creation_completeness", "value_creation_model", item.ID, "blocking",
				"value-creation activity has neither an executable command nor a capability")
		}
	}
	report.check("value_creation_completeness", len(valueActivities) > 0 && activityWithAction == len(valueActivities), true,
		fmt.Sprintf("%d/%d activities executable", activityWithAction, len(valueActivities)))

	// 3. Capability coverage: every capability reference must resolve.
	capRefs := refsOf("capability", allElementsSlice(byDomain))
	for capability := range capRefs {
		if !capabilities[capability] {
			report.add("capability_coverage", "capability_architecture", capability, "blocking",
				"capability reference does not resolve to an executable capability")
		}
	}
	report.check("capability_coverage", len(capRefs) > 0 && !report.has("capability_coverage", "blocking"), true,
		fmt.Sprintf("%d capability references resolved", len(capRefs)))

	// 4. Accountability coverage: each executable activity needs an owner,
	// either directly or through a Provides link from operating structure.
	owners := map[string]string{}
	for _, link := range e.Links {
		if link.Kind != "Provides" {
			continue
		}
		fromKind, fromName := splitRef(link.From)
		toKind, toName := splitRef(link.To)
		// Both directions are accepted because domain packs and generated
		// drafts use different writing conventions. Capability -> organization
		// is still a Provides link; direction must not decide accountability.
		orgID, capabilityID := "", ""
		if toKind == "capability" && isOrgKind(fromKind) {
			orgID, capabilityID = fromName, toName
		}
		if fromKind == "capability" && isOrgKind(toKind) {
			orgID, capabilityID = toName, fromName
		}
		if orgID == "" || capabilityID == "" {
			continue
		}
		for _, org := range byDomain["operating_structure"] {
			if org.ID == orgID && (org.Owner != "" || org.Name != "") {
				owners[capabilityID] = firstNonEmpty(org.Owner, org.Name)
			}
		}
	}
	for _, item := range valueActivities {
		owned := item.Owner != ""
		for _, ref := range item.Refs {
			kind, name := splitRef(ref)
			if kind == "capability" && owners[name] != "" {
				owned = true
			}
		}
		if !owned {
			report.add("accountability_coverage", "value_creation_model", item.ID, "blocking",
				"activity has no accountable owner or operating-structure Provides link")
		}
	}
	report.check("accountability_coverage", len(valueActivities) > 0 && !report.has("accountability_coverage", "blocking"), true,
		"all executable activities have accountable owners")

	// 5. Behavioral completeness: every command referenced by an activity must
	// declare a permission and a state transition.
	for _, item := range valueActivities {
		for _, ref := range item.Refs {
			kind, name := splitRef(ref)
			if kind != "command" {
				continue
			}
			command, ok := commands[name]
			if !ok {
				continue
			}
			if command.Permission == "" || len(command.From) == 0 || command.To == "" {
				report.add("behavioral_completeness", "value_creation_model", item.ID, "blocking",
					"referenced command "+name+" lacks permission or state transition")
			}
		}
	}
	report.check("behavioral_completeness", !report.has("behavioral_completeness", "blocking"), true,
		"referenced commands have permissions and transitions")

	// 6. Data completeness: entities used by value creation should have a data
	// contract. Missing contracts are a warning in v1 because a package may be
	// purely operational before its data contracts are published.
	entityRefs := refsOf("entity", allElementsSlice(byDomain))
	for entity := range entityRefs {
		if !entities[entity] {
			report.add("data_completeness", "market_customer_model", entity, "blocking",
				"entity reference does not resolve")
			continue
		}
		hasContract := false
		for _, dc := range pkg.DataContracts {
			if strings.HasPrefix(dc.ID, entity+".") || strings.EqualFold(dc.Name, entity) || normalizedName(dc.ID) == normalizedName(entity) || strings.Contains(normalizedName(dc.ID), normalizedName(entity)) {
				hasContract = true
				break
			}
		}
		if !hasContract {
			report.add("data_completeness", "market_customer_model", entity, "blocking",
				"entity has no data contract")
		}
	}
	report.check("data_completeness", !report.has("data_completeness", "blocking"), true,
		fmt.Sprintf("%d entity references resolved", len(entityRefs)))

	// 7. Execution feasibility: every capability must declare at least one
	// environment so a provider can be matched deterministically.
	for capability := range capRefs {
		found := false
		for _, c := range pkg.Capabilities {
			if c.ID == capability && len(c.Environments) > 0 {
				found = true
				break
			}
		}
		if !found {
			report.add("execution_feasibility", "capability_architecture", capability, "blocking",
				"capability does not declare an execution environment")
		}
	}
	report.check("execution_feasibility", !report.has("execution_feasibility", "blocking"), true,
		"capabilities declare execution environments")

	// 8. Governance consistency: every governance policy reference must resolve.
	for policy := range refsOf("policy", byDomain["governance_model"]) {
		if !policies[policy] {
			report.add("governance_consistency", "governance_model", policy, "blocking",
				"governance policy reference does not resolve")
		}
	}
	report.check("governance_consistency", !report.has("governance_consistency", "blocking"), true,
		"governance references resolve to executable policies")

	// 9. Outcome measurability: every performance element must reference a
	// declared metric, otherwise the model cannot evaluate success.
	perfMetrics := refsOf("metric", byDomain["performance_evolution_model"])
	for _, item := range byDomain["performance_evolution_model"] {
		hasMetric := false
		for _, ref := range item.Refs {
			kind, name := splitRef(ref)
			if kind == "metric" && metrics[name].ID != "" {
				hasMetric = true
				break
			}
		}
		if !hasMetric {
			report.add("outcome_measurability", "performance_evolution_model", item.ID, "blocking",
				"performance element does not reference a declared metric")
		}
	}
	report.check("outcome_measurability", len(perfMetrics) > 0 && !report.has("outcome_measurability", "blocking"), true,
		fmt.Sprintf("%d performance metrics resolved", len(perfMetrics)))

	// Provenance is not a ninth business check, but it is a release condition:
	// inferred elements without approval are visible and block a production
	// release when RequireApprovedEOM is used.
	for _, domain := range eomDomainNames {
		for _, item := range byDomain[domain] {
			if item.Provenance == nil {
				continue
			}
			if strings.EqualFold(item.Provenance.SourceType, "inferred") &&
				!strings.EqualFold(item.Provenance.Approval.Status, "approved") {
				report.add("provenance", domain, item.ID, "warning",
					"AI-inferred element has no human approval")
			}
		}
	}
	report.finish()
	return report
}

// RequireApprovedEOM is the production release gate for inferred EOM content.
func RequireApprovedEOM(e EnterpriseModel, pkg Package) error {
	report := e.ValidateEnterpriseModel(pkg)
	for _, finding := range report.Findings {
		if finding.Check == "provenance" && finding.Severity == "warning" {
			return fmt.Errorf("EOM element %s is inferred but not approved", finding.Element)
		}
	}
	if report.Blocking > 0 {
		return fmt.Errorf("EOM validation has %d blocking findings", report.Blocking)
	}
	return nil
}

func (r *EOMValidation) add(check, domain, element, severity, message string) {
	r.Findings = append(r.Findings, EOMFinding{
		Check: check, Domain: domain, Element: element, Severity: severity, Message: message,
	})
}

func normalizedName(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (r *EOMValidation) has(check, severity string) bool {
	for _, f := range r.Findings {
		if f.Check == check && f.Severity == severity {
			return true
		}
	}
	return false
}

func (r *EOMValidation) check(id string, passed, blocking bool, detail string) {
	r.Checks = append(r.Checks, EOMCheck{ID: id, Passed: passed, Blocking: blocking, Detail: detail})
}

func (r *EOMValidation) finish() {
	sort.SliceStable(r.Findings, func(i, j int) bool {
		if r.Findings[i].Check != r.Findings[j].Check {
			return r.Findings[i].Check < r.Findings[j].Check
		}
		return r.Findings[i].Element < r.Findings[j].Element
	})
	for _, f := range r.Findings {
		if f.Severity == "blocking" {
			r.Blocking++
		} else if f.Severity == "warning" {
			r.Warnings++
		}
	}
	for _, id := range eomCheckOrder {
		found := false
		for _, c := range r.Checks {
			if c.ID == id {
				found = true
				break
			}
		}
		if !found {
			r.Checks = append(r.Checks, EOMCheck{ID: id, Passed: false, Blocking: false, Detail: "not evaluated"})
		}
	}
	r.Passed = r.Blocking == 0
}

func allElementsSlice(domains map[string][]EOMElement) []EOMElement {
	out := []EOMElement{}
	for _, domain := range eomDomainNames {
		out = append(out, domains[domain]...)
	}
	return out
}

func splitRef(ref string) (string, string) {
	parts := strings.SplitN(strings.TrimSpace(ref), ":", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
}

func isOrgKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "org", "organization", "operating_structure", "operating-unit":
		return true
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
