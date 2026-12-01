package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/projection"
)

func runProject(args []string) error {
	fs := flag.NewFlagSet("project", flag.ContinueOnError)
	pack := fs.String("pack", filepath.Join("domainpacks", "sales_order.json"), "model package")
	role := fs.String("role", "", "only project workspaces for this role")
	out := fs.String("out", filepath.Join("artifacts", "projection.html"), "output file")
	asJSON := fs.Bool("json", false, "emit the projection descriptor as JSON")
	execute := fs.String("execute", "", "execute a projected command instead of rendering")
	workspace := fs.String("workspace", "", "workspace ID for -execute")
	entity := fs.String("entity", "", "entity name for -execute")
	id := fs.String("id", "projection-1", "entity ID for -execute")
	attrs := fs.String("attrs", "{}", "JSON object of entity/command attributes for -execute")
	grant := fs.String("grant", "", "comma-separated permissions for -execute")
	approval := fs.String("approval", "", "approval id for a high-risk -execute command")
	evidence := fs.String("evidence", "", "comma-separated evidence references for -execute")
	tenant := fs.String("tenant", "projection", "tenant ID for -execute")
	create := fs.Bool("create", true, "create the record if it does not exist")
	if err := fs.Parse(args); err != nil {
		return err
	}
	compiled, err := model.Load(*pack)
	if err != nil {
		return err
	}
	if *execute != "" {
		return executeProjected(compiled.Package, *workspace, *entity, *id, *execute, *attrs, *grant, *approval, *evidence, *tenant, *create)
	}
	descriptor, err := projection.Project(compiled.Package, *role)
	if err != nil {
		return err
	}
	var data []byte
	if *asJSON {
		data, err = projection.RenderJSON(descriptor)
	} else {
		data, err = projection.RenderHTML(descriptor)
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d surfaces, role=%q)\n", *out, len(descriptor.Surfaces), *role)
	return nil
}

func executeProjected(pkg kernel.Package, workspace, entity, id, command, attrs, grant, approval, evidence, tenant string, create bool) error {
	var attributes map[string]any
	if err := json.Unmarshal([]byte(attrs), &attributes); err != nil {
		return fmt.Errorf("attrs must be a JSON object: %w", err)
	}
	executor, err := projection.NewExecutor(pkg, projection.PermissionAuthorizer{})
	if err != nil {
		return err
	}
	req := projection.Request{
		WorkspaceID: workspace, Entity: entity, ID: id, Command: command,
		Principal:  projection.Principal{ID: "cli", Kind: "human"},
		Attributes: attributes, Evidence: splitFlagList(evidence), TenantID: tenant, CreateIfMissing: create,
		Grant: &projection.Grant{ID: "cli-grant", Permissions: splitFlagList(grant)},
	}
	if trimmed := strings.TrimSpace(approval); trimmed != "" {
		req.Approval = &projection.Approval{ID: trimmed}
	}
	result, err := executor.Execute(req)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(raw))
	return nil
}

func splitFlagList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
