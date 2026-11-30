package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/model"
)

func TestP8SignedModelRelease(t *testing.T) {
	dsn := testDSN(t)
	t.Setenv("EOI_MODEL_SIGNING_KEY", "p8-model-signing-key")
	t.Setenv("EOI_MODEL_KEY_ID", "p8-model-key")
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("p8model_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "P8 signed model"); err != nil {
		t.Fatal(err)
	}
	compiled, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	compiled.Package.Version = "p8-signed-1"
	release, err := svc.CreateModelRelease(ctx, tenant, compiled.Package, "signed P8 release", "modeler")
	if err != nil {
		t.Fatal(err)
	}
	var signatureRaw []byte
	if err := TenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(signature,'null'::jsonb) FROM eoi_core.model_package
			WHERE tenant_id=$1 AND version=$2`, tenant, release.Version).Scan(&signatureRaw)
	}); err != nil {
		t.Fatal(err)
	}
	if string(signatureRaw) == "null" || len(signatureRaw) == 0 {
		t.Fatal("signed release stored no signature")
	}
	var signature model.PackageSignature
	if err := json.Unmarshal(signatureRaw, &signature); err != nil {
		t.Fatal(err)
	}
	if signature.KeyID != "p8-model-key" || signature.Value == "" {
		t.Fatalf("signature = %+v", signature)
	}
	if _, err := svc.PublishModelRelease(ctx, tenant, release.Version, "modeler"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ActivateModelRelease(ctx, tenant, release.Version, "modeler"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ModelRelease(ctx, tenant, release.Version); err != nil {
		t.Fatal(err)
	}
	var active string
	if err := TenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT version FROM eoi_core.active_model WHERE tenant_id=$1`, tenant).Scan(&active)
	}); err != nil {
		t.Fatal(err)
	}
	if active != release.Version {
		t.Fatalf("active = %s", active)
	}
	// A stored signature must be verified on load, not just checked for presence.
	if err := TenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE eoi_core.model_package SET signature=$1::jsonb WHERE tenant_id=$2 AND version=$3`,
			`{"alg":"hmac-sha256","key_id":"p8-model-key","value":"tampered"}`, tenant, release.Version)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	restarted := New(pool)
	if err := restarted.LoadActive(ctx, tenant); err == nil {
		t.Fatal("tampered signed model should not load")
	}
}
