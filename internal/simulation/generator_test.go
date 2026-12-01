package simulation

import (
	"context"
	"testing"
)

func TestLargeSecondIndustryDrill(t *testing.T) {
	opts := Options{}
	if testing.Short() {
		opts.Records = 10000
		opts.CDCEvents = 15000
		opts.Devices = 200
		opts.OrgNodes = 80
		opts.LegalEntities = 20
		opts.GroupTransactions = 5000
	}
	world, err := Generate(opts)
	if err != nil {
		t.Fatal(err)
	}
	report, err := world.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("primary=%s entity0=%s", world.Draft.Package.Entities[0].Name, world.Records[0].Entity)
	if report.Replicated != report.CDCEvents {
		t.Fatalf("replicated %d of %d", report.Replicated, report.CDCEvents)
	}
	if report.Migrated == 0 || report.MigrationFailed != 0 {
		t.Fatalf("migration result: %+v", report)
	}
	if report.DraftEntities < 4 || report.PortfolioRecords < 4 {
		t.Fatalf("second industry draft is too small: %+v", report)
	}
	if report.SchemaEntities < 4 || report.SchemaRoles == 0 {
		t.Fatalf("model-derived schema is incomplete: %+v", report)
	}
	if report.DevicesExecutable == 0 {
		t.Fatalf("no device could execute: %+v", report)
	}
	t.Logf("records=%d cdc=%d devices=%d org=%d legal=%d tx=%d migrated=%d eliminated=%d schema_entities=%d schema_roles=%d duration=%s",
		report.Records, report.CDCEvents, report.Devices, report.OrgNodes, report.LegalEntities,
		report.Transactions, report.Migrated, report.EliminatedCents, report.SchemaEntities, report.SchemaRoles, report.Duration)
}
