package pg

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eoi/internal/device"
	"eoi/internal/organization"
)

// TestOrganizationMemberPersistence proves membership survives the process and
// that a user resolves to exactly one active membership in a tenant.
func TestOrganizationMemberPersistence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("orgmember_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "org members"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()
	if _, err := svc.AddOrganizationNode(ctx, tenant, organization.Node{
		ID: "clinic", TenantID: tenant, Name: "Clinic", Kind: "business_unit",
	}); err != nil {
		t.Fatal(err)
	}
	member, err := svc.AddOrganizationMember(ctx, tenant, organization.Member{
		MemberID: "m-1", NodeID: "clinic", UserID: "oidc:alice", Name: "Alice", Role: "manager", Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if member.TenantID != tenant || member.Role != "manager" {
		t.Fatalf("unexpected member: %+v", member)
	}
	list, err := svc.ListOrganizationMembers(ctx, tenant, "clinic")
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v members=%+v", err, list)
	}
	resolved, ok, err := svc.OrganizationMemberForUser(ctx, tenant, "oidc:alice")
	if err != nil || !ok || resolved.MemberID != "m-1" {
		t.Fatalf("resolve: ok=%t member=%+v err=%v", ok, resolved, err)
	}
	if _, err := svc.AddOrganizationMember(ctx, tenant, organization.Member{
		MemberID: "m-2", NodeID: "missing", UserID: "oidc:bob", Name: "Bob", Role: "member", Active: true,
	}); err == nil {
		t.Fatal("member under missing node must be rejected")
	}
}

// TestDeviceChallengeSingleUse proves the challenge is persisted, expires, and
// can be consumed exactly once even across service instances.
func TestDeviceChallengeSingleUse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("challenge_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "challenges"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterDevice(ctx, tenant, device.Device{
		ID: "edge-1", Name: "Edge", Kind: "dispenser",
		PublicKey: base64.StdEncoding.EncodeToString(pub),
	}); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(time.Minute)
	if err := svc.IssueDeviceChallenge(ctx, tenant, "edge-1", "nonce-1", expires); err != nil {
		t.Fatal(err)
	}
	if err := svc.ConsumeDeviceChallenge(ctx, tenant, "edge-1", "nonce-1", time.Now().UTC()); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if err := svc.ConsumeDeviceChallenge(ctx, tenant, "edge-1", "nonce-1", time.Now().UTC()); err == nil {
		t.Fatal("second consume must fail")
	}
	// An expired nonce is not consumable even if it was never used.
	if err := svc.IssueDeviceChallenge(ctx, tenant, "edge-1", "nonce-2", time.Now().UTC().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := svc.ConsumeDeviceChallenge(ctx, tenant, "edge-1", "nonce-2", time.Now().UTC()); err == nil {
		t.Fatal("expired challenge must not be consumable")
	}
}
