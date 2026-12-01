// Package pilot builds the clinic pilot tenant on top of real read-only
// PostgreSQL source data. It is deliberately separate from the offline demo
// tenant so the demo contract and pilot contract can be verified independently.
package pilot

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"eoi/internal/capability"
	"eoi/internal/data"
	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/operating"
	"eoi/internal/pg"
)

const Tenant = "clinic"
const Version = "1.0.0"

func Reset(ctx context.Context, svc *pg.Service, basePath string) (map[string]any, error) {
	c, err := model.Load(basePath)
	if err != nil {
		return nil, err
	}
	pkg := c.Package
	if err := svc.ResetTenant(ctx, Tenant); err != nil {
		return nil, err
	}
	if err := svc.EnsureTenant(ctx, Tenant, "Clinic Pilot"); err != nil {
		return nil, err
	}
	for _, permission := range []string{
		"entity.read", "entity.write", "model.read", "model.manage", "operating.read", "operating.manage",
		"capability.read", "capability.manage", "data.read", "data.manage", "agent.read", "agent.manage",
		"governance.read", "governance.manage", "audit.read",
		"grant.issue", "execution.request", "execution.verify", "billing.read",
		"clinic.confirm", "clinic.complete", "clinic.mark_no_show", "clinic.followup",
	} {
		if err := svc.SetRolePermission(ctx, Tenant, "admin", permission); err != nil {
			return nil, err
		}
	}
	if _, err := svc.CreateModelRelease(ctx, Tenant, pkg, "clinic pilot baseline", "pilot-reset"); err != nil {
		return nil, err
	}
	if _, err := svc.PublishModelRelease(ctx, Tenant, Version, "pilot-reset"); err != nil {
		return nil, err
	}
	if _, err := svc.ActivateModelRelease(ctx, Tenant, Version, "pilot-reset"); err != nil {
		return nil, err
	}
	for _, rule := range pkg.Policies {
		if _, err := svc.PutPolicyRule(ctx, Tenant, governance.PolicyRule{
			ID: rule.ID, Name: rule.Name, Effect: rule.Effect, Roles: rule.Roles, Permissions: rule.Permissions,
			Risk: rule.Risk, DataClasses: rule.DataClasses, MinTrust: rule.MinTrust, Environments: rule.Environments,
		}); err != nil {
			return nil, err
		}
	}
	if !svc.KMSConfigured() {
		return nil, fmt.Errorf("clinic pilot requires KMS for encrypted connector credentials")
	}

	contract := pkg.DataContracts[0]
	if _, err := svc.PutDataContract(ctx, Tenant, data.Contract{
		ID: contract.ID, Name: contract.Name, SystemOfRecord: contract.SystemOfRecord,
		Classification: contract.Classification, Fields: toDataFields(contract.Fields),
	}); err != nil {
		return nil, err
	}
	auth, _ := json.Marshal(map[string]string{
		"user": "clinic_reader", "password": "clinic_reader",
		"query": "SELECT visit_id, patient_id, clinic_id, appointment_at, treatment, amount, status FROM clinic_raw.visits ORDER BY visit_id",
	})
	connector := data.Connector{
		ID: "clinic-pg", Name: "Clinic Read-only PostgreSQL", Kind: "postgres",
		URL: "postgres://127.0.0.1:55432/eoi_core?sslmode=disable", Direction: "inbound", Enabled: true,
		Mapping: data.Mapping{ConnectorID: "clinic-pg", Fields: map[string]string{
			"visit_id": "visit_id", "patient_id": "patient_id", "clinic_id": "clinic_id",
			"appointment_at": "appointment_at", "treatment": "treatment", "amount": "amount", "status": "status",
		}},
	}
	if _, err := svc.CreateDataConnector(ctx, Tenant, connector, string(auth)); err != nil {
		return nil, err
	}
	sync, err := svc.SyncDataConnector(ctx, Tenant, "clinic-pg", contract.ID)
	if err != nil {
		return nil, err
	}
	snapshots, err := svc.ListDataSnapshots(ctx, Tenant, "clinic-pg")
	if err != nil {
		return nil, err
	}

	actor := governance.Identity{TenantID: Tenant, ID: "pilot-admin", Kind: "human", Roles: []string{"admin"}}
	visits := 0
	for _, row := range snapshots {
		id, _ := row["visit_id"].(string)
		if id == "" {
			continue
		}
		attrs := map[string]any{
			"patient_id": row["patient_id"], "clinic_id": row["clinic_id"],
			"appointment_at": row["appointment_at"], "treatment": row["treatment"],
			"amount": row["amount"], "source_status": row["status"],
		}
		if _, err := svc.Create(ctx, Tenant, "ClinicVisit", id, attrs); err != nil {
			return nil, fmt.Errorf("promote %s: %w", id, err)
		}
		switch fmt.Sprint(row["status"]) {
		case "confirmed":
			if err := execute(ctx, svc, actor, id, "ConfirmVisit", "clinic.confirm", "clinic.visit"); err != nil {
				return nil, err
			}
		case "completed":
			if err := execute(ctx, svc, actor, id, "ConfirmVisit", "clinic.confirm", "clinic.visit"); err != nil {
				return nil, err
			}
			if err := execute(ctx, svc, actor, id, "CompleteVisit", "clinic.complete", "clinic.visit"); err != nil {
				return nil, err
			}
		case "no_show":
			if err := execute(ctx, svc, actor, id, "MarkNoShow", "clinic.mark_no_show", "clinic.visit"); err != nil {
				return nil, err
			}
		}
		visits++
	}

	if err := svc.PutApproval(ctx, Tenant, "approval-followup", "ClinicVisit/V-1001", "clinic.followup", "admin", false); err != nil {
		return nil, err
	}
	if _, err := svc.DecideApproval(ctx, Tenant, "approval-followup", "admin", true); err != nil {
		return nil, err
	}
	if err := execute(ctx, svc, actor, "V-1001", "ScheduleFollowUp", "clinic.followup", "clinic.followup"); err != nil {
		return nil, err
	}

	goal := operating.Goal{ID: "clinic-followup", Name: "Improve clinic follow-up rate", Owner: "admin", Capability: "clinic.followup", Metric: "followup_rate", Target: 80, Status: "active"}
	plan, err := svc.CreateOperatingPlan(ctx, Tenant, goal, []operating.TaskSpec{
		{ID: "followup-no-show", Name: "Follow up no-show patients", Owner: "admin", Capability: "clinic.followup", Priority: 9, Risk: "R2", MaxAttempts: 2},
	})
	if err != nil {
		return nil, err
	}
	if _, err := svc.UpdateOperatingTask(ctx, Tenant, "followup-no-show", "completed"); err != nil {
		return nil, err
	}

	for _, def := range pkg.CapabilityCatalog {
		if _, err := svc.PutCapabilityDefinition(ctx, Tenant, capability.Definition{
			ID: def.ID, Name: def.Name, Category: def.Category, Description: def.Description,
			Risk: def.Risk, Environments: def.Environments, TargetLevel: def.TargetLevel,
		}); err != nil {
			return nil, err
		}
	}
	if _, err := svc.PutCapabilityProvider(ctx, Tenant, capability.Manifest{
		ID: "clinic-ops-team", TenantID: Tenant, Kind: capability.KindHuman,
		Capabilities: []string{"clinic.visit", "clinic.followup"}, Environments: []string{"business"},
		Permissions: []string{"clinic.confirm", "clinic.complete"}, Risk: "R2", Quality: 91, CostPerCall: 8, Enabled: true,
	}); err != nil {
		return nil, err
	}
	if err := svc.PutCapabilityScore(ctx, Tenant, "clinic.visit", 91, map[string]any{"evidence": "real-source-pilot"}); err != nil {
		return nil, err
	}
	if err := svc.PutCapabilityScore(ctx, Tenant, "clinic.followup", 86, map[string]any{"evidence": "real-source-pilot"}); err != nil {
		return nil, err
	}
	if _, err := svc.DataAccess(ctx, Tenant, "admin", []string{"admin"}, data.AccessRequest{
		ID: "pilot-access", TenantID: Tenant, ActorID: "admin", Purpose: "clinic pilot review",
		Contract: contract.ID, Fields: []string{"visit_id", "clinic_id", "amount"}, Classification: "internal",
	}); err != nil {
		return nil, err
	}
	return map[string]any{
		"tenant": Tenant, "version": Version, "connector": "clinic-pg", "records": sync.Records,
		"visits": visits, "approval": "approved", "followup_visit": "V-1001",
		"goal": goal.ID, "activity": plan.Activity.ID, "task": "followup-no-show", "snapshots": len(snapshots),
	}, nil
}

func execute(ctx context.Context, svc *pg.Service, actor governance.Identity, entityID, command, permission, capability string) error {
	g, err := svc.IssueGrant(ctx, actor, eep.Grant{
		ID:       "pilot-grant-" + entityID + "-" + command,
		TenantID: Tenant, OwnerID: "pilot", OwnerKind: "human", ActorID: actor.ID,
		Capability: capability, EntityType: "ClinicVisit", EntityID: entityID,
		Permission: permission, Risk: "R2", MaxCalls: 1, ExpiresAt: time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		return fmt.Errorf("grant %s/%s: %w", entityID, command, err)
	}
	if _, err := svc.Execute(ctx, eep.Request{
		ID: "pilot-" + entityID + "-" + command, TenantID: Tenant, Actor: actor,
		GrantID: g.ID, Capability: capability, EntityType: "ClinicVisit", EntityID: entityID, Command: command,
	}); err != nil {
		return fmt.Errorf("execute %s/%s: %w", entityID, command, err)
	}
	return nil
}

func toDataFields(in []kernel.DataField) []data.Field {
	out := make([]data.Field, 0, len(in))
	for _, f := range in {
		out = append(out, data.Field{Name: f.Name, Type: f.Type, Classification: f.Classification, Required: f.Required})
	}
	return out
}
