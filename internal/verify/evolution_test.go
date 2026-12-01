package verify

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"eoi/internal/model"
	"eoi/internal/projection"
)

func salesOrderFixture(t *testing.T) (string, string) {
	t.Helper()
	pack := filepath.Join("..", "..", "domainpacks", "sales_order.json")
	script := filepath.Join("..", "..", "domainpacks", "proofs", "sales_order.script.json")
	return pack, script
}

func optionalNoteChange() model.ChangeSet {
	return model.ChangeSet{
		ID:            "sales-order-note",
		Rationale:     "record an optional operator note",
		Author:        "test",
		TargetVersion: "1.1.0",
		Changes: []model.ChangeOp{{
			Op:    "add",
			Path:  "/entities/1/attributes/-",
			Value: []byte(`{"name":"note","type":"string","required":false}`),
		}},
	}
}

func TestProveChangeBindsProofToCompiledDigest(t *testing.T) {
	packPath, scriptPath := salesOrderFixture(t)
	base, err := model.Load(packPath)
	if err != nil {
		t.Fatal(err)
	}
	script, err := LoadScript(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := ProveChange(base.Package, optionalNoteChange(), script, true, nil)
	if err != nil {
		t.Fatalf("proven change rejected: %v", err)
	}
	if !bundle.OK || bundle.NextDigest == "" || bundle.Proof.Digest != bundle.NextDigest {
		t.Fatalf("proof is not bound to the compiled digest: %+v", bundle)
	}
	if bundle.Result == nil || bundle.Result.Compilation == nil || bundle.Result.Compilation.Digest != bundle.NextDigest {
		t.Fatalf("change-set result and proof disagree: %+v", bundle)
	}
}

func TestProveChangeRejectsUnprovenChange(t *testing.T) {
	packPath, _ := salesOrderFixture(t)
	base, err := model.Load(packPath)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := ProveChange(base.Package, optionalNoteChange(), nil, false, nil)
	if err == nil {
		t.Fatal("non-strict, scriptless change must not be publishable")
	}
	if bundle.OK {
		t.Fatal("bundle must not claim OK when the proof gate rejects it")
	}
}

func TestProveChangeRejectsFailedProof(t *testing.T) {
	packPath, _ := salesOrderFixture(t)
	base, err := model.Load(packPath)
	if err != nil {
		t.Fatal(err)
	}
	bad := &Script{Steps: []Step{{
		Op: "create", Entity: "SalesOrder", ID: "o1",
		Attributes: map[string]any{"customer_id": "c1", "amount": 1},
		Expect:     &Expectation{State: "wrong"},
	}}}
	bundle, err := ProveChange(base.Package, optionalNoteChange(), bad, true, nil)
	if err == nil {
		t.Fatal("failed proof must reject the change")
	}
	if bundle.OK || bundle.Proof.OK {
		t.Fatalf("failed proof reported OK: %+v", bundle)
	}
}

func TestRequireProofRejectsDigestReplay(t *testing.T) {
	packPath, scriptPath := salesOrderFixture(t)
	base, err := model.Load(packPath)
	if err != nil {
		t.Fatal(err)
	}
	script, err := LoadScript(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	report := Prove(base.Package, script, true, nil)
	compiled, err := model.Compile(base.Package)
	if err != nil {
		t.Fatal(err)
	}
	report.Digest = "stale-digest"
	if err := RequireProof(report, base.Package, compiled.Digest); err == nil {
		t.Fatal("a proof for different content must be rejected")
	}
}

func TestRequireProofRejectsWaivedInvariant(t *testing.T) {
	packPath, _ := salesOrderFixture(t)
	base, err := model.Load(packPath)
	if err != nil {
		t.Fatal(err)
	}
	report := Prove(base.Package, nil, true, []string{"I7.script-determinism", "I8.trace-equivalence"})
	compiled, err := model.Compile(base.Package)
	if err != nil {
		t.Fatal(err)
	}
	if err := RequireProof(report, base.Package, compiled.Digest); err == nil {
		t.Fatal("a release proof must not waive an invariant")
	}
}

func TestDefaultScriptPathFindsProofDirectory(t *testing.T) {
	packPath, scriptPath := salesOrderFixture(t)
	got := DefaultScriptPath(packPath)
	if got != scriptPath {
		t.Fatalf("DefaultScriptPath=%q want %q", got, scriptPath)
	}
	loaded, err := LoadDefaultScript(packPath)
	if err != nil || loaded == nil || len(loaded.Steps) == 0 {
		t.Fatalf("default script not loaded: %v %+v", err, loaded)
	}
}

func TestSelfModelBootstrapUsesItsOwnGovernance(t *testing.T) {
	base, err := model.Load(filepath.Join("..", "..", "spec", "self-model.json"))
	if err != nil {
		t.Fatal(err)
	}
	script, err := LoadScript(filepath.Join("..", "..", "spec", "self-model.script.json"))
	if err != nil {
		t.Fatal(err)
	}
	rawChanges, err := os.ReadFile(filepath.Join("..", "..", "spec", "self-model.change.json"))
	if err != nil {
		t.Fatal(err)
	}
	var changes model.ChangeSet
	if err := json.Unmarshal(rawChanges, &changes); err != nil {
		t.Fatal(err)
	}

	bundle, err := ProveChange(base.Package, changes, script, true, nil)
	if err != nil {
		t.Fatalf("self-model change is not proven: %v", err)
	}
	if bundle.NextVersion != "1.1.0" || bundle.NextDigest != bundle.Proof.Digest {
		t.Fatalf("unexpected bootstrap bundle: %+v", bundle)
	}
	var proofAttribute bool
	for _, entity := range bundle.Result.Package.Entities {
		if entity.Name != "ModelPackage" {
			continue
		}
		for _, attribute := range entity.Attributes {
			if attribute.Name == "proof_digest" && attribute.Type == "string" && !attribute.Required {
				proofAttribute = true
			}
		}
	}
	if !proofAttribute {
		t.Fatal("self-model change did not add the optional proof_digest attribute")
	}

	// The next package is not just data: EOI must be able to govern its own
	// release with the same projection executor that governs any tenant.
	executor, err := projection.NewExecutor(bundle.Result.Package, projection.PermissionAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	principal := projection.Principal{ID: "bootstrap.architect", Kind: "human", Roles: []string{"architect"}}
	changeGrant := func(permission string) *projection.Grant {
		return &projection.Grant{ID: "grant-" + permission, Subject: principal.ID, Permissions: []string{permission}}
	}
	execute := func(workspace, entity, id, command string, attrs map[string]any, grant *projection.Grant, approval *projection.Approval) (projection.Result, error) {
		return executor.Execute(projection.Request{
			WorkspaceID: workspace, Entity: entity, ID: id, Command: command,
			Principal: principal, Grant: grant, Approval: approval, CreateIfMissing: true,
			Attributes: attrs, TenantID: "self-bootstrap",
		})
	}

	changeAttrs := map[string]any{"rationale": changes.Rationale, "author": changes.Author}
	if result, err := execute("self_evolution_workspace", "ModelChange", "change-1", "ValidateChange",
		changeAttrs, changeGrant("eoi.change.validate"), nil); err != nil || result.State != "validated" {
		t.Fatalf("validate change: %+v %v", result, err)
	}
	if _, err := execute("self_evolution_workspace", "ModelChange", "change-1", "ApplyChange",
		nil, changeGrant("eoi.change.apply"), nil); !errors.Is(err, projection.ErrApproval) {
		t.Fatalf("apply without approval = %v, want approval required", err)
	}
	if result, err := execute("self_evolution_workspace", "ModelChange", "change-1", "ApplyChange",
		nil, changeGrant("eoi.change.apply"), &projection.Approval{ID: "approval-apply", ApprovedBy: principal.ID, WorkspaceID: "self_evolution_workspace"}); err != nil || result.State != "applied" {
		t.Fatalf("apply change: %+v %v", result, err)
	}
	if result, err := execute("self_evolution_workspace", "ModelChange", "change-1", "RollbackChange",
		nil, changeGrant("eoi.change.rollback"), &projection.Approval{ID: "approval-rollback", ApprovedBy: principal.ID, WorkspaceID: "self_evolution_workspace"}); err != nil || result.State != "rolled_back" {
		t.Fatalf("rollback change: %+v %v", result, err)
	}

	packageAttrs := map[string]any{"name": "eoi.self", "version": bundle.NextVersion, "digest": bundle.NextDigest}
	if result, err := execute("self_model_workspace", "ModelPackage", "package-1", "CompilePackage",
		packageAttrs, changeGrant("eoi.model.compile"), nil); err != nil || result.State != "compiled" {
		t.Fatalf("compile package: %+v %v", result, err)
	}
	if _, err := execute("self_model_workspace", "ModelPackage", "package-1", "PublishPackage",
		nil, changeGrant("eoi.model.publish"), nil); !errors.Is(err, projection.ErrApproval) {
		t.Fatalf("publish without approval = %v, want approval required", err)
	}
	if result, err := execute("self_model_workspace", "ModelPackage", "package-1", "PublishPackage",
		nil, changeGrant("eoi.model.publish"), &projection.Approval{ID: "approval-publish", ApprovedBy: principal.ID, WorkspaceID: "self_model_workspace"}); err != nil || result.State != "published" {
		t.Fatalf("publish package: %+v %v", result, err)
	}
	if result, err := execute("self_model_workspace", "ModelPackage", "package-1", "RetirePackage",
		nil, changeGrant("eoi.model.retire"), nil); err != nil || result.State != "retired" {
		t.Fatalf("retire package: %+v %v", result, err)
	}
}
