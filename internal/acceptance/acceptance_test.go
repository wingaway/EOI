package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/model"
	"eoi/internal/platform"
)

func TestSameCoreRunsThreeDomainPacks(t *testing.T) {
	cases := []struct {
		pack, tenant, entity, id, command, want string
		attrs                                   map[string]any
	}{
		{"sales_order", "sales", "SalesOrder", "o1", "ConfirmOrder", "confirmed", map[string]any{"customer_id": "c1", "amount": 100}},
		{"service_ticket", "service", "ServiceTicket", "s1", "AssignTicket", "assigned", map[string]any{"asset_id": "a1", "priority": "high"}},
		{"equipment_maintenance", "maintenance", "MaintenanceOrder", "m1", "ScheduleMaintenance", "scheduled", map[string]any{"equipment_id": "e1", "window": "tomorrow"}},
	}
	p := platform.New()
	p.Allow("operator", "sales_order.confirm")
	p.Allow("operator", "service.assign")
	p.Allow("operator", "maintenance.schedule")

	for _, tc := range cases {
		c, err := model.Load("../../domainpacks/" + tc.pack + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Load(tc.tenant, c); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Create(tc.tenant, tc.entity, tc.id, tc.attrs); err != nil {
			t.Fatal(err)
		}
		actor := governance.Identity{TenantID: tc.tenant, ID: "human-1", Kind: "human", Roles: []string{"operator"}}
		g, err := p.IssueGrant(actor, eep.Grant{
			ID: "g-" + tc.tenant, TenantID: tc.tenant, OwnerID: "owner-1", OwnerKind: "human", ActorID: "human-1",
			Capability: commandCapability(c, tc.entity, tc.command), EntityType: tc.entity, EntityID: tc.id,
			Permission: commandPermission(c, tc.entity, tc.command), MaxCalls: 1, ExpiresAt: time.Now().Add(time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}
		res, err := p.Execute(platform.Request{
			ID: "req-" + tc.tenant, TenantID: tc.tenant, Actor: actor, GrantID: g.ID, Capability: g.Capability,
			EntityType: tc.entity, EntityID: tc.id, Command: tc.command,
		})
		if err != nil {
			t.Fatalf("%s execute: %v", tc.pack, err)
		}
		if res.State != tc.want {
			t.Fatalf("%s state = %s, want %s", tc.pack, res.State, tc.want)
		}
	}
}

func commandCapability(c *model.Compiled, entity, command string) string {
	for _, cmd := range c.Package.Commands {
		if cmd.Entity == entity && cmd.Name == command {
			return cmd.Capability
		}
	}
	return ""
}

func commandPermission(c *model.Compiled, entity, command string) string {
	for _, cmd := range c.Package.Commands {
		if cmd.Entity == entity && cmd.Name == command {
			return cmd.Permission
		}
	}
	return ""
}

func TestCoreContainsNoDomainVocabulary(t *testing.T) {
	banned := []string{"sales_order", "service_ticket", "maintenanceorder", "invoice", "payment", "inventory", "patient", "warehouse", "refund", "c2c"}
	dirs := []string{"../kernel", "../model", "../runtime", "../operating", "../capability", "../governance", "../eep", "../data", "../experience", "../intelligence", "../platform"}
	for _, dir := range dirs {
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || strings.HasSuffix(path, "_test.go") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			lower := strings.ToLower(string(data))
			for _, word := range banned {
				if strings.Contains(lower, word) {
					t.Fatalf("%s contains domain term %q", path, word)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
