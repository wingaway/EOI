package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"eoi/internal/erl"
	"eoi/internal/kernel"
)

var compilerStageNames = []string{
	"parsing",
	"type_checking",
	"semantic_validation",
	"dependency_analysis",
	"policy_validation",
	"compatibility_analysis",
	"test_generation",
	"packaging",
}

func newCompilation(pkg kernel.Package) *Compilation {
	report := &Compilation{
		ID: pkg.ID, Version: pkg.Version,
		Stages:       make([]CompileStage, len(compilerStageNames)),
		Dependencies: []string{}, Warnings: []string{},
	}
	for i, name := range compilerStageNames {
		report.Stages[i] = CompileStage{Name: name, Status: "skipped"}
	}
	return report
}

func markStage(report *Compilation, name, status, detail string) {
	for i := range report.Stages {
		if report.Stages[i].Name == name {
			report.Stages[i].Status = status
			report.Stages[i].Detail = detail
			return
		}
	}
}

// CompileDetailed runs all eight compiler stages. A failure marks the stage as
// failed, leaves later stages skipped, and still returns the report so callers
// can explain why a model was rejected.
func CompileDetailed(pkg kernel.Package) (*Compilation, error) {
	return compileDetailed(pkg, nil, nil)
}

// CompileDetailedSigned is the signed variant used by the model release API.
func CompileDetailedSigned(pkg kernel.Package, signer Signer) (*Compilation, error) {
	return compileDetailed(pkg, nil, signer)
}

// CompileEvolution compiles the next package against the live package and
// records a real compatibility stage instead of skipping it.
func CompileEvolution(base, next kernel.Package) (*Compilation, error) {
	return compileDetailed(next, &base, nil)
}

func CompileEvolutionSigned(base, next kernel.Package, signer Signer) (*Compilation, error) {
	return compileDetailed(next, &base, signer)
}

func compileDetailed(pkg kernel.Package, base *kernel.Package, signer Signer) (*Compilation, error) {
	report := newCompilation(pkg)
	markStage(report, "parsing", "passed", "package structure decoded")

	if err := checkTypes(pkg); err != nil {
		markStage(report, "type_checking", "failed", err.Error())
		return report, fmt.Errorf("compile model type_checking: %w", err)
	}
	markStage(report, "type_checking", "passed", "attribute, reference and enum types resolved against the package")

	if err := checkSemantics(pkg); err != nil {
		markStage(report, "semantic_validation", "failed", err.Error())
		return report, fmt.Errorf("compile model semantic_validation: %w", err)
	}
	markStage(report, "semantic_validation", "passed", "state machine, rules, events, activities and goals are coherent")

	report.Dependencies = DependenciesOf(pkg)
	report.DependencyGraph = DependencyGraphOf(pkg)
	if err := checkDependencies(pkg, report.DependencyGraph); err != nil {
		markStage(report, "dependency_analysis", "failed", err.Error())
		return report, fmt.Errorf("compile model dependency_analysis: %w", err)
	}
	markStage(report, "dependency_analysis", "passed", fmt.Sprintf("%d dependencies resolved", len(report.Dependencies)))

	if err := checkPolicies(pkg); err != nil {
		markStage(report, "policy_validation", "failed", err.Error())
		return report, fmt.Errorf("compile model policy_validation: %w", err)
	}
	markStage(report, "policy_validation", "passed", "permission, risk, approval, secret and AI separation rules are valid")

	if base == nil {
		markStage(report, "compatibility_analysis", "skipped", "no base package supplied")
	} else {
		compat := CheckCompatibility(*base, pkg)
		if !compat.Compatible {
			detail := strings.Join(compat.Breaking, "; ")
			markStage(report, "compatibility_analysis", "failed", detail)
			return report, fmt.Errorf("compile model compatibility_analysis: %s", detail)
		}
		detail := "compatible"
		if len(compat.Warnings) > 0 {
			detail = fmt.Sprintf("compatible with %d warning(s)", len(compat.Warnings))
			report.Warnings = append(report.Warnings, compat.Warnings...)
		}
		markStage(report, "compatibility_analysis", "passed", detail)
	}

	report.Tests = generateModelTests(pkg)
	results, err := runModelTests(pkg)
	report.TestResults = results
	if err != nil {
		markStage(report, "test_generation", "failed", err.Error())
		return report, fmt.Errorf("compile model test_generation: %w", err)
	}
	passed := 0
	for _, r := range results {
		if r.Status == "passed" {
			passed++
		}
	}
	markStage(report, "test_generation", "passed", fmt.Sprintf("%d/%d deterministic tests executed and passed", passed, len(results)))

	canonical, err := json.Marshal(pkg)
	if err != nil {
		markStage(report, "packaging", "failed", err.Error())
		return report, fmt.Errorf("compile model packaging: %w", err)
	}
	sum := sha256.Sum256(canonical)
	report.Digest = hex.EncodeToString(sum[:])
	report.Artifact = Artifact{
		MediaType: "application/vnd.eoi.model+json",
		SHA256:    report.Digest,
		Size:      len(canonical),
		Immutable: true,
	}
	if signer != nil {
		artifact, err := SignArtifact(pkg, signer)
		if err != nil {
			markStage(report, "packaging", "failed", err.Error())
			return report, fmt.Errorf("compile model packaging: %w", err)
		}
		report.Artifact = *artifact
	}
	if pkg.EOM != nil {
		report.EOMDomains = []string{
			"strategy_model", "market_customer_model", "value_proposition_model",
			"business_model", "value_creation_model", "capability_architecture",
			"operating_structure", "governance_model", "performance_evolution_model",
		}
		validation := pkg.EOM.ValidateEnterpriseModel(pkg)
		report.EOMValidation = &validation
		for _, finding := range validation.Findings {
			if finding.Severity == "warning" {
				report.Warnings = append(report.Warnings, "EOM "+finding.Check+": "+finding.Message)
			}
		}
	}
	markStage(report, "packaging", "passed", "canonical immutable package with sha256 and optional signature")

	if len(pkg.Workspaces) == 0 {
		report.Warnings = append(report.Warnings, "package declares no workspace")
	}
	for _, w := range pkg.Workspaces {
		if len(w.Sections) == 0 {
			report.Warnings = append(report.Warnings, "workspace "+w.ID+" has no experience sections; legacy fields/actions will be used")
		}
	}
	sort.Strings(report.Warnings)
	return report, nil
}

func checkTypes(pkg kernel.Package) error {
	if err := pkg.Validate(); err != nil {
		return err
	}
	entities := map[string]bool{}
	for _, e := range pkg.Entities {
		entities[e.Name] = true
	}
	for _, entity := range pkg.Entities {
		for _, attr := range entity.Attributes {
			if err := resolveAttributeType(attr.Type, entities, map[string]bool{}); err != nil {
				return fmt.Errorf("entity %s attribute %s: %w", entity.Name, attr.Name, err)
			}
		}
	}
	for _, contract := range pkg.DataContracts {
		for _, field := range contract.Fields {
			if err := resolveAttributeType(field.Type, entities, map[string]bool{}); err != nil {
				return fmt.Errorf("data contract %s field %s: %w", contract.ID, field.Name, err)
			}
		}
	}
	return nil
}

// resolveAttributeType is a real parser for reference<Entity>, enum<a|b>, and
// array<...>. It rejects dangling, empty and unknown references instead of
// accepting any string that starts with a known prefix.
func resolveAttributeType(t string, entities, contracts map[string]bool) error {
	raw := strings.TrimSpace(t)
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "reference<") {
		if !strings.HasSuffix(raw, ">") {
			return fmt.Errorf("reference type %q is missing >", t)
		}
		target := strings.TrimSpace(raw[len("reference<") : len(raw)-1])
		if target == "" {
			return fmt.Errorf("reference type %q has no target", t)
		}
		if strings.ContainsAny(target, "<>") {
			return fmt.Errorf("reference type %q has a nested target", t)
		}
		if !entities[target] && !contracts[target] {
			return fmt.Errorf("reference type %q points to unknown entity or contract %s", t, target)
		}
		return nil
	}
	if strings.HasPrefix(lower, "enum<") {
		if !strings.HasSuffix(raw, ">") {
			return fmt.Errorf("enum type %q is missing >", t)
		}
		body := raw[len("enum<") : len(raw)-1]
		values := strings.Split(body, "|")
		if len(values) < 2 {
			return fmt.Errorf("enum type %q needs at least two values", t)
		}
		seen := map[string]bool{}
		for _, v := range values {
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			if v == "" {
				return fmt.Errorf("enum type %q has an empty value", t)
			}
			if seen[v] {
				return fmt.Errorf("enum type %q repeats value %s", t, v)
			}
			seen[v] = true
		}
		return nil
	}
	if strings.HasPrefix(lower, "array<") {
		if !strings.HasSuffix(raw, ">") {
			return fmt.Errorf("array type %q is missing >", t)
		}
		inner := strings.TrimSpace(raw[len("array<") : len(raw)-1])
		if inner == "" {
			return fmt.Errorf("array type %q has no element type", t)
		}
		return resolveAttributeType(inner, entities, contracts)
	}
	if strings.ContainsAny(raw, "<>") {
		return fmt.Errorf("unsupported generic type %q", t)
	}
	switch lower {
	case "string", "text", "int", "integer", "int64", "float", "float64", "double",
		"decimal", "number", "bool", "boolean", "date", "datetime", "time", "timestamp",
		"json", "object", "array", "ref", "currency", "percentage":
		return nil
	default:
		return fmt.Errorf("unsupported type %q", t)
	}
}

func checkSemantics(pkg kernel.Package) error {
	if pkg.EOM != nil {
		validation := pkg.EOM.ValidateEnterpriseModel(pkg)
		if validation.Blocking > 0 {
			for _, finding := range validation.Findings {
				if finding.Severity == "blocking" {
					return fmt.Errorf("EOM %s: %s", finding.Check, finding.Message)
				}
			}
			return fmt.Errorf("EOM validation has %d blocking findings", validation.Blocking)
		}
	}
	caps := map[string]bool{}
	for _, c := range pkg.Capabilities {
		caps[c.ID] = true
	}
	for _, c := range pkg.CapabilityCatalog {
		caps[c.ID] = true
	}
	metrics := map[string]bool{}
	for _, m := range pkg.Metrics {
		metrics[m.ID] = true
	}
	_ = metrics
	for _, g := range pkg.Goals {
		if g.Capability != "" && !caps[g.Capability] {
			return fmt.Errorf("goal %s references unknown capability %s", g.ID, g.Capability)
		}
	}
	for _, c := range pkg.Commands {
		if strings.TrimSpace(c.Permission) == "" {
			return fmt.Errorf("command %s has no permission", c.Name)
		}
		if c.Risk != "" && !validRisk(c.Risk) {
			return fmt.Errorf("command %s has unknown risk %s", c.Name, c.Risk)
		}
	}
	for _, r := range pkg.Rules {
		if err := erl.Validate(r.Expression); err != nil {
			return fmt.Errorf("rule %s: %w", r.ID, err)
		}
	}
	for _, a := range pkg.Activities {
		if err := validateActivityDAG(pkg, a); err != nil {
			return err
		}
	}
	return nil
}

func validateActivityDAG(pkg kernel.Package, activity kernel.Activity) error {
	byID := map[string]kernel.Activity{}
	for _, a := range pkg.Activities {
		byID[a.ID] = a
	}
	visiting, done := map[string]bool{}, map[string]bool{}
	var walk func(string) error
	walk = func(id string) error {
		if done[id] {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("activity dependency cycle at %s", id)
		}
		visiting[id] = true
		for _, dep := range byID[id].DependsOn {
			if err := walk(dep); err != nil {
				return err
			}
		}
		visiting[id] = false
		done[id] = true
		return nil
	}
	return walk(activity.ID)
}

func checkDependencies(pkg kernel.Package, graph []DependencyNode) error {
	if len(DependenciesOf(pkg)) == 0 {
		return fmt.Errorf("package has no dependencies")
	}
	seen := map[string]bool{}
	for _, req := range pkg.Requires {
		req = strings.TrimSpace(req)
		if req == "" {
			return fmt.Errorf("empty requires entry")
		}
		at := strings.LastIndex(req, "@")
		if at <= 0 || at == len(req)-1 {
			return fmt.Errorf("requires entry %q must be id@version", req)
		}
		if seen[req] {
			return fmt.Errorf("duplicate requires entry %s", req)
		}
		seen[req] = true
	}
	if len(graph) == 0 {
		return fmt.Errorf("dependency graph is empty")
	}
	if err := validateDependencyGraph(graph); err != nil {
		return err
	}
	return nil
}

func checkPolicies(pkg kernel.Package) error {
	for _, cmd := range pkg.Commands {
		if (cmd.Risk == "R4" || cmd.Risk == "R5") && !cmd.RequiresApproval {
			return fmt.Errorf("high-risk command %s (%s) must require approval", cmd.Name, cmd.Risk)
		}
		for _, pre := range cmd.Preconditions {
			if err := erl.Validate(pre); err != nil {
				return fmt.Errorf("command %s precondition: %w", cmd.Name, err)
			}
		}
	}
	for _, p := range pkg.Policies {
		for _, perm := range p.Permissions {
			if perm == "*" || perm == "*:*" {
				return fmt.Errorf("policy %s uses wildcard permission %q", p.ID, perm)
			}
		}
	}
	for _, agent := range pkg.Agents {
		for _, tool := range agent.Tools {
			if tool == "*" {
				return fmt.Errorf("agent %s uses wildcard tool", agent.ID)
			}
		}
	}
	// AI separation: an agent may not both propose and approve the same
	// permission. A policy that allows an agent and a high-risk permission
	// must not be the only policy for that permission.
	agentRoles := map[string]bool{}
	for _, a := range pkg.Agents {
		agentRoles["agent:"+a.ID] = true
	}
	for _, pol := range pkg.Policies {
		if pol.Effect != "allow" {
			continue
		}
		hasAgent := false
		for _, role := range pol.Roles {
			if strings.HasPrefix(role, "agent:") || strings.HasPrefix(role, "ai") {
				hasAgent = true
			}
		}
		if !hasAgent {
			continue
		}
		for _, perm := range pol.Permissions {
			for _, cmd := range pkg.Commands {
				if cmd.Permission == perm && (cmd.Risk == "R4" || cmd.Risk == "R5" || cmd.RequiresApproval) {
					return fmt.Errorf("policy %s lets an AI role approve high-risk permission %s; separate proposer and approver", pol.ID, perm)
				}
			}
		}
	}
	// Secret scan over model-authored text. This is intentionally conservative
	// and scans for concrete credential shapes, not the words themselves.
	for _, text := range modelTexts(pkg) {
		if looksLikeSecret(text) {
			return fmt.Errorf("model contains a credential-like value: %s", redact(text))
		}
	}
	// High-risk scope: R5 must be approved and must not be callable by an
	// unauthenticated/default role through an allow policy.
	for _, cmd := range pkg.Commands {
		if cmd.Risk != "R5" {
			continue
		}
		found := false
		for _, pol := range pkg.Policies {
			if pol.Effect == "allow" && containsString(pol.Permissions, cmd.Permission) {
				found = true
				for _, role := range pol.Roles {
					if role == "anonymous" || role == "public" || role == "*" {
						return fmt.Errorf("R5 command %s is reachable by %q", cmd.Name, role)
					}
				}
			}
		}
		if !found {
			return fmt.Errorf("R5 command %s has no explicit allow policy", cmd.Name)
		}
	}
	return nil
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func modelTexts(pkg kernel.Package) []string {
	out := []string{pkg.ID, pkg.Version, pkg.Description}
	for _, e := range pkg.Entities {
		out = append(out, e.Name)
		for _, a := range e.Attributes {
			out = append(out, a.Name, a.Type)
		}
		// Description-like fields are not on Attribute; names/types are enough
		// for the credential-shape scan.
	}
	for _, c := range pkg.Commands {
		out = append(out, c.Name, c.Permission, c.Capability)
	}
	for _, r := range pkg.Rules {
		out = append(out, r.ID, r.Name, r.Message, r.Expression)
	}
	for _, p := range pkg.Policies {
		out = append(out, p.ID, p.Name)
	}
	for _, w := range pkg.Workspaces {
		out = append(out, w.ID, w.Name)
	}
	return out
}

func looksLikeSecret(s string) bool {
	lower := strings.ToLower(s)
	for _, marker := range []string{"-----begin private key", "akia", "sk_live_", "ghp_", "xoxb-", "bearer eyj"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	// Long base64/hex blobs are usually keys, not model text.
	if len(s) >= 48 {
		run := 0
		for _, r := range s {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '+' || r == '/' || r == '=' {
				run++
				if run >= 40 {
					return true
				}
			} else {
				run = 0
			}
		}
	}
	return false
}

func redact(s string) string {
	if len(s) <= 8 {
		return "***"
	}
	return s[:4] + "***" + s[len(s)-4:]
}

func validRisk(r string) bool {
	switch r {
	case "R1", "R2", "R3", "R4", "R5":
		return true
	default:
		return false
	}
}

func generateModelTests(pkg kernel.Package) []ModelTest {
	tests := []ModelTest{}
	seen := map[string]bool{}
	add := func(kind, target, description string) {
		id := "test:" + pkg.ID + ":" + kind + ":" + target
		if seen[id] {
			return
		}
		seen[id] = true
		tests = append(tests, ModelTest{ID: id, Kind: kind, Target: target, Description: description})
	}
	for _, entity := range pkg.Entities {
		add("entity", entity.Name, "initial state is declared and every transition target exists")
	}
	for _, command := range pkg.Commands {
		add("command", command.Name, "from/to states and permission are valid")
	}
	for _, metric := range pkg.Metrics {
		add("metric", metric.ID, "metric id, unit and target are declared")
	}
	for _, policy := range pkg.Policies {
		add("policy", policy.ID, "policy effect and permission scope are valid")
	}
	for _, rule := range pkg.Rules {
		add("rule", rule.ID, "rule expression parses and its entity/command references resolve")
	}
	for _, event := range pkg.Events {
		add("event", event.ID, "event type and required fields resolve to the model")
	}
	for _, activity := range pkg.Activities {
		add("activity", activity.ID, "activity goal, capability and dependencies resolve without a cycle")
	}
	for _, orchestration := range pkg.Orchestrations {
		add("orchestration", orchestration.ID, "orchestration references declared activities")
	}
	for _, workspace := range pkg.Workspaces {
		add("workspace", workspace.ID, "workspace fields and actions resolve to the model")
	}
	if pkg.EOM != nil {
		add("eom", pkg.EOM.ID, "all nine EOM domains and the value graph are valid")
	}
	return tests
}
