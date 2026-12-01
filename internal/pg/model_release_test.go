package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/verify"
)

// TestModelChangeDerivesRelease proves that approving and applying a target
// change leaves a real, compiled, signed draft model package behind - not just
// an edited objective row and a JSON note.
func TestModelChangeDerivesRelease(t *testing.T) {
	t.Setenv("EOI_MODEL_SIGNING_KEY", "model-release-test-key")
	t.Setenv("EOI_MODEL_KEY_ID", "model-release-test-key-1")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("modelrelease_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "model release"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()

	pkg := kernel.Package{
		ID: "release-fixture", Version: "1.0.0", Description: "fixture",
		Entities:     []kernel.Entity{{Name: "Visit", States: []string{"open", "closed"}, Initial: "open"}},
		Capabilities: []kernel.Capability{{ID: "clinic.visit", Environments: []string{"local"}}},
		Metrics:      []kernel.Metric{{ID: "visits", Name: "Visits", Unit: "count", Target: 10}},
		Goals: []kernel.Goal{{
			ID: "grow_visits", Name: "Grow visits", Owner: "ops", Capability: "clinic.visit",
			Metric: "visits", Target: 10,
		}},
	}
	raw, _ := json.Marshal(pkg)
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.model_package
		(tenant_id, version, digest, package_json, status, release_status)
		VALUES ($1,'1.0.0','seed-digest',$2::jsonb,'active','active')`, tenant, raw); err != nil {
		t.Fatal(err)
	}
	// A previous derivation already created 1.1.0. Re-applying another change
	// must skip the occupied version instead of failing on the primary key.
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.model_package
		(tenant_id, version, digest, package_json, status, release_status)
		VALUES ($1,'1.1.0','old-derivation-digest',$2::jsonb,'draft','draft')`, tenant, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.operating_objective
		(tenant_id, objective_id, name, owner, metric, target, status, model_version)
		VALUES ($1,'obj-1','Grow visits','ops','visits',10,'active','1.0.0')`, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.model_change_proposal
		(tenant_id, proposal_id, objective_id, goal_id, metric_id, actual, target, variance,
		 status, recommendation, decision, decided_by, decided_at, details)
		VALUES ($1,'prop-1','obj-1','grow_visits','visits',12,10,2,
		 'approved','review_target','approved','tester',now(),'{"patch":{"target":42}}'::jsonb)`, tenant); err != nil {
		t.Fatal(err)
	}

	applied, err := svc.ApplyModelChangeProposal(ctx, tenant, "prop-1", "tester", map[string]any{"target": 42})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	releaseVersion, _ := applied.Details["model_release_version"].(string)
	if releaseVersion != "1.2.0" {
		t.Fatalf("expected derived release 1.2.0 after skipping occupied 1.1.0, got %q (details=%v)", releaseVersion, applied.Details)
	}
	var releaseStatus, previous, digest string
	var signature []byte
	var stored []byte
	if err := pool.QueryRow(ctx, `SELECT release_status, previous_version, digest, signature, package_json
		FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenant, releaseVersion).
		Scan(&releaseStatus, &previous, &digest, &signature, &stored); err != nil {
		t.Fatalf("derived package missing: %v", err)
	}
	if releaseStatus != "draft" {
		t.Fatalf("derived release should be draft, got %s", releaseStatus)
	}
	if previous != "1.0.0" {
		t.Fatalf("previous version not recorded: %q", previous)
	}
	if digest == "" || digest == "seed-digest" {
		t.Fatalf("digest not recompiled: %q", digest)
	}
	if len(signature) == 0 || string(signature) == "null" {
		t.Fatalf("derived release is unsigned: %s", signature)
	}
	var derived kernel.Package
	if err := json.Unmarshal(stored, &derived); err != nil {
		t.Fatal(err)
	}
	if derived.Version != releaseVersion || derived.Goals[0].Target != 42 {
		t.Fatalf("derived package not updated: version=%s target=%v", derived.Version, derived.Goals[0].Target)
	}

	// Publishing is a separate step, and only published versions may receive
	// migrated instances.
	if _, err := svc.PublishModelRelease(ctx, tenant, releaseVersion, "tester"); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.entity_instance
		(tenant_id, type_name, instance_id, model_version, state) VALUES ($1,'Visit','v1','1.0.0','open')`, tenant); err != nil {
		t.Fatal(err)
	}
	moved, err := svc.MigrateEntityModelVersion(ctx, tenant, "1.0.0", releaseVersion, "tester")
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if moved != 1 {
		t.Fatalf("expected 1 instance migrated, got %d", moved)
	}
	var pinned string
	if err := pool.QueryRow(ctx, `SELECT model_version FROM eoi_core.entity_instance
		WHERE tenant_id=$1 AND instance_id='v1'`, tenant).Scan(&pinned); err != nil {
		t.Fatal(err)
	}
	if pinned != releaseVersion {
		t.Fatalf("instance still pinned to %s", pinned)
	}
}

// TestModelChangeSetRequiresBoundProof proves the release transaction, not just
// the CLI, enforces the proof gate: a typed change set without a strict proof
// is rejected before it can write a model package, and the same change with a
// digest-bound proof derives a release.
func TestModelChangeSetRequiresBoundProof(t *testing.T) {
	t.Setenv("EOI_MODEL_SIGNING_KEY", "model-release-test-key")
	t.Setenv("EOI_MODEL_KEY_ID", "model-release-test-key-1")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("modelproof_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "model proof"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()

	loaded, err := model.Load(filepath.Join("..", "..", "domainpacks", "sales_order.json"))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(loaded.Package)
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.model_package
		(tenant_id, version, digest, package_json, status, release_status)
		VALUES ($1,'1.0.0','seed-digest',$2::jsonb,'active','active')`, tenant, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.operating_objective
		(tenant_id, objective_id, name, owner, metric, target, status, model_version)
		VALUES ($1,'obj-proof','Grow revenue','sales','revenue',100000,'active','1.0.0')`, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.model_change_proposal
		(tenant_id, proposal_id, objective_id, goal_id, metric_id, actual, target, variance,
		 status, recommendation, decision, decided_by, decided_at)
		VALUES ($1,'prop-proof','obj-proof','grow_revenue','revenue',120000,100000,20000,
		 'approved','review_target','approved','tester',now())`, tenant); err != nil {
		t.Fatal(err)
	}

	changes := model.ChangeSet{
		ID:            "sales-order-note-pg",
		Rationale:     "record an optional operator note",
		Author:        "test",
		TargetVersion: "1.1.0",
		Changes: []model.ChangeOp{{
			Op:    "add",
			Path:  "/entities/1/attributes/-",
			Value: json.RawMessage(`{"name":"note","type":"string","required":false}`),
		}},
	}
	if _, err := svc.ApplyModelChangeProposal(ctx, tenant, "prop-proof", "tester", map[string]any{"change_set": changes}); err == nil || !strings.Contains(err.Error(), "requires its proof report") {
		t.Fatalf("change set without proof error = %v, want proof-required rejection", err)
	}
	var drafted int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM eoi_core.model_package
		WHERE tenant_id=$1 AND version='1.1.0'`, tenant).Scan(&drafted); err != nil {
		t.Fatal(err)
	}
	if drafted != 0 {
		t.Fatalf("unproven change wrote %d draft package(s)", drafted)
	}

	next, err := model.ApplyToPackage(loaded.Package, changes)
	if err != nil {
		t.Fatal(err)
	}
	script, err := verify.LoadScript(filepath.Join("..", "..", "domainpacks", "proofs", "sales_order.script.json"))
	if err != nil {
		t.Fatal(err)
	}
	proof := verify.Prove(next, script, true, nil)
	if !proof.OK {
		t.Fatalf("fixture proof failed: %+v", proof.Invariants)
	}
	approvedPatch := map[string]any{
		"change_set": changes,
		"proof":      proof,
	}
	approvedRaw, _ := json.Marshal(map[string]any{"patch": approvedPatch})
	if _, err := pool.Exec(ctx, `UPDATE eoi_core.model_change_proposal SET details=$3::jsonb
		WHERE tenant_id=$1 AND proposal_id=$2`, tenant, "prop-proof", string(approvedRaw)); err != nil {
		t.Fatal(err)
	}
	applied, err := svc.ApplyModelChangeProposal(ctx, tenant, "prop-proof", "tester", approvedPatch)
	if err != nil {
		t.Fatalf("apply proven change: %v", err)
	}
	releaseVersion, _ := applied.Details["model_release_version"].(string)
	if releaseVersion != "1.1.0" {
		t.Fatalf("derived release = %q, want 1.1.0", releaseVersion)
	}
	if got, _ := applied.Details["proof_digest"].(string); got != proof.Digest {
		t.Fatalf("proof digest in details = %q, want %q", got, proof.Digest)
	}
	var stored []byte
	if err := pool.QueryRow(ctx, `SELECT package_json FROM eoi_core.model_package
		WHERE tenant_id=$1 AND version='1.1.0'`, tenant).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	var derived kernel.Package
	if err := json.Unmarshal(stored, &derived); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entity := range derived.Entities {
		if entity.Name != "SalesOrder" {
			continue
		}
		for _, attribute := range entity.Attributes {
			if attribute.Name == "note" && attribute.Type == "string" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("derived package does not contain the proven change")
	}
}
