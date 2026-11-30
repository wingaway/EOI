package pg

import (
	"context"
	"fmt"
	"testing"
	"time"

	"eoi/internal/authn"
)

func TestSessionAndAPIKeyStore(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := fmt.Sprintf("auth_%d", time.Now().UnixNano())
	svc := New(pool)
	if err := svc.ProvisionTenant(ctx, tenant, "", "free"); err != nil {
		t.Fatal(err)
	}
	rec := authn.SessionRecord{
		TenantID: tenant, ActorID: "alice", ActorType: "human", Roles: []string{"admin"},
		Permissions: []string{"billing.read"}, Issuer: "test", Subject: "alice", CSRF: "csrf-token",
		CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	raw, err := svc.CreateSession(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	principal, err := svc.LookupSession(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if principal.TenantID != tenant || principal.ActorID != "alice" || principal.CSRF != "csrf-token" {
		t.Fatalf("principal = %+v", principal)
	}
	if err := svc.RevokeSession(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LookupSession(ctx, raw); err == nil {
		t.Fatal("revoked session must not authenticate")
	}

	key, record, err := svc.CreateAPIKey(ctx, tenant, "bot", "worker", []string{"viewer"}, []string{"entity.read"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if record.Prefix == "" || record.Prefix[0:7] != authn.APIKeyPrefix {
		t.Fatalf("prefix = %q", record.Prefix)
	}
	keyPrincipal, err := svc.LookupAPIKey(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if keyPrincipal.TenantID != tenant || keyPrincipal.ActorID != "bot" {
		t.Fatalf("key principal = %+v", keyPrincipal)
	}
	list, err := svc.ListAPIKeys(ctx, tenant)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	if err := svc.RevokeAPIKey(ctx, tenant, record.Prefix); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LookupAPIKey(ctx, key); err == nil {
		t.Fatal("revoked key must not authenticate")
	}
}
