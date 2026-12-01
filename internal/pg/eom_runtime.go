package pg

import (
	"strconv"
	"strings"

	"eoi/internal/kernel"
	"eoi/internal/operating"
)

// eomBlueprintFor derives an executable activity graph from the enterprise
// operating model instead of from the package's convenience goal/activity
// lists. The EOM is the enterprise's declared operating model, so when it is
// present it wins: activities come from value_creation_model, owners from
// operating_structure (via Provides links), and sequencing from DependsOn
// links between value-creation elements.
//
// It returns nil when the EOM cannot speak to this objective (no element
// resolves to a capability the objective needs), in which case the caller
// keeps the previous derivation path. That fallback is recorded explicitly so
// a plan never pretends to be EOM-derived when it is not.
func eomBlueprintFor(pkg kernel.Package, obj operating.Objective) (*operating.ModelBlueprint, string) {
	if pkg.EOM == nil {
		return nil, ""
	}
	eom := *pkg.EOM
	commandCapability := map[string]string{}
	for _, command := range pkg.Commands {
		commandCapability[command.Name] = command.Capability
	}

	capabilityOf := map[string]string{}
	for _, elem := range eom.ValueCreationModel {
		for _, ref := range elem.Refs {
			kind, name := splitEOMRef(ref)
			switch kind {
			case "capability":
				capabilityOf[elem.ID] = name
			case "command":
				if capability := commandCapability[name]; capability != "" {
					capabilityOf[elem.ID] = capability
				}
			}
			if capabilityOf[elem.ID] != "" {
				break
			}
		}
	}

	ownerByCapability := map[string]string{}
	for _, link := range eom.Links {
		if link.Kind != "Provides" {
			continue
		}
		kind, capability := splitEOMRef(link.To)
		if kind != "capability" {
			continue
		}
		for _, org := range eom.OperatingStructure {
			if org.ID != link.From {
				continue
			}
			owner := org.Owner
			if owner == "" {
				owner = org.Name
			}
			if owner != "" {
				ownerByCapability[capability] = owner
			}
		}
	}

	// Only DependsOn edges between two executable activity elements sequence
	// work. Other link kinds describe value flow, not execution order.
	dependsOn := map[string][]string{}
	for _, link := range eom.Links {
		if link.Kind != "DependsOn" {
			continue
		}
		if capabilityOf[link.From] == "" || capabilityOf[link.To] == "" {
			continue
		}
		dependsOn[link.From] = append(dependsOn[link.From], link.To)
	}

	needed := map[string]bool{}
	for _, need := range obj.Needs {
		needed[need.Capability] = true
	}
	blueprint := &operating.ModelBlueprint{
		Goals:      []operating.ModelGoal{{ID: obj.ID, Metric: obj.Metric}},
		Guardrails: eomGuardrails(pkg, eom),
		PolicyRefs: eomPolicyRefs(eom),
	}
	activityIDs := []string{}
	orchestrationMode := ""
	for index, elem := range eom.ValueCreationModel {
		capability := capabilityOf[elem.ID]
		if capability == "" {
			continue
		}
		if len(needed) > 0 && !needed[capability] {
			continue
		}
		activityID := strings.TrimPrefix(elem.ID, "activity.")
		if activityID == "" {
			activityID = elem.ID
		}
		priority := len(eom.ValueCreationModel) - index
		if raw := elem.Attributes["priority"]; raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
				priority = parsed
			}
		}
		if orchestrationMode == "" {
			orchestrationMode = firstNonEmptyString(elem.Attributes["orchestration_mode"], elem.Attributes["mode"])
		}
		activity := operating.ModelActivity{
			ID:        activityID,
			Name:      elem.Name,
			Goal:      obj.ID,
			Priority:  priority,
			Condition: elem.Attributes["condition"],
			DependsOn: trimmedDependencies(dependsOn[elem.ID]),
			Tasks: []operating.ModelTask{{
				ID:         activityID,
				Name:       elem.Name,
				Capability: capability,
				Condition:  elem.Attributes["condition"],
			}},
		}
		blueprint.Activities = append(blueprint.Activities, activity)
		activityIDs = append(activityIDs, activityID)
	}
	if len(blueprint.Activities) == 0 {
		return nil, ""
	}
	if orchestrationMode == "" {
		orchestrationMode = "parallel"
	}
	blueprint.Orchestrations = []operating.ModelOrchestration{{
		ID: "orchestration:" + obj.ID, Goal: obj.ID, Mode: orchestrationMode, Activities: activityIDs,
	}}
	return blueprint, "eom:" + eom.ID + "@" + eom.Version + "/value_creation_model"
}

// withEOMOwners applies operating_structure ownership to the derived tasks so a
// plan's owner is the EOM's accountable unit, not an inference.
func withEOMOwners(pkg kernel.Package, activities []operating.Activity, fallbackOwner string) {
	if pkg.EOM == nil {
		return
	}
	eom := *pkg.EOM
	ownerByCapability := map[string]string{}
	for _, link := range eom.Links {
		if link.Kind != "Provides" {
			continue
		}
		kind, capability := splitEOMRef(link.To)
		if kind != "capability" {
			continue
		}
		for _, org := range eom.OperatingStructure {
			if org.ID == link.From {
				if org.Name != "" {
					ownerByCapability[capability] = org.Name
				}
			}
		}
	}
	for i := range activities {
		for j := range activities[i].Tasks {
			if owner := ownerByCapability[activities[i].Tasks[j].Capability]; owner != "" {
				activities[i].Tasks[j].Owner = owner
			} else if fallbackOwner != "" {
				activities[i].Tasks[j].Owner = fallbackOwner
			}
		}
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func trimmedDependencies(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, strings.TrimPrefix(id, "activity."))
	}
	return out
}

// eomGuardrails promotes performance_evolution_model into executable outcome
// constraints. A metric target becomes a minimum unless the element names it
// as a ceiling; the latter is represented by an explicit "max" prefix.
func eomGuardrails(pkg kernel.Package, eom kernel.EnterpriseModel) []operating.ModelGuardrail {
	metrics := map[string]kernel.Metric{}
	for _, metric := range pkg.Metrics {
		metrics[metric.ID] = metric
	}
	out := []operating.ModelGuardrail{}
	seen := map[string]bool{}
	for _, elem := range eom.PerformanceEvolution {
		for _, ref := range elem.Refs {
			kind, name := splitEOMRef(ref)
			metric, ok := metrics[name]
			if kind != "metric" || !ok {
				continue
			}
			key := metric.ID
			if seen[key] {
				continue
			}
			seen[key] = true
			guardrail := operating.ModelGuardrail{
				Name: elem.Name, Metric: metric.ID, Unit: metric.Unit,
			}
			if strings.HasPrefix(strings.ToLower(elem.Name), "max ") || strings.Contains(strings.ToLower(elem.Name), "ceiling") {
				guardrail.Max = metric.Target
			} else {
				guardrail.Min = metric.Target
			}
			out = append(out, guardrail)
		}
	}
	return out
}

func eomPolicyRefs(eom kernel.EnterpriseModel) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, elem := range eom.GovernanceModel {
		for _, ref := range elem.Refs {
			kind, name := splitEOMRef(ref)
			if kind == "policy" && name != "" && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

func splitEOMRef(ref string) (string, string) {
	parts := strings.SplitN(ref, ":", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return parts[0], parts[1]
}
