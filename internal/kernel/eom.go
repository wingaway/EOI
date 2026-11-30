package kernel

import (
	"fmt"
	"strings"
)

// EOMElement is a reference-style element inside one of the nine EOM domains.
// It deliberately does not redefine entities, commands or capabilities; it
// only declares the enterprise's selected operating model and links it to the
// executable package through Refs.
type EOMElement struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Owner       string   `json:"owner,omitempty"`
	Refs        []string `json:"refs,omitempty"`
}

// EOMLink is one edge of the Value Creation Graph. The eight kinds in the EOI
// specification are accepted; the graph is intentionally not a BPM workflow.
type EOMLink struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Kind        string `json:"kind"`
	Description string `json:"description,omitempty"`
}

// EnterpriseModel is the EOM package. It is optional for a single model pack,
// but when present it must contain all nine domains and a valid value graph.
type EnterpriseModel struct {
	ID                     string       `json:"eom_id"`
	Version                string       `json:"version"`
	StrategyModel          []EOMElement `json:"strategy_model"`
	MarketCustomerModel    []EOMElement `json:"market_customer_model"`
	ValuePropositionModel  []EOMElement `json:"value_proposition_model"`
	BusinessModel          []EOMElement `json:"business_model"`
	ValueCreationModel     []EOMElement `json:"value_creation_model"`
	CapabilityArchitecture []EOMElement `json:"capability_architecture"`
	OperatingStructure     []EOMElement `json:"operating_structure"`
	GovernanceModel        []EOMElement `json:"governance_model"`
	PerformanceEvolution   []EOMElement `json:"performance_evolution_model"`
	Links                  []EOMLink    `json:"links,omitempty"`
}

var eomDomainNames = []string{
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

var eomLinkKinds = map[string]bool{
	"Creates":    true,
	"Consumes":   true,
	"Transforms": true,
	"Requires":   true,
	"Provides":   true,
	"DependsOn":  true,
	"Produces":   true,
	"Measures":   true,
}

// Domain returns the elements of a named EOM domain.
func (e EnterpriseModel) Domain(name string) []EOMElement {
	switch name {
	case "strategy_model":
		return e.StrategyModel
	case "market_customer_model":
		return e.MarketCustomerModel
	case "value_proposition_model":
		return e.ValuePropositionModel
	case "business_model":
		return e.BusinessModel
	case "value_creation_model":
		return e.ValueCreationModel
	case "capability_architecture":
		return e.CapabilityArchitecture
	case "operating_structure":
		return e.OperatingStructure
	case "governance_model":
		return e.GovernanceModel
	case "performance_evolution_model":
		return e.PerformanceEvolution
	default:
		return nil
	}
}

// Validate checks the EOM's internal structure and its references into the
// executable package. It does not require every domain to be populated, but it
// rejects an empty EOM and unknown or dangling references.
func (e EnterpriseModel) Validate(pkg Package) error {
	if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.Version) == "" {
		return fmt.Errorf("EOM id and version are required")
	}
	elements := map[string]EOMElement{}
	for _, domain := range eomDomainNames {
		items := e.Domain(domain)
		if len(items) == 0 {
			return fmt.Errorf("EOM domain %s is empty", domain)
		}
		for _, item := range items {
			if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Name) == "" {
				return fmt.Errorf("EOM %s element id and name are required", domain)
			}
			if _, exists := elements[item.ID]; exists {
				return fmt.Errorf("EOM duplicate element %s", item.ID)
			}
			elements[item.ID] = item
			for _, ref := range item.Refs {
				if err := validateEOMRef(pkg, ref); err != nil {
					return fmt.Errorf("EOM element %s: %w", item.ID, err)
				}
			}
		}
	}
	links := map[string]bool{}
	for _, link := range e.Links {
		if _, ok := elements[link.From]; !ok {
			return fmt.Errorf("EOM link from unknown element %s", link.From)
		}
		if _, ok := elements[link.To]; !ok {
			return fmt.Errorf("EOM link to unknown element %s", link.To)
		}
		if !eomLinkKinds[link.Kind] {
			return fmt.Errorf("EOM link %s -> %s has unknown kind %s", link.From, link.To, link.Kind)
		}
		key := link.From + "\x00" + link.To + "\x00" + link.Kind
		if links[key] {
			return fmt.Errorf("EOM duplicate link %s -> %s (%s)", link.From, link.To, link.Kind)
		}
		links[key] = true
	}
	if len(e.Links) == 0 {
		return fmt.Errorf("EOM value creation graph has no links")
	}
	return nil
}

func validateEOMRef(pkg Package, ref string) error {
	parts := strings.SplitN(ref, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("reference %q must be kind:name", ref)
	}
	kind, name := parts[0], parts[1]
	switch kind {
	case "entity":
		for _, x := range pkg.Entities {
			if x.Name == name {
				return nil
			}
		}
	case "command":
		for _, x := range pkg.Commands {
			if x.Name == name {
				return nil
			}
		}
	case "capability":
		for _, x := range pkg.Capabilities {
			if x.ID == name {
				return nil
			}
		}
		for _, x := range pkg.CapabilityCatalog {
			if x.ID == name {
				return nil
			}
		}
	case "metric":
		for _, x := range pkg.Metrics {
			if x.ID == name {
				return nil
			}
		}
	case "policy":
		for _, x := range pkg.Policies {
			if x.ID == name {
				return nil
			}
		}
	case "workspace":
		for _, x := range pkg.Workspaces {
			if x.ID == name {
				return nil
			}
		}
	case "data_contract":
		for _, x := range pkg.DataContracts {
			if x.ID == name {
				return nil
			}
		}
	case "agent":
		for _, x := range pkg.Agents {
			if x.ID == name {
				return nil
			}
		}
	case "goal", "objective", "activity", "task", "execution", "session", "evidence", "device", "role":
		// These are runtime objects owned by the operating/EEP/device layers.
		// The prefix is explicit, so a typo in the kind is still rejected below.
		return nil
	default:
		return fmt.Errorf("reference %q uses undeclared kind %q", ref, kind)
	}
	return fmt.Errorf("reference %q does not resolve in package %s", ref, pkg.ID)
}
