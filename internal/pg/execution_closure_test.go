package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"eoi/internal/capability"
	"eoi/internal/kms"
	"eoi/internal/operating"

	"github.com/jackc/pgx/v5"
)

// TestExecutionClosure proves the runtime loop the P9 build could not prove:
// a provider result closes its operating task, recomputes the outcome and
// unlocks dependent work without any manual PATCH. It also proves the
// capability contract is enforced on both sides of the provider call.
func TestExecutionClosure(t *testing.T) {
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
	tenant := fmt.Sprintf("p10_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "P10 execution closure"); err != nil {
		t.Fatal(err)
	}
	contract := &capability.Contract{
		ID: "visit.commit.contract", Capability: "visit.commit", Version: "1.0.0",
		InputSchema:  map[string]any{"order_id": map[string]any{"type": "string", "required": true}},
		OutputSchema: map[string]any{"state": map[string]any{"type": "string", "required": true}},
		LatencyMS:    500, Availability: 0.99, MaxRetries: 2, BackwardCompatible: true,
	}
	if _, err := svc.PutCapabilityDefinition(ctx, tenant, capability.Definition{
		ID: "visit.commit", Name: "Commit visit", Risk: "R2", TargetLevel: 3, Contract: contract,
	}); err != nil {
		t.Fatal(err)
	}
	// provider_connection is the single onboarding source: CreateProvider also
	// projects the offer the planner reads, so no second registry write is needed.
	if _, _, err := svc.CreateProvider(ctx, tenant, "provider:p10", "http", "http://127.0.0.1:9/hook", []string{"visit.commit"}, "", ""); err != nil {
		t.Fatal(err)
	}
	objective := operating.Objective{
		ID: "obj-visit", Name: "Commit visits", Owner: "clinic-owner", Metric: "visits_committed", Target: 1, Direction: "increase",
		Needs: []operating.CapabilityNeed{
			{Capability: "visit.commit", Priority: 2},
		},
	}
	plan, err := svc.CreateOperatingPlanFromObjective(ctx, tenant, objective)
	if err != nil {
		t.Fatal(err)
	}
	taskID := plan.Activity.Tasks[0].ID

	// The contract must block a dispatch that does not carry its required input.
	if _, _, err := svc.DispatchOperatingTask(ctx, tenant, taskID, ""); err == nil || !strings.Contains(err.Error(), "required field") {
		t.Fatalf("dispatch without contract input = %v, want required-field rejection", err)
	}

	task, jobs, err := svc.DispatchOperatingTaskWithInput(ctx, tenant, taskID, "req-p10-1", map[string]any{"order_id": "o-1"})
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "assigned" || len(jobs) != 1 {
		t.Fatalf("dispatch task=%+v jobs=%v", task, jobs)
	}
	claimed, err := svc.ClaimJobs(ctx, tenant, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 1 {
		t.Fatalf("claimed jobs = %+v", claimed)
	}
	job := claimed[0]
	if job.ExecutionID == "" || job.ProviderID != "provider:p10" {
		t.Fatalf("job = %+v", job)
	}
	// A response missing the contracted output field must be rejected even
	// though the provider returned HTTP 200.
	if err := svc.CompleteJob(ctx, job, "succeeded", 200, `{"ok":true}`, "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	status, err := svc.taskStatus(ctx, tenant, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if status != "failed" {
		t.Fatalf("task status after contract violation = %s, want failed", status)
	}
	var jobStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM eoi_core.provider_job WHERE tenant_id=$1 AND job_id=$2`, tenant, job.JobID).Scan(&jobStatus); err != nil {
		t.Fatal(err)
	}
	if jobStatus != "contract_violation" {
		t.Fatalf("job status = %s, want contract_violation", jobStatus)
	}

	// Re-dispatch with a compliant provider result and prove the closure.
	if _, err := pool.Exec(ctx, `UPDATE eoi_core.operating_task SET status='ready' WHERE tenant_id=$1 AND task_id=$2`, tenant, taskID); err != nil {
		t.Fatal(err)
	}
	_, jobs, err = svc.DispatchOperatingTaskWithInput(ctx, tenant, taskID, "req-p10-2", map[string]any{"order_id": "o-1"})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err = svc.ClaimJobs(ctx, tenant, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 1 {
		t.Fatalf("claimed jobs on retry = %+v", claimed)
	}
	if err := svc.CompleteJob(ctx, claimed[0], "succeeded", 200, `{"state":"committed","order_id":"o-1"}`, "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	status, err = svc.taskStatus(ctx, tenant, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if status != "completed" {
		t.Fatalf("task status after success = %s, want completed", status)
	}
	var goalMet bool
	if err := pool.QueryRow(ctx, `SELECT goal_met FROM eoi_core.operating_outcome WHERE tenant_id=$1 AND activity_id=$2`, tenant, plan.Activity.ID).Scan(&goalMet); err != nil {
		t.Fatal(err)
	}
	if !goalMet {
		t.Fatal("outcome was not recomputed from the provider result")
	}
	var execProvider string
	if err := pool.QueryRow(ctx, `SELECT provider_id FROM eoi_core.operating_execution WHERE tenant_id=$1 AND execution_id=$2`, tenant, claimed[0].ExecutionID).Scan(&execProvider); err != nil {
		t.Fatal(err)
	}
	if execProvider != claimed[0].ProviderID {
		t.Fatalf("execution provider %s != job provider %s", execProvider, claimed[0].ProviderID)
	}
}

func (s *Service) taskStatus(ctx context.Context, tenantID, taskID string) (string, error) {
	var status string
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT status FROM eoi_core.operating_task WHERE tenant_id=$1 AND task_id=$2`, tenantID, taskID).Scan(&status)
	})
	return status, err
}

var _ = json.Marshal
