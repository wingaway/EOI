package simulation

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"time"

	"eoi/internal/capability"
	"eoi/internal/data"
	"eoi/internal/device"
	"eoi/internal/experience"
	"eoi/internal/intelligence"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/organization"
)

// Options controls a deterministic enterprise drill. Defaults are deliberately
// large enough to exercise batching, checkpointing and consolidation without
// requiring an external broker or TPM.
type Options struct {
	Tenant            string
	Records           int
	CDCEvents         int
	Devices           int
	OrgNodes          int
	LegalEntities     int
	GroupTransactions int
	Seed              int64
}

func (o Options) normalized() Options {
	if o.Tenant == "" {
		o.Tenant = "sim-sealhub"
	}
	if o.Records <= 0 {
		o.Records = 120000
	}
	if o.CDCEvents <= 0 {
		o.CDCEvents = 200000
	}
	if o.Devices <= 0 {
		o.Devices = 2000
	}
	if o.OrgNodes <= 0 {
		o.OrgNodes = 500
	}
	if o.LegalEntities <= 0 {
		o.LegalEntities = 80
	}
	if o.GroupTransactions <= 0 {
		o.GroupTransactions = 60000
	}
	if o.Seed == 0 {
		o.Seed = 20261201
	}
	return o
}

type Record struct {
	Entity     string         `json:"entity"`
	ID         string         `json:"id"`
	Attributes map[string]any `json:"attributes"`
}

type World struct {
	Options       Options
	Records       []Record
	CDCEvents     []data.CDCEvent
	Devices       []device.Device
	Tree          *organization.Tree
	Group         organization.Group
	Transactions  []organization.InternalTransaction
	Understanding *intelligence.Understanding
	Draft         *intelligence.ModelDraft
	Capabilities  capability.PortfolioAssessment
}

type Report struct {
	Records           int                 `json:"records"`
	CDCEvents         int                 `json:"cdc_events"`
	Replicated        int                 `json:"replicated"`
	CheckpointLSN     int64               `json:"checkpoint_lsn"`
	Devices           int                 `json:"devices"`
	DevicesExecutable int                 `json:"devices_executable"`
	OrgNodes          int                 `json:"org_nodes"`
	EffectivePolicy   organization.Policy `json:"effective_policy"`
	LegalEntities     int                 `json:"legal_entities"`
	Transactions      int                 `json:"transactions"`
	EliminatedCents   int64               `json:"eliminated_cents"`
	Uneliminated      int                 `json:"uneliminated"`
	ControlFailures   int                 `json:"control_failures"`
	Migrated          int                 `json:"migrated"`
	MigrationFailed   int                 `json:"migration_failed"`
	DraftEntities     int                 `json:"draft_entities"`
	SchemaEntities    int                 `json:"schema_entities"`
	SchemaRoles       int                 `json:"schema_roles"`
	PortfolioRecords  int                 `json:"portfolio_records"`
	CriticalGaps      int                 `json:"critical_gaps"`
	Duration          time.Duration       `json:"duration"`
}

// Generate builds the second-industry dataset. Seal distribution is
// intentionally different from the dental pilot: quotes, orders, inventory lots,
// suppliers and shipments are distinct operating objects, so a model copied
// from the clinic cannot pass accidentally.
func Generate(opts Options) (*World, error) {
	opts = opts.normalized()
	rng := rand.New(rand.NewSource(opts.Seed))
	world := &World{Options: opts, Tree: organization.NewTree()}

	entities := []string{"DealerCustomer", "SealQuote", "DealerOrder", "InventoryLot", "Supplier", "Shipment", "PriceRule"}
	regions := []string{"South China", "East China", "North China", "West China", "Overseas"}
	for i := 0; i < opts.Records; i++ {
		entity := entities[i%len(entities)]
		id := fmt.Sprintf("%s-%08d", strings.ToLower(entity), i+1)
		world.Records = append(world.Records, Record{
			Entity: entity, ID: id,
			Attributes: map[string]any{
				"id": id, "region": regions[i%len(regions)],
				"amount":  float64(100 + rng.Intn(90000)),
				"outcome": float64(rng.Intn(100)),
				"owner":   "human:ops-" + fmt.Sprint(i%200),
				"status":  []string{"open", "confirmed", "fulfilled", "cancelled"}[i%4],
			},
		})
	}

	for i := 0; i < opts.CDCEvents; i++ {
		record := world.Records[i%len(world.Records)]
		op := []string{"insert", "update", "delete"}[i%3]
		event := data.CDCEvent{
			ID: fmt.Sprintf("cdc-%09d", i+1), TenantID: opts.Tenant, ConnectorID: "sealhub-cdc",
			Entity: record.Entity, Operation: op, LSN: int64(i + 1),
			OccurredAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Second),
			Purpose:    "operating",
			After:      cloneAttrs(record.Attributes),
		}
		if op == "update" || op == "delete" {
			event.Before = cloneAttrs(record.Attributes)
		}
		world.CDCEvents = append(world.CDCEvents, event)
	}

	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for i := 0; i < opts.Devices; i++ {
		trust := "software"
		if i%10 == 0 {
			trust = "hardware"
		}
		d := device.Device{
			ID: fmt.Sprintf("device-%05d", i+1), TenantID: opts.Tenant, Name: fmt.Sprintf("SealHub edge %d", i+1),
			Status: "trusted", Trusted: true, TrustLevel: trust,
			Challenge:          fmt.Sprintf("challenge-%05d", i+1),
			ChallengeExpiresAt: now.Add(time.Hour),
		}
		d.Attestation = &device.Attestation{
			Quote: "simulated:quote-" + d.ID, Nonce: d.Challenge,
			PCREvidence: map[string]string{"pcr0": "measured", "pcr7": "secure-boot"},
			Verified:    true, VerifiedAt: now, ExpiresAt: now.Add(24 * time.Hour), TrustLevel: trust,
		}
		world.Devices = append(world.Devices, d)
	}

	for i := 0; i < opts.OrgNodes; i++ {
		node := organization.Node{
			ID: fmt.Sprintf("org-%04d", i+1), TenantID: opts.Tenant, Name: fmt.Sprintf("SealHub unit %d", i+1),
			Kind: "business_unit", ModelPackageID: "sealhub-model",
		}
		if i > 0 {
			node.ParentID = fmt.Sprintf("org-%04d", (i-1)/4+1)
		}
		if _, err := world.Tree.Add(node); err != nil {
			return nil, err
		}
	}
	rootPolicy := organization.Policy{
		TenantID: opts.Tenant, NodeID: "org-0001",
		AllowedCapabilities: []string{"quote.create", "order.confirm", "inventory.reserve", "shipment.dispatch"},
		DeniedPermissions:   []string{"finance.export"}, MaxDailyCalls: 50000, MaxAmountCents: 50000000,
	}
	if err := world.Tree.SetPolicy(rootPolicy); err != nil {
		return nil, err
	}
	leaf := fmt.Sprintf("org-%04d", opts.OrgNodes)
	if err := world.Tree.SetPolicy(organization.Policy{
		TenantID: opts.Tenant, NodeID: leaf, AllowedCapabilities: []string{"quote.create", "order.confirm"},
		MaxDailyCalls: 5000, MaxAmountCents: 1000000,
	}); err != nil {
		return nil, err
	}

	group := organization.Group{ID: "sealhub-group", TenantID: opts.Tenant, Name: "SealHub Group"}
	for i := 0; i < opts.LegalEntities; i++ {
		entity := organization.LegalEntity{
			ID: fmt.Sprintf("le-%03d", i+1), TenantID: opts.Tenant, Name: fmt.Sprintf("SealHub Legal %d", i+1),
			Jurisdiction: "CN", OwnershipPercent: 100, ConsolidationMethod: "full", FunctionalCurrency: "CNY",
		}
		if i > 0 {
			entity.ParentID = "le-001"
		}
		group.Entities = append(group.Entities, entity)
	}
	world.Group = group
	for i := 0; i < opts.GroupTransactions; i++ {
		from := group.Entities[i%len(group.Entities)].ID
		to := group.Entities[(i+1)%len(group.Entities)].ID
		tx := organization.InternalTransaction{
			ID: fmt.Sprintf("tx-%07d", i+1), TenantID: opts.Tenant, FromEntity: from, ToEntity: to,
			AmountCents: int64(100 + rng.Intn(10000000)), Currency: "CNY", ArmLength: i%17 != 0,
			Eliminated: i%17 != 0, OccurredAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Minute),
		}
		world.Transactions = append(world.Transactions, tx)
	}

	u, err := buildUnderstanding(opts.Tenant)
	if err != nil {
		return nil, err
	}
	world.Understanding = u
	draft, err := intelligence.DraftModelMulti(u, intelligence.DraftOptions{
		ID: "sealhub-model", AccountableOwner: "human:owner",
	}, []intelligence.DraftEntitySpec{
		{Entity: "DealerCustomer", Open: "RegisterCustomer", Close: "DeactivateCustomer", CapOpen: "customer.register", CapClose: "customer.deactivate", MetricID: "active_customers", MetricName: "Active dealers", GoalName: "Grow active dealer base", WorkspaceTitle: "Dealer Master"},
		{Entity: "SealQuote", Open: "CreateQuote", Close: "WinQuote", CapOpen: "quote.create", CapClose: "quote.win", MetricID: "quote_win_rate", MetricName: "Quote win rate", GoalName: "Win profitable quotes", WorkspaceTitle: "Quote Desk"},
		{Entity: "DealerOrder", Open: "ConfirmOrder", Close: "FulfillOrder", CapOpen: "order.confirm", CapClose: "order.fulfill", MetricID: "order_fulfillment", MetricName: "Order fulfillment", GoalName: "Fulfill dealer orders", WorkspaceTitle: "Order Operations"},
		{Entity: "InventoryLot", Open: "ReserveStock", Close: "ReleaseStock", CapOpen: "inventory.reserve", CapClose: "inventory.release", MetricID: "stock_accuracy", MetricName: "Stock accuracy", GoalName: "Keep stock accurate", WorkspaceTitle: "Inventory Control"},
		{Entity: "Supplier", Open: "QualifySupplier", Close: "SuspendSupplier", CapOpen: "supplier.qualify", CapClose: "supplier.suspend", MetricID: "supplier_otd", MetricName: "Supplier on-time delivery", GoalName: "Secure supply", WorkspaceTitle: "Supplier Network"},
		{Entity: "Shipment", Open: "DispatchShipment", Close: "DeliverShipment", CapOpen: "shipment.dispatch", CapClose: "shipment.deliver", MetricID: "delivery_otd", MetricName: "Delivery on-time rate", GoalName: "Deliver on time", WorkspaceTitle: "Logistics"},
		{Entity: "PriceRule", Open: "PublishPrice", Close: "RetirePrice", CapOpen: "price.publish", CapClose: "price.retire", MetricID: "gross_margin", MetricName: "Gross margin", GoalName: "Protect margin", WorkspaceTitle: "Pricing"},
	})
	if err != nil {
		return nil, err
	}
	world.Draft = draft

	world.Capabilities = capability.AssessPortfolio(opts.Tenant, []capability.Definition{
		{ID: "quote.create", Name: "Quote creation", Level: 2, Maturity: 2, TargetLevel: 3, Environments: []string{"business"}},
		{ID: "order.confirm", Name: "Order confirmation", Level: 2, Maturity: 3, TargetLevel: 3, Environments: []string{"business"}, Contract: &capability.Contract{Version: "1"}},
		{ID: "inventory.reserve", Name: "Inventory reservation", Level: 3, Maturity: 2, TargetLevel: 3, Environments: []string{"business"}},
		{ID: "shipment.dispatch", Name: "Shipment dispatch", Level: 3, Maturity: 2, TargetLevel: 3, Environments: []string{"business"}},
	}, []capability.Manifest{
		{ID: "sealhub-ops", TenantID: opts.Tenant, Kind: capability.KindHuman, Capabilities: []string{"quote.create", "order.confirm"}, Environments: []string{"business"}, Quality: 82, CostPerCall: 12, Enabled: true},
		{ID: "sealhub-agent", TenantID: opts.Tenant, Kind: capability.KindAgent, Capabilities: []string{"inventory.reserve", "shipment.dispatch"}, Environments: []string{"business"}, Quality: 76, CostPerCall: 3, Enabled: true},
	}, map[string]int{"quote.create": 3000, "order.confirm": 2000, "inventory.reserve": 2000, "shipment.dispatch": 2000}, nil)
	return world, nil
}

// Run executes the same semantics the production wiring uses, but with an
// in-memory sink and simulated hardware. It returns counts, not a narrative, so
// a regression is visible in CI.
func (w *World) Run(ctx context.Context) (Report, error) {
	start := time.Now()
	report := Report{
		Records: len(w.Records), CDCEvents: len(w.CDCEvents), Devices: len(w.Devices),
		OrgNodes: len(w.Tree.List(w.Options.Tenant)), LegalEntities: len(w.Group.Entities),
		Transactions: len(w.Transactions), DraftEntities: len(w.Draft.Package.Entities),
		PortfolioRecords: len(w.Capabilities.Records), CriticalGaps: w.Capabilities.CriticalGaps,
	}
	if report.DraftEntities < 4 {
		return report, fmt.Errorf("second-industry draft has only %d entities", report.DraftEntities)
	}
	schema := experience.GenerateModelSchema(w.Draft.Package, map[string][]string{})
	report.SchemaEntities = len(schema.Entities)
	report.SchemaRoles = len(schema.Roles)
	if report.SchemaEntities < 4 {
		return report, fmt.Errorf("model-derived experience schema has only %d entities", report.SchemaEntities)
	}

	sink := &countingSink{}
	replicator := &data.Replicator{
		Connector: &data.SliceConnector{ID: "sealhub-cdc", Events: w.CDCEvents},
		Sink:      sink, Checkpoints: data.NewMemoryCheckpointStore(),
		Policy: data.PurposePolicy{AllowedPurposes: []string{"operating"}}, BatchSize: 500,
	}
	replicated, err := replicator.Pump(ctx)
	if err != nil {
		return report, err
	}
	report.Replicated = replicated
	checkpoint, err := replicator.Checkpoints.Load(ctx, "sealhub-cdc")
	if err != nil {
		return report, err
	}
	report.CheckpointLSN = checkpoint.LSN
	if replicated != len(w.CDCEvents) {
		return report, fmt.Errorf("replicated %d of %d CDC events", replicated, len(w.CDCEvents))
	}

	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	verifier := device.SimulatedAttestationVerifier{RequiredPCRs: []string{"pcr0", "pcr7"}}
	for _, d := range w.Devices {
		if d.Attestation != nil {
			if err := device.VerifyAttestation(d, *d.Attestation, verifier, now); err != nil {
				return report, err
			}
		}
		if err := d.CanExecute(now, false); err == nil {
			report.DevicesExecutable++
		}
	}

	report.EffectivePolicy = w.Tree.EffectivePolicy(w.Options.Tenant, fmt.Sprintf("org-%04d", w.Options.OrgNodes), organization.Policy{})
	if report.EffectivePolicy.MaxDailyCalls > 5000 {
		return report, fmt.Errorf("child policy widened parent daily calls: %d", report.EffectivePolicy.MaxDailyCalls)
	}

	consolidation, err := w.Group.Consolidate(w.Transactions, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return report, err
	}
	report.EliminatedCents = consolidation.EliminatedCents
	report.Uneliminated = len(consolidation.Uneliminated)
	report.ControlFailures = len(consolidation.ControlFailures)

	// Exercise a breaking model change and replay the primary entity. This is
	// the same path the PostgreSQL migration runner uses.
	change := model.ChangeSet{
		ID: "sim-migrate-outcome", Rationale: "normalize outcome as text for downstream reporting",
		Changes: []model.ChangeOp{{Op: "replace", Path: "/entities/0/attributes/2/type", Value: json.RawMessage(`"string"`)}},
	}
	result, err := model.ApplyChangeSet(w.Draft.Package, change)
	if err != nil {
		return report, err
	}
	for _, record := range w.Records {
		if record.Entity != w.Draft.Package.Entities[0].Name {
			continue
		}
		if _, err := model.MigrateInstance(record.Entity, record.Attributes, result.Migration.Steps); err != nil {
			report.MigrationFailed++
			continue
		}
		report.Migrated++
	}
	if report.MigrationFailed > 0 {
		return report, fmt.Errorf("%d records failed migration", report.MigrationFailed)
	}

	report.Duration = time.Since(start)
	return report, nil
}

type countingSink struct {
	count int
}

func (s *countingSink) Apply(_ context.Context, _ data.CDCEvent) error {
	s.count++
	return nil
}

func buildUnderstanding(tenant string) (*intelligence.Understanding, error) {
	sources := []intelligence.Source{
		{ID: "src-1", Kind: "interview", Title: "SealHub founder interview"},
		{ID: "src-2", Kind: "erp", Title: "Dealer order export"},
		{ID: "src-3", Kind: "policy", Title: "Price approval policy"},
	}
	facts := []intelligence.FactInput{
		{Domain: "strategy_model", Statement: "Grow profitable dealer recurring revenue", SourceIDs: []string{"src-1"}, Confidence: 90},
		{Domain: "market_customer_model", Statement: "Serve industrial seal distributors and their maintenance customers", SourceIDs: []string{"src-1"}, Confidence: 85},
		{Domain: "value_proposition_model", Statement: "Guarantee fit, availability and same-day dispatch for critical seals", SourceIDs: []string{"src-1"}, Confidence: 82},
		{Domain: "business_model", Statement: "Earn product margin plus replenishment service fees", SourceIDs: []string{"src-1"}, Confidence: 80},
		{Domain: "value_creation_model", Statement: "Quote, confirm order, reserve inventory, dispatch and deliver", SourceIDs: []string{"src-2"}, Confidence: 88},
		{Domain: "capability_architecture", Statement: "Quote creation and inventory reservation are the bottleneck capabilities", SourceIDs: []string{"src-1"}, Confidence: 78},
		{Domain: "operating_structure", Statement: "Regional warehouses and dealer success teams own fulfillment", SourceIDs: []string{"src-1"}, Confidence: 80},
		{Domain: "governance_model", Statement: "Price exceptions above 5 percent require a human approver", SourceIDs: []string{"src-3"}, Confidence: 92},
		{Domain: "performance_evolution_model", Statement: "Track quote win rate, order fulfillment and delivery on-time rate", SourceIDs: []string{"src-2"}, Confidence: 86},
	}
	return intelligence.Understand(intelligence.UnderstandRequest{TenantID: tenant, Subject: "SealHub seal distribution", Sources: sources, Facts: facts})
}

func cloneAttrs(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// SortedEntities is a small helper for deterministic reporting.
func SortedEntities(records []Record) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, record := range records {
		if !seen[record.Entity] {
			seen[record.Entity] = true
			out = append(out, record.Entity)
		}
	}
	sort.Strings(out)
	return out
}

// Ensure the draft is a compiled kernel package when used by callers that only
// need the schema.
func (w *World) Package() kernel.Package {
	if w.Draft == nil {
		return kernel.Package{}
	}
	return w.Draft.Package
}
