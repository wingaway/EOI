// Package demo builds the hermetic EOI offline demonstration. It intentionally
// uses only local fixtures and synthetic records; no external API, LLM, IdP or
// real customer data is involved.
package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"eoi/internal/capability"
	"eoi/internal/data"
	"eoi/internal/governance"
	"eoi/internal/intelligence"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/operating"
	"eoi/internal/pg"
)

const Tenant = "demo"
const BaseVersion = "1.0.0"
const Version = "1.2.0"

// BuildPackage extends the sales-order pack into the eight-workspace,
// experience-schema v2 demonstration model.
func BuildPackage(basePath string) (kernel.Package, error) {
	c, err := model.Load(basePath)
	if err != nil {
		return kernel.Package{}, err
	}
	pkg := c.Package
	pkg.Version = Version
	pkg.Description = "EOI offline demo — sales order, eight workspaces, local fixtures"
	for i := range pkg.Entities {
		if pkg.Entities[i].Name != "SalesOrder" {
			continue
		}
		pkg.Entities[i].Attributes = append(pkg.Entities[i].Attributes,
			kernel.Attribute{Name: "region", Type: "string"},
			kernel.Attribute{Name: "owner", Type: "string"},
			kernel.Attribute{Name: "priority", Type: "string"},
			kernel.Attribute{Name: "due_date", Type: "string"},
			kernel.Attribute{Name: "channel", Type: "string"},
			kernel.Attribute{Name: "risk_level", Type: "string"},
			kernel.Attribute{Name: "margin", Type: "decimal"},
		)
	}
	pkg.Relations = []kernel.Relation{{Name: "customer_orders", From: "Customer", To: "SalesOrder", Cardinality: "many"}}
	pkg.Entities = append(pkg.Entities, demoEntities()...)
	pkg.Commands = append(pkg.Commands, demoCommands()...)
	pkg.Capabilities = append(pkg.Capabilities,
		kernel.Capability{ID: "executive.report", Environments: []string{"business"}},
		kernel.Capability{ID: "manager.dispatch", Environments: []string{"business"}},
		kernel.Capability{ID: "agent.review", Environments: []string{"business"}},
		kernel.Capability{ID: "capability.manage", Environments: []string{"business"}},
		kernel.Capability{ID: "model.release", Environments: []string{"business"}},
		kernel.Capability{ID: "data.sync", Environments: []string{"business"}},
		kernel.Capability{ID: "governance.review", Environments: []string{"business"}},
	)
	pkg.Metrics = []kernel.Metric{
		{ID: "revenue", Name: "Confirmed Revenue", Unit: "CNY", Target: 500000},
		{ID: "fulfillment_rate", Name: "Fulfillment Rate", Unit: "%", Target: 95},
		{ID: "task_completion", Name: "Task Completion Rate", Unit: "%", Target: 90},
		{ID: "agent_approval", Name: "Agent Adoption Rate", Unit: "%", Target: 80},
		{ID: "capability_quality", Name: "Capability Quality", Unit: "score", Target: 90},
		{ID: "release_health", Name: "Model Release Health", Unit: "%", Target: 98},
		{ID: "sync_success", Name: "Data Sync Success Rate", Unit: "%", Target: 99},
		{ID: "governance_sla", Name: "Governance SLA", Unit: "%", Target: 95},
	}
	pkg.CapabilityCatalog = []kernel.CapabilityDefinition{
		{ID: "sales.confirm", Name: "Order Confirmation", Category: "sales", Description: "Confirm sales orders", Risk: "R1", Environments: []string{"business"}, TargetLevel: 4},
		{ID: "sales.fulfill", Name: "Order Fulfillment", Category: "sales", Description: "Drive order fulfillment", Risk: "R2", Environments: []string{"business"}, TargetLevel: 3},
		{ID: "data.quality", Name: "Data Quality", Category: "data", Description: "Offline quality and lineage", Risk: "R1", Environments: []string{"business"}, TargetLevel: 3},
		{ID: "governance.review", Name: "Governance Review", Category: "governance", Description: "Approval and policy review", Risk: "R3", Environments: []string{"business"}, TargetLevel: 4},
		{ID: "executive.report", Name: "Executive Reporting", Category: "executive", Description: "Publish operating metrics", Risk: "R1", Environments: []string{"business"}, TargetLevel: 3},
		{ID: "manager.dispatch", Name: "Task Dispatch", Category: "manager", Description: "Assign and complete tasks", Risk: "R2", Environments: []string{"business"}, TargetLevel: 3},
		{ID: "agent.review", Name: "Agent Review", Category: "agent", Description: "Approve or reject agent proposals", Risk: "R2", Environments: []string{"business"}, TargetLevel: 4},
		{ID: "capability.manage", Name: "Capability Governance", Category: "capability", Description: "Activate and retire capabilities", Risk: "R2", Environments: []string{"business"}, TargetLevel: 3},
		{ID: "model.release", Name: "Model Release", Category: "model", Description: "Publish and activate model releases", Risk: "R3", Environments: []string{"business"}, TargetLevel: 4},
		{ID: "data.sync", Name: "Data Sync", Category: "data", Description: "Run and retry data sync", Risk: "R1", Environments: []string{"business"}, TargetLevel: 3},
	}
	pkg.DataContracts = []kernel.DataContract{
		{ID: "sales_orders", Name: "Sales Orders", SystemOfRecord: "local-fixture", Classification: "internal", Fields: []kernel.DataField{
			{Name: "id", Type: "string", Classification: "internal", Required: true},
			{Name: "customer_id", Type: "string", Classification: "internal", Required: true},
			{Name: "amount", Type: "decimal", Classification: "confidential", Required: true},
			{Name: "status", Type: "string", Classification: "internal"},
			{Name: "region", Type: "string", Classification: "internal"},
		}},
		{ID: "health_feed", Name: "Health Events", SystemOfRecord: "local-fixture", Classification: "internal", Fields: []kernel.DataField{
			{Name: "id", Type: "string", Classification: "internal", Required: true},
			{Name: "status", Type: "string", Classification: "internal", Required: true},
			{Name: "score", Type: "number", Classification: "internal", Required: true},
		}},
		{ID: "clinic_visits", Name: "Clinic Visit Records", SystemOfRecord: "clinic-postgres", Classification: "confidential", Fields: []kernel.DataField{
			{Name: "visit_id", Type: "string", Classification: "internal", Required: true},
			{Name: "patient_id", Type: "string", Classification: "confidential", Required: true},
			{Name: "clinic_id", Type: "string", Classification: "internal", Required: true},
			{Name: "appointment_at", Type: "string", Classification: "internal", Required: true},
			{Name: "treatment", Type: "string", Classification: "internal", Required: true},
			{Name: "amount", Type: "decimal", Classification: "confidential", Required: true},
			{Name: "status", Type: "string", Classification: "internal", Required: true},
		}},
	}
	pkg.Agents = []kernel.AgentProfile{{
		ID: "analyst", Name: "Offline Analyst Agent", Model: "local-mock", Tools: []string{"fixture.list", "fixture.read", "text.summarize"},
		MaxSteps: 8, BudgetCents: 0, Risk: "R1",
	}}
	pkg.Policies = []kernel.Policy{
		{ID: "allow-confirm", Name: "Allow administrator confirmation", Effect: "allow", Roles: []string{"admin", "sales"}, Permissions: []string{"sales_order.confirm"}},
		{ID: "allow-data-read", Name: "Allow administrator to read internal data", Effect: "allow", Roles: []string{"admin"}, Permissions: []string{"data.read"}},
		{ID: "allow-entity-write", Name: "Allow administrator to edit entity attributes", Effect: "allow", Roles: []string{"admin"}, Permissions: []string{"entity.write"}},
		{ID: "allow-demo-actions", Name: "Allow administrator to perform eight-workspace actions", Effect: "allow", Roles: []string{"admin"}, Permissions: []string{
			"sales_order.confirm", "sales_order.fulfill",
			"executive.publish", "manager.assign", "manager.complete",
			"agent.approve", "agent.reject", "capability.activate", "capability.retire",
			"studio.publish", "studio.activate", "operations.start", "operations.complete", "operations.retry",
			"governance.approve", "governance.reject",
			"intelligence.read", "intelligence.manage", "intelligence.analyze",
			"organization.read", "organization.manage", "device.read", "device.manage",
			"capability.network.read", "capability.network.manage",
		}},
		{ID: "deny-restricted", Name: "Deny restricted data export", Effect: "deny", Permissions: []string{"data.export"}, DataClasses: []string{"restricted"}},
	}
	pkg.Workspaces = []kernel.Workspace{
		demoWorkspace("exec", "Executive Cockpit", "executive", "ExecutiveMetric", []string{"metric", "value", "target", "period", "owner", "state"},
			"metric,value,target,period,state", []kernel.WorkspaceAction{{Name: "PublishMetric", Permission: "executive.publish"}}),
		demoWorkspace("manager", "Manager Workspace", "manager", "TeamTask", []string{"title", "owner", "priority", "due_date", "progress", "state"},
			"title,owner,priority,due_date,state", []kernel.WorkspaceAction{{Name: "AssignTask", Permission: "manager.assign"}, {Name: "CompleteTask", Permission: "manager.complete"}}),
		demoWorkspace("employee", "Employee Workspace", "employee", "SalesOrder", []string{"customer_id", "amount", "due_date", "state"},
			"customer_id,amount,due_date,state", []kernel.WorkspaceAction{{Name: "ConfirmOrder", Permission: "sales_order.confirm"}, {Name: "FulfillOrder", Permission: "sales_order.fulfill"}}),
		demoWorkspace("agent", "Agent Workspace", "agent", "AgentProposal", []string{"agent", "goal", "risk_level", "confidence", "state"},
			"agent,goal,risk_level,confidence,state", []kernel.WorkspaceAction{{Name: "ApproveProposal", Permission: "agent.approve"}, {Name: "RejectProposal", Permission: "agent.reject"}}),
		demoWorkspace("capability", "Capability Network", "capability", "CapabilityRecord", []string{"capability", "provider", "quality", "cost", "state"},
			"capability,provider,quality,cost,state", []kernel.WorkspaceAction{{Name: "ActivateCapability", Permission: "capability.activate"}, {Name: "RetireCapability", Permission: "capability.retire"}}),
		demoWorkspace("studio", "Model Studio", "model_studio", "ModelReleaseRecord", []string{"version", "compatibility", "owner", "rollout", "state"},
			"version,compatibility,owner,rollout,state", []kernel.WorkspaceAction{{Name: "PublishRelease", Permission: "studio.publish"}, {Name: "ActivateRelease", Permission: "studio.activate"}}),
		demoWorkspace("operations", "Operating Runtime", "operations", "SyncRunRecord", []string{"connector", "records", "quality", "status", "state"},
			"connector,records,quality,status,state", []kernel.WorkspaceAction{{Name: "StartSync", Permission: "operations.start"}, {Name: "CompleteSync", Permission: "operations.complete"}, {Name: "RetrySync", Permission: "operations.retry"}}),
		demoWorkspace("governance", "Governance Center", "governance", "GovernanceCase", []string{"subject", "permission", "risk_level", "approver", "state"},
			"subject,permission,risk_level,approver,state", []kernel.WorkspaceAction{{Name: "ApproveCase", Permission: "governance.approve"}, {Name: "RejectCase", Permission: "governance.reject"}}),
	}
	if err := pkg.Validate(); err != nil {
		return kernel.Package{}, fmt.Errorf("demo package: %w", err)
	}
	return pkg, nil
}

func demoWorkspace(id, name, kind, entity string, fields []string, listFields string, actions []kernel.WorkspaceAction) kernel.Workspace {
	actionNames := make([]string, 0, len(actions))
	for _, action := range actions {
		actionNames = append(actionNames, action.Name)
	}
	return kernel.Workspace{
		ID: id, Name: name, Kind: kind, Entity: entity, Roles: []string{"admin"}, Fields: fields, Actions: actions,
		Sections: []kernel.WorkspaceSection{
			{ID: "overview", Title: "Overview", Type: "metric", Fields: fields},
			{ID: "list", Title: "Record List", Type: "list", Fields: splitFields(listFields)},
			{ID: "detail", Title: "Details", Type: "detail", Fields: fields},
			{ID: "form", Title: "Form", Type: "form", Fields: fields},
			{ID: "actions", Title: "Actions", Type: "actions", Actions: actionNames},
			{ID: "timeline", Title: "Timeline", Type: "timeline", Fields: []string{"state"}},
		},
	}
}

func demoEntities() []kernel.Entity {
	entity := func(name string, attrs []kernel.Attribute, states []string, initial string) kernel.Entity {
		return kernel.Entity{Name: name, Attributes: attrs, States: states, Initial: initial}
	}
	required := func(name, typ string) kernel.Attribute {
		return kernel.Attribute{Name: name, Type: typ, Required: true}
	}
	optional := func(name, typ string) kernel.Attribute { return kernel.Attribute{Name: name, Type: typ} }
	return []kernel.Entity{
		entity("ExecutiveMetric", []kernel.Attribute{
			required("metric", "string"), required("value", "decimal"), required("target", "decimal"),
			required("period", "string"), optional("owner", "string"),
		}, []string{"draft", "published"}, "draft"),
		entity("TeamTask", []kernel.Attribute{
			required("title", "string"), required("owner", "string"), required("priority", "string"),
			required("due_date", "string"), optional("progress", "decimal"),
		}, []string{"open", "assigned", "completed"}, "open"),
		entity("AgentProposal", []kernel.Attribute{
			required("agent", "string"), required("goal", "string"), required("risk_level", "string"),
			required("confidence", "decimal"),
		}, []string{"proposed", "approved", "rejected"}, "proposed"),
		entity("CapabilityRecord", []kernel.Attribute{
			required("capability", "string"), required("provider", "string"), required("quality", "decimal"),
			required("cost", "decimal"),
		}, []string{"draft", "active", "retired"}, "draft"),
		entity("ModelReleaseRecord", []kernel.Attribute{
			required("version", "string"), required("compatibility", "string"), required("owner", "string"),
			required("rollout", "decimal"),
		}, []string{"draft", "published", "active"}, "draft"),
		entity("SyncRunRecord", []kernel.Attribute{
			required("connector", "string"), required("records", "decimal"), required("quality", "decimal"),
			required("status", "string"),
		}, []string{"queued", "running", "completed", "failed"}, "queued"),
		entity("GovernanceCase", []kernel.Attribute{
			required("subject", "string"), required("permission", "string"), required("risk_level", "string"),
			required("approver", "string"),
		}, []string{"pending", "approved", "rejected"}, "pending"),
	}
}

func demoCommands() []kernel.Command {
	command := func(name, entity string, from []string, to, permission, capability, risk string) kernel.Command {
		return kernel.Command{Name: name, Entity: entity, From: from, To: to, Permission: permission, Capability: capability, Risk: risk}
	}
	return []kernel.Command{
		command("PublishMetric", "ExecutiveMetric", []string{"draft"}, "published", "executive.publish", "executive.report", "R1"),
		command("AssignTask", "TeamTask", []string{"open"}, "assigned", "manager.assign", "manager.dispatch", "R1"),
		command("CompleteTask", "TeamTask", []string{"assigned"}, "completed", "manager.complete", "manager.dispatch", "R2"),
		command("ApproveProposal", "AgentProposal", []string{"proposed"}, "approved", "agent.approve", "agent.review", "R2"),
		command("RejectProposal", "AgentProposal", []string{"proposed"}, "rejected", "agent.reject", "agent.review", "R2"),
		command("ActivateCapability", "CapabilityRecord", []string{"draft"}, "active", "capability.activate", "capability.manage", "R1"),
		command("RetireCapability", "CapabilityRecord", []string{"active"}, "retired", "capability.retire", "capability.manage", "R2"),
		command("PublishRelease", "ModelReleaseRecord", []string{"draft"}, "published", "studio.publish", "model.release", "R2"),
		command("ActivateRelease", "ModelReleaseRecord", []string{"published"}, "active", "studio.activate", "model.release", "R3"),
		command("StartSync", "SyncRunRecord", []string{"queued"}, "running", "operations.start", "data.sync", "R1"),
		command("CompleteSync", "SyncRunRecord", []string{"running"}, "completed", "operations.complete", "data.sync", "R1"),
		command("RetrySync", "SyncRunRecord", []string{"failed"}, "running", "operations.retry", "data.sync", "R1"),
		command("ApproveCase", "GovernanceCase", []string{"pending"}, "approved", "governance.approve", "governance.review", "R3"),
		command("RejectCase", "GovernanceCase", []string{"pending"}, "rejected", "governance.reject", "governance.review", "R3"),
	}
}

func splitFields(csv string) []string {
	raw := strings.Split(csv, ",")
	out := make([]string, 0, len(raw))
	for _, value := range raw {
		if strings.TrimSpace(value) != "" {
			out = append(out, strings.TrimSpace(value))
		}
	}
	return out
}

// Reset wipes and rebuilds the demo tenant. It is safe to run repeatedly.
func Reset(ctx context.Context, svc *pg.Service, basePath string) (map[string]any, error) {
	data.SetFixtureDir(filepath.Join(filepath.Dir(basePath), "fixtures"))
	if err := svc.ResetTenant(ctx, Tenant); err != nil {
		return nil, err
	}
	if err := svc.EnsureTenant(ctx, Tenant, "EOI Offline Demo"); err != nil {
		return nil, err
	}
	for _, permission := range []string{
		"entity.read", "entity.write", "model.read", "model.manage", "operating.read", "operating.manage",
		"capability.read", "capability.manage", "data.read", "data.manage", "agent.read", "agent.manage",
		"governance.read", "governance.manage", "audit.read", "provider.read", "provider.manage",
		"grant.issue", "execution.request", "execution.verify", "billing.read",
		"sales_order.confirm", "sales_order.fulfill",
		"executive.publish", "manager.assign", "manager.complete", "agent.approve", "agent.reject",
		"capability.activate", "capability.retire", "studio.publish", "studio.activate",
		"operations.start", "operations.complete", "operations.retry", "governance.approve", "governance.reject",
		"intelligence.read", "intelligence.manage", "intelligence.analyze",
		"organization.read", "organization.manage", "device.read", "device.manage",
		"capability.network.read", "capability.network.manage",
	} {
		if err := svc.SetRolePermission(ctx, Tenant, "admin", permission); err != nil {
			return nil, err
		}
	}
	pkg, err := BuildPackage(basePath)
	if err != nil {
		return nil, err
	}
	if _, err := svc.CreateModelRelease(ctx, Tenant, pkg, "offline demo baseline", "demo-reset"); err != nil {
		return nil, err
	}
	if _, err := svc.PublishModelRelease(ctx, Tenant, Version, "demo-reset"); err != nil {
		return nil, err
	}
	if _, err := svc.ActivateModelRelease(ctx, Tenant, Version, "demo-reset"); err != nil {
		return nil, err
	}
	for _, item := range []map[string]any{
		{"id": "SO-1001", "customer_id": "C-001", "amount": 1280.5, "region": "South China", "owner": "Manager Lin", "priority": "high", "due_date": "2026-12-05", "channel": "web", "risk_level": "R1", "margin": 220.0},
		{"id": "SO-1002", "customer_id": "C-002", "amount": 860.0, "region": "East China", "owner": "Manager Zhou", "priority": "normal", "due_date": "2026-12-08", "channel": "partner", "risk_level": "R1", "margin": 120.0},
		{"id": "SO-1003", "customer_id": "C-003", "amount": 2400.0, "region": "North China", "owner": "Manager Chen", "priority": "high", "due_date": "2026-12-12", "channel": "direct", "risk_level": "R2", "margin": 410.0},
	} {
		id := item["id"].(string)
		delete(item, "id")
		if _, err := svc.Create(ctx, Tenant, "SalesOrder", id, item); err != nil {
			return nil, err
		}
	}
	for _, group := range []struct {
		entity string
		rows   []map[string]any
	}{
		{"ExecutiveMetric", []map[string]any{
			{"id": "METRIC-001", "metric": "revenue", "value": 480000.0, "target": 500000.0, "period": "2026-Q4", "owner": "admin"},
			{"id": "METRIC-002", "metric": "fulfillment_rate", "value": 92.0, "target": 95.0, "period": "2026-Q4", "owner": "admin"},
			{"id": "METRIC-003", "metric": "task_completion", "value": 88.0, "target": 90.0, "period": "2026-Q4", "owner": "admin"},
		}},
		{"TeamTask", []map[string]any{
			{"id": "TASK-001", "title": "Review high-value orders", "owner": "admin", "priority": "high", "due_date": "2026-12-05", "progress": 0.0},
			{"id": "TASK-002", "title": "Clean up duplicate customers", "owner": "ops-team", "priority": "normal", "due_date": "2026-12-08", "progress": 0.0},
			{"id": "TASK-003", "title": "Inspect fulfillment exceptions", "owner": "admin", "priority": "high", "due_date": "2026-12-10", "progress": 0.0},
		}},
		{"AgentProposal", []map[string]any{
			{"id": "PROP-001", "agent": "analyst", "goal": "Confirm SO-1002", "risk_level": "R1", "confidence": 0.92},
			{"id": "PROP-002", "agent": "analyst", "goal": "Follow up overdue orders", "risk_level": "R2", "confidence": 0.78},
			{"id": "PROP-003", "agent": "analyst", "goal": "Recover low-quality leads", "risk_level": "R1", "confidence": 0.81},
		}},
		{"CapabilityRecord", []map[string]any{
			{"id": "CAP-001", "capability": "sales.confirm", "provider": "ops-team", "quality": 92.0, "cost": 20.0},
			{"id": "CAP-002", "capability": "data.quality", "provider": "fixture-connector", "quality": 96.0, "cost": 0.0},
			{"id": "CAP-003", "capability": "governance.review", "provider": "local-agent", "quality": 84.0, "cost": 5.0},
		}},
		{"ModelReleaseRecord", []map[string]any{
			{"id": "REL-001", "version": "1.3.0", "compatibility": "pending", "owner": "admin", "rollout": 0.0},
			{"id": "REL-002", "version": "1.4.0", "compatibility": "compatible", "owner": "admin", "rollout": 10.0},
			{"id": "REL-003", "version": "2.0.0", "compatibility": "breaking", "owner": "admin", "rollout": 0.0},
		}},
		{"SyncRunRecord", []map[string]any{
			{"id": "SYNC-001", "connector": "erp-sales", "records": 3.0, "quality": 100.0, "status": "queued"},
			{"id": "SYNC-002", "connector": "erp-health", "records": 2.0, "quality": 100.0, "status": "queued"},
			{"id": "SYNC-003", "connector": "clinic-pg", "records": 20.0, "quality": 96.0, "status": "failed"},
		}},
		{"GovernanceCase", []map[string]any{
			{"id": "CASE-001", "subject": "SO-1003 large-value confirmation", "permission": "sales_order.confirm", "risk_level": "R2", "approver": "admin"},
			{"id": "CASE-002", "subject": "Model 2.0.0 release", "permission": "studio.activate", "risk_level": "R3", "approver": "admin"},
			{"id": "CASE-003", "subject": "Connector clinic-pg onboarding", "permission": "data.manage", "risk_level": "R2", "approver": "admin"},
		}},
	} {
		for _, item := range group.rows {
			id := item["id"].(string)
			delete(item, "id")
			if _, err := svc.Create(ctx, Tenant, group.entity, id, item); err != nil {
				return nil, fmt.Errorf("seed %s/%s: %w", group.entity, id, err)
			}
		}
	}
	for _, contract := range pkg.DataContracts {
		if _, err := svc.PutDataContract(ctx, Tenant, data.Contract{
			ID: contract.ID, Name: contract.Name, SystemOfRecord: contract.SystemOfRecord,
			Classification: contract.Classification, Fields: toDataFields(contract.Fields),
		}); err != nil {
			return nil, err
		}
	}
	connectors := []data.Connector{
		{ID: "erp-sales", Name: "Offline Sales ERP", Kind: "fixture", URL: "fixture://demo/sales_orders", Direction: "inbound", Enabled: true,
			Mapping: data.Mapping{ConnectorID: "erp-sales", Fields: map[string]string{"order_id": "id", "customer_id": "customer_id", "amount": "amount", "status": "status"}}},
		{ID: "erp-health", Name: "Offline Health Feed", Kind: "fixture", URL: "fixture://demo/health_feed", Direction: "inbound", Enabled: true,
			Mapping: data.Mapping{ConnectorID: "erp-health", Fields: map[string]string{"id": "id", "status": "status", "score": "score"}}},
	}
	for _, c := range connectors {
		if _, err := svc.CreateDataConnector(ctx, Tenant, c, ""); err != nil {
			return nil, err
		}
	}
	if _, err := svc.SyncDataConnector(ctx, Tenant, "erp-sales", "sales_orders"); err != nil {
		return nil, err
	}
	if _, err := svc.SyncDataConnector(ctx, Tenant, "erp-health", "health_feed"); err != nil {
		return nil, err
	}
	clinicConnector := 0
	if svc.KMSConfigured() {
		auth, _ := json.Marshal(map[string]string{
			"user": "clinic_reader", "password": "clinic_reader",
			"query": "SELECT visit_id, patient_id, clinic_id, appointment_at, treatment, amount, status FROM clinic_raw.visits ORDER BY visit_id",
		})
		clinic := data.Connector{
			ID: "clinic-pg", Name: "Clinic Read-only PostgreSQL", Kind: "postgres",
			URL: "postgres://127.0.0.1:55432/eoi_core?sslmode=disable", Direction: "inbound", Enabled: true,
			Mapping: data.Mapping{ConnectorID: "clinic-pg", Fields: map[string]string{
				"visit_id": "visit_id", "patient_id": "patient_id", "clinic_id": "clinic_id",
				"appointment_at": "appointment_at", "treatment": "treatment", "amount": "amount", "status": "status",
			}},
		}
		if _, err := svc.CreateDataConnector(ctx, Tenant, clinic, string(auth)); err != nil {
			return nil, err
		}
		if _, err := svc.SyncDataConnector(ctx, Tenant, "clinic-pg", "clinic_visits"); err != nil {
			return nil, err
		}
		clinicConnector = 1
	}
	for _, def := range pkg.CapabilityCatalog {
		if _, err := svc.PutCapabilityDefinition(ctx, Tenant, capability.Definition{
			ID: def.ID, Name: def.Name, Category: def.Category, Description: def.Description,
			Risk: def.Risk, Environments: def.Environments, TargetLevel: def.TargetLevel,
		}); err != nil {
			return nil, err
		}
	}
	for _, manifest := range []capability.Manifest{
		{ID: "ops-team", TenantID: Tenant, Kind: capability.KindHuman, Capabilities: []string{"sales.confirm", "sales.fulfill"}, Environments: []string{"business"}, Permissions: []string{"sales_order.confirm"}, Risk: "R1", Quality: 92, CostPerCall: 20, Enabled: true},
		{ID: "local-agent", TenantID: Tenant, Kind: capability.KindAgent, Capabilities: []string{"data.quality", "governance.review"}, Environments: []string{"business"}, Permissions: []string{"data.read"}, Risk: "R2", Quality: 88, CostPerCall: 5, Enabled: true},
		{ID: "fixture-connector", TenantID: Tenant, Kind: capability.KindSoftware, Capabilities: []string{"data.quality", "data.sync"}, Environments: []string{"business"}, Risk: "R1", Quality: 96, CostPerCall: 0, Enabled: true},
		{ID: "platform-team", TenantID: Tenant, Kind: capability.KindHuman, Capabilities: []string{"executive.report", "manager.dispatch", "agent.review", "capability.manage", "model.release"}, Environments: []string{"business"}, Permissions: []string{"governance.manage"}, Risk: "R2", Quality: 90, CostPerCall: 12, Enabled: true},
	} {
		if _, err := svc.PutCapabilityProvider(ctx, Tenant, manifest); err != nil {
			return nil, err
		}
	}
	for _, score := range []struct {
		cap   string
		value int
	}{{"sales.confirm", 92}, {"sales.fulfill", 78}, {"data.quality", 90}, {"governance.review", 84},
		{"executive.report", 86}, {"manager.dispatch", 88}, {"agent.review", 91}, {"capability.manage", 85},
		{"model.release", 93}, {"data.sync", 95}} {
		if err := svc.PutCapabilityScore(ctx, Tenant, score.cap, score.value, map[string]any{"evidence": "offline-demo"}); err != nil {
			return nil, err
		}
	}
	goal := operating.Goal{ID: "grow-revenue", Name: "Grow quarterly revenue", Owner: "admin", Capability: "sales.confirm", Metric: "revenue", Target: 500000, Status: "active"}
	plan, err := svc.CreateOperatingPlan(ctx, Tenant, goal, []operating.TaskSpec{
		{ID: "task-a", Name: "Clean sales orders", Owner: "ops-team", Capability: "data.quality", Priority: 9, Risk: "R1", MaxAttempts: 3},
		{ID: "task-b", Name: "High-value order review", Owner: "admin", Capability: "sales.confirm", DependsOn: []string{"task-a"}, Priority: 8, Risk: "R2", MaxAttempts: 2},
	})
	if err != nil {
		return nil, err
	}
	if _, err := svc.UpdateOperatingTask(ctx, Tenant, "task-a", "completed"); err != nil {
		return nil, err
	}
	if _, err := svc.PutAgentProfile(ctx, Tenant, pg.AgentProfile{
		AgentID: "analyst", Name: "Offline Analyst Agent", Model: "local-mock",
		Tools: []string{"fixture.list", "fixture.read", "text.summarize"}, MaxSteps: 8, BudgetCents: 0, Risk: "R1",
	}); err != nil {
		return nil, err
	}
	run, err := svc.StartAgentRun(ctx, Tenant, "analyst", "Check offline sales order quality")
	if err != nil {
		return nil, err
	}
	if _, err := svc.RecordAgentStep(ctx, Tenant, run.RunID, intelligence.ToolCall{
		Tool: "fixture.read", Arguments: map[string]any{"name": "sales_orders"}, Status: "completed",
		Output: map[string]any{"records": 3}, CostCents: 0, At: time.Now().UTC(),
	}); err != nil {
		return nil, err
	}
	if _, err := svc.FinishAgentRun(ctx, Tenant, run.RunID, "completed"); err != nil {
		return nil, err
	}
	if _, err := svc.SaveAgentProposal(ctx, Tenant, intelligence.Proposal{
		ID: "proposal-1", Actor: governance.Identity{TenantID: Tenant, ID: "analyst", Kind: "agent", Roles: []string{"admin"}},
		Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "SO-1002", Command: "ConfirmOrder",
		AccountableOwner: "human:demo-owner",
		Rationale:        "Order amount and customer data are complete; confirmation recommended.", Status: "proposed",
	}); err != nil {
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
	if err := svc.PutRisk(ctx, Tenant, "risk-1", "Offline demo approval bypass", "governance", "R2", "admin", "mitigated", "PEP enforced policy decision"); err != nil {
		return nil, err
	}
	if err := svc.PutTrustScore(ctx, Tenant, "admin", 92, map[string]any{"evidence": "offline-demo"}); err != nil {
		return nil, err
	}
	if err := svc.PutApproval(ctx, Tenant, "approval-1", "SO-1003", "sales_order.confirm", "admin", false); err != nil {
		return nil, err
	}
	expires := time.Now().UTC().Add(24 * time.Hour)
	if err := svc.PutDelegation(ctx, Tenant, "delegation-1", "admin", "ops-team", []string{"sales_order.confirm"}, &expires); err != nil {
		return nil, err
	}
	if _, err := svc.DataAccess(ctx, Tenant, "admin", []string{"admin"}, data.AccessRequest{
		ID: "access-1", TenantID: Tenant, ActorID: "admin", Purpose: "offline quality review",
		Contract: "sales_orders", Fields: []string{"id", "amount"}, Classification: "internal",
	}); err != nil {
		return nil, err
	}
	return map[string]any{
		"tenant": Tenant, "version": Version, "workspaces": len(pkg.Workspaces),
		"goal": goal.ID, "activity": plan.Activity.ID, "tasks": len(plan.Activity.Tasks),
		"connectors": 2 + clinicConnector, "contracts": len(pkg.DataContracts), "agent_run": run.RunID,
	}, nil
}

func toDataFields(in []kernel.DataField) []data.Field {
	out := make([]data.Field, 0, len(in))
	for _, f := range in {
		out = append(out, data.Field{Name: f.Name, Type: f.Type, Classification: f.Classification, Required: f.Required})
	}
	return out
}

// DefaultBasePath finds the sales-order pack when the CLI starts from the repo
// root or from a cmd working directory.
func DefaultBasePath() string {
	for _, candidate := range []string{"domainpacks/sales_order.json", "../../domainpacks/sales_order.json"} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "domainpacks/sales_order.json"
}

// Verify checks the invariants the demo promises after reset.
func Verify(ctx context.Context, svc *pg.Service) error {
	if _, ok := svc.ActiveModel(Tenant); !ok {
		return fmt.Errorf("demo has no active model")
	}
	instances, err := svc.ListEntities(ctx, Tenant, "SalesOrder", 10)
	if err != nil {
		return err
	}
	if len(instances) < 3 {
		return fmt.Errorf("expected 3 sales orders, got %d", len(instances))
	}
	allowed, err := svc.Allowed(ctx, Tenant, []string{"admin"}, "data.read")
	if err != nil || !allowed {
		return fmt.Errorf("demo admin is missing data.read: %v", err)
	}
	return nil
}
