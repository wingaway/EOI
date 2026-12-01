package intelligence

import (
	"fmt"
	"strings"
	"time"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

// DraftEntitySpec lets a caller describe more than one entity in an AI-assisted
// enterprise draft. A single-entity draft is still valid, but a real enterprise
// usually has at least a primary operating entity and a counterparty.
type DraftEntitySpec struct {
	Entity         string `json:"entity"`
	Open           string `json:"open"`
	Close          string `json:"close"`
	CapOpen        string `json:"cap_open"`
	CapClose       string `json:"cap_close"`
	MetricID       string `json:"metric_id"`
	MetricName     string `json:"metric_name"`
	GoalName       string `json:"goal_name"`
	WorkspaceTitle string `json:"workspace_title"`
}

// DraftModelMulti builds a multi-entity draft and then merges the independently
// validated packages into one compiled model. The first spec is the primary
// entity; later specs become additional entities, commands, capabilities,
// workspaces and EOM value-creation elements.
func DraftModelMulti(u *Understanding, opts DraftOptions, specs []DraftEntitySpec) (*ModelDraft, error) {
	if len(specs) == 0 {
		return DraftModel(u, opts)
	}
	if len(specs) == 1 {
		return buildDraft(u, opts, anchorFromSpec(specs[0]), "deterministic")
	}
	var merged *ModelDraft
	anchors := make([]draftAnchor, 0, len(specs))
	for index, spec := range specs {
		anchor := sanitizeAnchor(anchorFromSpec(spec))
		anchors = append(anchors, anchor)
		draft, err := buildDraft(u, opts, anchor, "deterministic:multi")
		if err != nil {
			return draft, err
		}
		if index == 0 {
			merged = draft
			continue
		}
		mergeDraftPackage(&merged.Package, draft.Package, anchor)
	}
	if merged == nil {
		return nil, fmt.Errorf("%w: no entity spec produced a draft", ErrModelDraft)
	}
	attachDraftAnchors(merged.Package.EOM, anchors[1:], opts.AccountableOwner)
	report, err := model.CompileDetailed(merged.Package)
	merged.Compilation = report
	if err != nil {
		merged.Status = "rejected"
		return merged, fmt.Errorf("%w: %v", ErrModelDraft, err)
	}
	merged.Digest = report.Digest
	merged.Status = "proposed"
	merged.CreatedAt = time.Now().UTC()
	return merged, nil
}

func sanitizeIdentifier(value string) string {
	value = strings.ToLower(pascalFrom(value))
	var b strings.Builder
	lastDot := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
			lastDot = false
			continue
		}
		if !lastDot {
			b.WriteByte('.')
			lastDot = true
		}
	}
	out := strings.Trim(b.String(), ".")
	if out == "" {
		return "record"
	}
	return out
}

func anchorFromSpec(spec DraftEntitySpec) draftAnchor {
	entity := pascalFrom(strings.TrimSpace(spec.Entity))
	if entity == "" {
		entity = "Record"
	}
	open := spec.Open
	if open == "" {
		open = entity + ".create"
	}
	closeCommand := spec.Close
	if closeCommand == "" {
		closeCommand = entity + ".close"
	}
	capOpen := spec.CapOpen
	if capOpen == "" {
		capOpen = entity + ".manage"
	}
	capClose := spec.CapClose
	if capClose == "" {
		capClose = entity + ".close"
	}
	metric := spec.MetricID
	if metric == "" {
		metric = entity + ".outcome"
	}
	metricName := spec.MetricName
	if metricName == "" {
		metricName = strings.ReplaceAll(entity, "_", " ") + " outcome"
	}
	goalName := spec.GoalName
	if goalName == "" {
		goalName = "Operate " + strings.ReplaceAll(entity, "_", " ")
	}
	workspace := spec.WorkspaceTitle
	if workspace == "" {
		workspace = strings.Title(strings.ReplaceAll(entity, "_", " ")) + " workspace"
	}
	return draftAnchor{
		Entity: entity, Open: open, Close: closeCommand, CapOpen: capOpen, CapClose: capClose,
		MetricID: metric, MetricName: metricName, GoalName: goalName, WorkspaceTitle: workspace,
	}
}

func mergeDraftPackage(dst *kernel.Package, src kernel.Package, anchor draftAnchor) {
	dst.Entities = append(dst.Entities, src.Entities...)
	dst.Commands = append(dst.Commands, src.Commands...)
	dst.Capabilities = append(dst.Capabilities, src.Capabilities...)
	dst.Metrics = append(dst.Metrics, src.Metrics...)
	dst.Goals = append(dst.Goals, src.Goals...)
	dst.Workspaces = append(dst.Workspaces, src.Workspaces...)
	dst.Policies = append(dst.Policies, src.Policies...)
	dst.DataContracts = append(dst.DataContracts, src.DataContracts...)
	dst.Relations = append(dst.Relations, kernel.Relation{
		Name: "serves_" + anchor.Entity, From: dst.Entities[0].Name, To: anchor.Entity, Cardinality: "many",
	})
}

func attachDraftAnchors(eom *kernel.EnterpriseModel, anchors []draftAnchor, owner string) {
	if eom == nil {
		return
	}
	for _, anchor := range anchors {
		attachDraftAnchor(eom, anchor, owner)
	}
}

func attachDraftAnchor(eom *kernel.EnterpriseModel, anchor draftAnchor, owner string) {
	if len(eom.StrategyModel) > 0 {
		eom.StrategyModel[0].Refs = appendUnique(eom.StrategyModel[0].Refs, "metric:"+anchor.MetricID)
	}
	creation := kernel.EOMElement{
		ID: "eom.creation." + sanitizeIdentifier(anchor.Entity), Name: "Operate " + anchor.Entity,
		Description: "Executable value-creation activity for " + anchor.Entity, Owner: owner,
		Refs:       []string{"command:" + anchor.Open, "capability:" + anchor.CapOpen},
		Provenance: &kernel.EOMProvenance{SourceType: "generated", Approval: kernel.EOMApproval{Status: "pending"}, Confidence: 70},
	}
	eom.ValueCreationModel = append(eom.ValueCreationModel, creation)
	if len(eom.CapabilityArchitecture) > 0 {
		eom.CapabilityArchitecture[0].Refs = appendUnique(eom.CapabilityArchitecture[0].Refs,
			"capability:"+anchor.CapOpen, "capability:"+anchor.CapClose)
	}
	if len(eom.OperatingStructure) > 0 {
		eom.OperatingStructure[0].Refs = appendUnique(eom.OperatingStructure[0].Refs,
			"entity:"+anchor.Entity, "workspace:ws."+strings.ToLower(anchor.Entity))
	}
	if len(eom.PerformanceEvolution) > 0 {
		eom.PerformanceEvolution[0].Refs = appendUnique(eom.PerformanceEvolution[0].Refs,
			"metric:"+anchor.MetricID, "workspace:ws."+strings.ToLower(anchor.Entity))
	}
	if len(eom.GovernanceModel) > 0 {
		eom.GovernanceModel[0].Refs = appendUnique(eom.GovernanceModel[0].Refs, "policy:policy."+anchor.CapOpen)
	}
	if len(eom.ValueCreationModel) > 1 && len(eom.CapabilityArchitecture) > 0 {
		eom.Links = append(eom.Links, kernel.EOMLink{
			From: creation.ID, To: eom.CapabilityArchitecture[0].ID, Kind: "Requires",
			Description: "generated entity activity requires a capability",
		})
	}
}

func appendUnique(values []string, additions ...string) []string {
	seen := map[string]bool{}
	for _, value := range values {
		seen[value] = true
	}
	for _, value := range additions {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		values = append(values, value)
	}
	return values
}
