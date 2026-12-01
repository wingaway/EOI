// Package generator builds deterministic synthetic enterprise models by
// composing EOI primitives. It explores a small, reproducible slice of the
// model space: entity count, seed-varied workspace kinds and optional data
// contracts. The mutation suite is the falsifier that proves invalid
// compositions do not compile.
package generator

import (
	"fmt"
	"sort"

	"eoi/internal/kernel"
)

type Options struct {
	Seed         int64
	Entities     int
	IncludeEOM   bool
	IncludeData  bool
	Topology     string // chain (default), ring, star, mesh
	StateProfile string // simple (default), guarded
}

func DefaultOptions() Options {
	return Options{Seed: 1, Entities: 3, IncludeData: true, Topology: "chain", StateProfile: "simple"}
}

type Coverage struct {
	Primitives     []string `json:"primitives"`
	Entities       int      `json:"entities"`
	Commands       int      `json:"commands"`
	States         int      `json:"states"`
	Relations      int      `json:"relations"`
	Capabilities   int      `json:"capabilities"`
	Goals          int      `json:"goals"`
	Metrics        int      `json:"metrics"`
	Policies       int      `json:"policies"`
	Rules          int      `json:"rules"`
	Events         int      `json:"events"`
	Activities     int      `json:"activities"`
	Orchestrations int      `json:"orchestrations"`
	Workspaces     int      `json:"workspaces"`
	Sections       int      `json:"sections"`
}

// Generate returns a deterministic, compiler-valid model package. Names are
// deliberately generic: Entity0, ActivateEntity0, goal_entity0. No industry
// term is allowed to enter the generated package.
func Generate(opts Options) (kernel.Package, error) {
	if opts.Entities <= 0 {
		return kernel.Package{}, fmt.Errorf("generator: entities must be positive")
	}
	if opts.Entities > 64 {
		return kernel.Package{}, fmt.Errorf("generator: entities must be <= 64")
	}
	topology := opts.Topology
	if topology == "" {
		topology = "chain"
	}
	switch topology {
	case "chain", "ring", "star", "mesh":
	default:
		return kernel.Package{}, fmt.Errorf("generator: unknown topology %q (want chain, ring, star or mesh)", topology)
	}
	stateProfile := opts.StateProfile
	if stateProfile == "" {
		stateProfile = "simple"
	}
	switch stateProfile {
	case "simple", "guarded":
	default:
		return kernel.Package{}, fmt.Errorf("generator: unknown state profile %q (want simple or guarded)", stateProfile)
	}
	entityCount := opts.Entities
	kindOffset := int(opts.Seed % 4)
	if kindOffset < 0 {
		kindOffset += 4
	}

	pkg := kernel.Package{
		ID:          "generated.enterprise",
		Version:     "1.0.0",
		Description: "Synthetic enterprise model generated from EOI primitives; no industry semantics.",
		Requires:    []string{"core.model@1", "core.runtime@1", "core.semantics@1"},
	}

	for i := 0; i < entityCount; i++ {
		name := fmt.Sprintf("Entity%d", i)
		states := []string{"draft", "active", "closed"}
		if stateProfile == "guarded" {
			states = []string{"draft", "active", "suspended", "closed"}
		}
		pkg.Entities = append(pkg.Entities, kernel.Entity{
			Name: name,
			Attributes: []kernel.Attribute{
				{Name: "name", Type: "string", Required: true},
				{Name: "amount", Type: "decimal", Required: true},
				{Name: "note", Type: "string"},
			},
			States:  states,
			Initial: "draft",
		})
	}
	for i := 0; i < entityCount; i++ {
		entity := fmt.Sprintf("Entity%d", i)
		activate := fmt.Sprintf("ActivateEntity%d", i)
		closeCmd := fmt.Sprintf("CloseEntity%d", i)
		pkg.Capabilities = append(pkg.Capabilities,
			kernel.Capability{ID: "entity" + fmt.Sprint(i) + ".activate", Environments: []string{"business", "human"}},
			kernel.Capability{ID: "entity" + fmt.Sprint(i) + ".close", Environments: []string{"business", "software"}},
		)
		pkg.Commands = append(pkg.Commands,
			kernel.Command{
				Name: activate, Entity: entity, From: []string{"draft"}, To: "active",
				Permission: "entity" + fmt.Sprint(i) + ".activate", Capability: "entity" + fmt.Sprint(i) + ".activate",
				Risk: "R1", Preconditions: []string{"self.amount > 0"},
			},
			kernel.Command{
				Name: closeCmd, Entity: entity, From: []string{"active"}, To: "closed",
				Permission: "entity" + fmt.Sprint(i) + ".close", Capability: "entity" + fmt.Sprint(i) + ".close",
				Risk: "R2",
			},
		)
		if stateProfile == "guarded" {
			suspend := fmt.Sprintf("SuspendEntity%d", i)
			resume := fmt.Sprintf("ResumeEntity%d", i)
			pkg.Capabilities = append(pkg.Capabilities,
				kernel.Capability{ID: "entity" + fmt.Sprint(i) + ".suspend", Environments: []string{"business", "human"}},
				kernel.Capability{ID: "entity" + fmt.Sprint(i) + ".resume", Environments: []string{"business", "human"}},
			)
			pkg.Commands = append(pkg.Commands,
				kernel.Command{
					Name: suspend, Entity: entity, From: []string{"active"}, To: "suspended",
					Permission: "entity" + fmt.Sprint(i) + ".suspend", Capability: "entity" + fmt.Sprint(i) + ".suspend", Risk: "R2",
				},
				kernel.Command{
					Name: resume, Entity: entity, From: []string{"suspended"}, To: "active",
					Permission: "entity" + fmt.Sprint(i) + ".resume", Capability: "entity" + fmt.Sprint(i) + ".resume", Risk: "R2",
				},
			)
		}
		pkg.Metrics = append(pkg.Metrics, kernel.Metric{
			ID: fmt.Sprintf("entity%d_throughput", i), Name: fmt.Sprintf("Entity%d throughput", i), Unit: "count", Target: 100,
		})
		pkg.Goals = append(pkg.Goals, kernel.Goal{
			ID: fmt.Sprintf("goal_entity%d", i), Name: fmt.Sprintf("Operate Entity%d", i), Owner: "human:owner",
			Capability: "entity" + fmt.Sprint(i) + ".activate", Metric: fmt.Sprintf("entity%d_throughput", i), Target: 100,
		})
		pkg.Rules = append(pkg.Rules, kernel.Rule{
			ID: fmt.Sprintf("entity%d_amount_nonnegative", i), Name: "amount must be positive",
			Kind: "constraint", Entity: entity, Expression: "self.amount > 0",
			Effect: "require", Message: "amount must be positive",
		})
		pkg.Events = append(pkg.Events, kernel.EventContract{
			ID: fmt.Sprintf("entity%d_activated", i), Name: "entity activated", Entity: entity,
			Command: activate, Type: "Entity.Activated", RequiredFields: []string{"amount"},
		})
		pkg.Events = append(pkg.Events, kernel.EventContract{
			ID: fmt.Sprintf("entity%d_closed", i), Name: "entity closed", Entity: entity,
			Command: closeCmd, Type: "Entity.Closed", RequiredFields: []string{"amount"},
		})
		if stateProfile == "guarded" {
			suspend := fmt.Sprintf("SuspendEntity%d", i)
			resume := fmt.Sprintf("ResumeEntity%d", i)
			pkg.Events = append(pkg.Events,
				kernel.EventContract{
					ID: fmt.Sprintf("entity%d_suspended", i), Name: "entity suspended", Entity: entity,
					Command: suspend, Type: "Entity.Suspended", RequiredFields: []string{"name"},
				},
				kernel.EventContract{
					ID: fmt.Sprintf("entity%d_resumed", i), Name: "entity resumed", Entity: entity,
					Command: resume, Type: "Entity.Resumed", RequiredFields: []string{"name"},
				},
			)
		}
	}
	for i := 0; i+1 < entityCount; i++ {
		pkg.Relations = append(pkg.Relations, kernel.Relation{
			Name: fmt.Sprintf("entity%d_links_entity%d", i, i+1),
			From: fmt.Sprintf("Entity%d", i), To: fmt.Sprintf("Entity%d", i+1), Cardinality: "many",
		})
	}
	switch topology {
	case "ring":
		if entityCount > 2 {
			pkg.Relations = append(pkg.Relations, kernel.Relation{
				Name: fmt.Sprintf("entity%d_links_entity%d", entityCount-1, 0),
				From: fmt.Sprintf("Entity%d", entityCount-1), To: "Entity0", Cardinality: "many",
			})
		}
	case "star":
		pkg.Relations = nil
		for i := 1; i < entityCount; i++ {
			pkg.Relations = append(pkg.Relations, kernel.Relation{
				Name: fmt.Sprintf("entity0_links_entity%d", i),
				From: "Entity0", To: fmt.Sprintf("Entity%d", i), Cardinality: "many",
			})
		}
	case "mesh":
		pkg.Relations = nil
		for i := 0; i < entityCount; i++ {
			for j := i + 1; j < entityCount; j++ {
				pkg.Relations = append(pkg.Relations, kernel.Relation{
					Name: fmt.Sprintf("entity%d_links_entity%d", i, j),
					From: fmt.Sprintf("Entity%d", i), To: fmt.Sprintf("Entity%d", j), Cardinality: "many",
				})
			}
		}
	}
	if entityCount == 1 {
		pkg.Relations = append(pkg.Relations, kernel.Relation{
			Name: "entity0_self", From: "Entity0", To: "Entity0", Cardinality: "one",
		})
	}
	if opts.IncludeData {
		for i := 0; i < entityCount; i++ {
			pkg.DataContracts = append(pkg.DataContracts, kernel.DataContract{
				ID: fmt.Sprintf("entity%d.v1", i), Name: fmt.Sprintf("Entity%d", i), SystemOfRecord: "core",
				Classification: "internal", Fields: []kernel.DataField{
					{Name: "name", Type: "string", Classification: "internal", Required: true},
					{Name: "amount", Type: "decimal", Classification: "internal", Required: true},
				},
			})
		}
	}
	pkg.Agents = append(pkg.Agents, kernel.AgentProfile{
		ID: "agent.generated", Name: "Generated agent", Model: "deterministic",
		Tools: []string{"model.read", "runtime.execute"}, MaxSteps: 8, BudgetCents: 0, Risk: "R1",
	})
	permissions := make([]string, 0, entityCount)
	for i := 0; i < entityCount; i++ {
		permissions = append(permissions, fmt.Sprintf("entity%d.activate", i))
	}
	pkg.Policies = append(pkg.Policies,
		kernel.Policy{ID: "allow_operator", Name: "Allow operator", Effect: "allow", Roles: []string{"operator"}, Permissions: permissions, Risk: "R1"},
		kernel.Policy{ID: "deny_r4", Name: "Deny R4", Effect: "deny", Risk: "R4"},
	)
	for i := 0; i < entityCount; i++ {
		entity := fmt.Sprintf("Entity%d", i)
		workspaceID := fmt.Sprintf("workspace_entity%d", i)
		activate := fmt.Sprintf("ActivateEntity%d", i)
		closeCmd := fmt.Sprintf("CloseEntity%d", i)
		actions := []kernel.WorkspaceAction{
			{Name: activate, Permission: "entity" + fmt.Sprint(i) + ".activate"},
			{Name: closeCmd, Permission: "entity" + fmt.Sprint(i) + ".close"},
		}
		actionNames := []string{activate, closeCmd}
		if stateProfile == "guarded" {
			suspend := fmt.Sprintf("SuspendEntity%d", i)
			resume := fmt.Sprintf("ResumeEntity%d", i)
			actions = append(actions,
				kernel.WorkspaceAction{Name: suspend, Permission: "entity" + fmt.Sprint(i) + ".suspend"},
				kernel.WorkspaceAction{Name: resume, Permission: "entity" + fmt.Sprint(i) + ".resume"},
			)
			actionNames = append(actionNames, suspend, resume)
		}
		pkg.Workspaces = append(pkg.Workspaces, kernel.Workspace{
			ID: workspaceID, Name: fmt.Sprintf("Entity%d workspace", i), Kind: workspaceKind(i + kindOffset),
			Entity: entity, Roles: []string{"operator", "manager"},
			Fields:  []string{"name", "amount", "state"},
			Actions: actions,
			Sections: []kernel.WorkspaceSection{
				{ID: "list", Title: "Records", Type: "list", Fields: []string{"name", "amount", "state"}},
				{ID: "detail", Title: "Record", Type: "detail", Fields: []string{"name", "amount", "state"}},
				{ID: "form", Title: "Edit", Type: "form", Fields: []string{"name", "amount"}},
				{ID: "metric", Title: "Metric", Type: "metric"},
				{ID: "timeline", Title: "Timeline", Type: "timeline"},
				{ID: "actions", Title: "Actions", Type: "actions", Actions: actionNames},
			},
		})
		pkg.Activities = append(pkg.Activities, kernel.Activity{
			ID: fmt.Sprintf("activity_entity%d", i), Name: fmt.Sprintf("Run Entity%d", i),
			Goal: fmt.Sprintf("goal_entity%d", i), Capability: "entity" + fmt.Sprint(i) + ".activate",
			Tasks: []kernel.ActivityTask{
				{ID: "prepare", Name: "Prepare", Capability: "entity" + fmt.Sprint(i) + ".activate"},
				{ID: "execute", Name: "Execute", Capability: "entity" + fmt.Sprint(i) + ".close", DependsOn: []string{"prepare"}},
			},
		})
		pkg.Orchestrations = append(pkg.Orchestrations, kernel.Orchestration{
			ID: fmt.Sprintf("orchestration_entity%d", i), Name: fmt.Sprintf("Orchestrate Entity%d", i),
			Goal: fmt.Sprintf("goal_entity%d", i), Mode: "sequential",
			Activities: []string{fmt.Sprintf("activity_entity%d", i)},
		})
	}
	if opts.IncludeEOM {
		// EOM generation is intentionally not guessed. A self-consistent EOM
		// requires provenance and approval evidence, which belongs to the
		// self-model fixture rather than random model generation.
		return pkg, fmt.Errorf("generator: EOM generation is not implemented; use spec/self-model.json")
	}
	if err := pkg.Validate(); err != nil {
		return kernel.Package{}, fmt.Errorf("generator produced invalid package: %w", err)
	}
	return pkg, nil
}

func workspaceKind(i int) string {
	kinds := []string{"employee", "manager", "operations", "governance"}
	return kinds[i%len(kinds)]
}

func Cover(pkg kernel.Package) Coverage {
	primitives := map[string]bool{}
	if len(pkg.Entities) > 0 {
		primitives["entity"] = true
	}
	for _, e := range pkg.Entities {
		if len(e.Attributes) > 0 {
			primitives["attribute"] = true
		}
	}
	if len(pkg.Commands) > 0 {
		primitives["command"] = true
	}
	for _, e := range pkg.Entities {
		if len(e.States) > 0 {
			primitives["state"] = true
		}
	}
	if len(pkg.Relations) > 0 {
		primitives["relation"] = true
	}
	if len(pkg.Capabilities) > 0 {
		primitives["capability"] = true
	}
	if len(pkg.Goals) > 0 {
		primitives["goal"] = true
	}
	if len(pkg.Metrics) > 0 {
		primitives["metric"] = true
	}
	if len(pkg.Policies) > 0 {
		primitives["policy"] = true
	}
	if len(pkg.Rules) > 0 {
		primitives["rule"] = true
	}
	if len(pkg.Events) > 0 {
		primitives["event"] = true
	}
	if len(pkg.Activities) > 0 {
		primitives["activity"] = true
	}
	if len(pkg.Orchestrations) > 0 {
		primitives["orchestration"] = true
	}
	if len(pkg.Workspaces) > 0 {
		primitives["workspace"] = true
	}
	for _, w := range pkg.Workspaces {
		if len(w.Sections) > 0 {
			primitives["section"] = true
		}
	}
	if len(pkg.DataContracts) > 0 {
		primitives["data_contract"] = true
	}
	if len(pkg.Agents) > 0 {
		primitives["agent"] = true
	}
	if pkg.EOM != nil {
		primitives["eom"] = true
	}
	states := 0
	sections := 0
	for _, e := range pkg.Entities {
		states += len(e.States)
	}
	for _, w := range pkg.Workspaces {
		sections += len(w.Sections)
	}
	keys := make([]string, 0, len(primitives))
	for key := range primitives {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return Coverage{
		Primitives: keys, Entities: len(pkg.Entities), Commands: len(pkg.Commands), States: states,
		Relations: len(pkg.Relations), Capabilities: len(pkg.Capabilities), Goals: len(pkg.Goals),
		Metrics: len(pkg.Metrics), Policies: len(pkg.Policies), Rules: len(pkg.Rules), Events: len(pkg.Events),
		Activities: len(pkg.Activities), Orchestrations: len(pkg.Orchestrations), Workspaces: len(pkg.Workspaces),
		Sections: sections,
	}
}
