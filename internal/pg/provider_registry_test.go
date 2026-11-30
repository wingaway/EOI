package pg

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"eoi/internal/capability"
	"eoi/internal/kms"
	"eoi/internal/operating"

	"github.com/jackc/pgx/v5"
)

// TestProviderConnectionIsCanonicalOffer proves onboarding needs one write:
// CreateProvider creates the execution endpoint and the planner-visible offer.
// Disabling the connection removes the offer; a legacy connection without a
// catalog row is still projected as a default software offer.
func TestProviderConnectionIsCanonicalOffer(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	kp, err := kms.LoadLocal(filepath.Join(t.TempDir(), "kms.json"), true)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetKMS(kp)
	tenant := fmt.Sprintf("p11provider_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "P11 provider registry"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()

	if _, _, err := svc.CreateProvider(ctx, tenant, "wms", "http", "http://127.0.0.1:9/hook", []string{"sales.confirm", "sales.fulfill"}, "", ""); err != nil {
		t.Fatal(err)
	}
	var catalogRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM eoi_core.capability_provider WHERE tenant_id=$1 AND provider_id='wms'`, tenant).Scan(&catalogRows); err != nil {
		t.Fatal(err)
	}
	if catalogRows != 1 {
		t.Fatalf("catalog rows after CreateProvider = %d, want 1", catalogRows)
	}
	offers := loadOffers(t, svc, tenant)
	if len(offers) != 2 {
		t.Fatalf("offers = %+v, want two capabilities from one connection", offers)
	}

	// Updating the catalog for a transport provider must also update the
	// dispatchable connection capabilities, so planner and dispatcher cannot
	// diverge. Quality stays in the catalog.
	if _, err := svc.PutCapabilityProvider(ctx, tenant, capability.Manifest{
		ID: "wms", Kind: "software", Capabilities: []string{"sales.confirm"}, Enabled: true, Quality: 90,
	}); err != nil {
		t.Fatal(err)
	}
	offers = loadOffers(t, svc, tenant)
	if len(offers) != 1 || offers[0].Quality != 90 {
		t.Fatalf("offers after catalog update = %+v", offers)
	}
	var connCaps []byte
	if err := pool.QueryRow(ctx, `SELECT capabilities FROM eoi_core.provider_connection WHERE tenant_id=$1 AND provider_id='wms'`, tenant).Scan(&connCaps); err != nil {
		t.Fatal(err)
	}
	if string(connCaps) != `["sales.confirm"]` {
		t.Fatalf("connection capabilities = %s, want dispatchable catalog update", connCaps)
	}

	// A catalog-only "http" row has no endpoint and must not become a planner
	// offer, otherwise enqueue would select a provider that cannot execute.
	if _, err := svc.PutCapabilityProvider(ctx, tenant, capability.Manifest{
		ID: "orphan-http", Kind: "http", Capabilities: []string{"orphan.cap"}, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	for _, offer := range loadOffers(t, svc, tenant) {
		if offer.ProviderID == "orphan-http" {
			t.Fatalf("undispatchable http offer leaked into planner: %+v", offer)
		}
	}

	providers, err := svc.ListCapabilityProviders(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, p := range providers {
		if p.ID == "wms" {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("provider wms listed %d times, want 1: %+v", seen, providers)
	}

	if err := svc.SetProviderEnabled(ctx, tenant, "wms", false); err != nil {
		t.Fatal(err)
	}
	if got := loadOffers(t, svc, tenant); len(got) != 0 {
		t.Fatalf("disabled connection still offered: %+v", got)
	}
	if err := svc.SetProviderEnabled(ctx, tenant, "wms", true); err != nil {
		t.Fatal(err)
	}
	if got := loadOffers(t, svc, tenant); len(got) != 1 {
		t.Fatalf("re-enabled connection offers = %+v", got)
	}

	// Simulate a pre-020 connection whose catalog row was never written.
	if _, err := pool.Exec(ctx, `DELETE FROM eoi_core.capability_provider WHERE tenant_id=$1 AND provider_id='wms'`, tenant); err != nil {
		t.Fatal(err)
	}
	legacy := loadOffers(t, svc, tenant)
	if len(legacy) != 1 || legacy[0].ProviderID != "wms" || legacy[0].Quality != 80 {
		t.Fatalf("legacy connection projection = %+v", legacy)
	}
	providers, err = svc.ListCapabilityProviders(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	seen = 0
	for _, p := range providers {
		if p.ID == "wms" {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("legacy connection listed %d times, want 1: %+v", seen, providers)
	}
}

func loadOffers(t *testing.T, svc *Service, tenant string) []operating.CapabilityOffer {
	t.Helper()
	ctx := context.Background()
	var out []operating.CapabilityOffer
	if err := TenantTx(ctx, svc.pool, tenant, func(tx pgx.Tx) error {
		var err error
		out, err = svc.loadCapabilityOffersTx(ctx, tx, tenant)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}
