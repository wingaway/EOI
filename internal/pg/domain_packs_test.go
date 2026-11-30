package pg

import (
	"context"
	"fmt"
	"testing"
	"time"

	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/model"
)

// TestThreeDomainPacksThroughFullEOI exercises every domain pack through the
// production path: model release -> activation -> entity -> grant -> command ->
// audit -> restart recovery. It is the M3 cross-domain acceptance.
func TestThreeDomainPacksThroughFullEOI(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)

	cases := []struct {
		pack, entity, id, command, want string
		attrs                           map[string]any
	}{
		{"sales_order", "SalesOrder", "o1", "ConfirmOrder", "confirmed", map[string]any{"customer_id": "c1", "amount": 100}},
		{"service_ticket", "ServiceTicket", "s1", "AssignTicket", "assigned", map[string]any{"asset_id": "a1", "priority": "high"}},
		{"equipment_maintenance", "MaintenanceOrder", "m1", "ScheduleMaintenance", "scheduled", map[string]any{"equipment_id": "e1", "window": "tomorrow"}},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.pack, func(t *testing.T) {
			tenant := fmt.Sprintf("pack_%s_%d", tc.pack, time.Now().UnixNano())
			if err := svc.EnsureTenant(ctx, tenant, "pack acceptance"); err != nil {
				t.Fatal(err)
			}
			compiled, err := model.Load("../../domainpacks/" + tc.pack + ".json")
			if err != nil {
				t.Fatal(err)
			}
			rel, err := svc.CreateModelRelease(ctx, tenant, compiled.Package, "domain acceptance", "tester")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.PublishModelRelease(ctx, tenant, rel.Version, "tester"); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.ActivateModelRelease(ctx, tenant, rel.Version, "tester"); err != nil {
				t.Fatal(err)
			}
			var cmd *kernel.Command
			for i := range compiled.Package.Commands {
				if compiled.Package.Commands[i].Name == tc.command {
					cmd = &compiled.Package.Commands[i]
					break
				}
			}
			if cmd == nil {
				t.Fatalf("command %s not found", tc.command)
			}
			if err := svc.SetRolePermission(ctx, tenant, "operator", cmd.Permission); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Create(ctx, tenant, tc.entity, tc.id, tc.attrs); err != nil {
				t.Fatal(err)
			}
			actor := governance.Identity{TenantID: tenant, ID: "operator-1", Kind: "human", Roles: []string{"operator"}}
			grant, err := svc.IssueGrant(ctx, actor, eep.Grant{
				ID: "g-" + tc.pack, TenantID: tenant, OwnerID: "owner-1", OwnerKind: "human", ActorID: actor.ID,
				Capability: cmd.Capability, EntityType: tc.entity, EntityID: tc.id,
				Permission: cmd.Permission, MaxCalls: 1, ExpiresAt: time.Now().Add(time.Hour),
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := svc.Execute(ctx, eep.Request{
				ID: "req-" + tc.pack, TenantID: tenant, Actor: actor, GrantID: grant.ID,
				Capability: cmd.Capability, EntityType: tc.entity, EntityID: tc.id, Command: tc.command,
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.State != tc.want {
				t.Fatalf("state = %s, want %s", result.State, tc.want)
			}
			inst, err := svc.Get(ctx, tenant, tc.entity, tc.id)
			if err != nil || inst.State != tc.want {
				t.Fatalf("entity = %+v, %v", inst, err)
			}
			audit, err := svc.Audit(ctx, tenant, 10)
			if err != nil || len(audit) == 0 {
				t.Fatalf("audit = %v, %v", audit, err)
			}

			restarted := New(pool)
			if err := restarted.LoadActive(ctx, tenant); err != nil {
				t.Fatal(err)
			}
			recovered, err := restarted.Get(ctx, tenant, tc.entity, tc.id)
			if err != nil || recovered.State != tc.want {
				t.Fatalf("restart entity = %+v, %v", recovered, err)
			}
		})
	}
}
