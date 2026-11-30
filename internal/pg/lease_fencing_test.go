package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eoi/internal/eep"
	"eoi/internal/governance"
)

// TestProviderJobLeaseFencing proves the queue is no longer "at most once by
// hope": an expired lease is reclaimed, the fencing token advances, and the
// previous owner's late completion is rejected without touching the job.
func TestProviderJobLeaseFencing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("lease_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "lease fencing"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.provider_job
		(tenant_id, job_id, request_id, provider_id, capability, payload)
		VALUES ($1,'job-lease','req-lease','prov','cap', '{}'::jsonb)`, tenant); err != nil {
		t.Fatal(err)
	}

	first, err := svc.ClaimJobsFor(ctx, tenant, 1, "worker-a", 30*time.Millisecond)
	if err != nil || len(first) != 1 {
		t.Fatalf("first claim: %v jobs=%d", err, len(first))
	}
	if first[0].FencingToken == 0 || first[0].LeaseOwner != "worker-a" {
		t.Fatalf("claim did not stamp lease: %+v", first[0])
	}
	time.Sleep(60 * time.Millisecond)
	second, err := svc.ClaimJobsFor(ctx, tenant, 1, "worker-b", time.Minute)
	if err != nil || len(second) != 1 {
		t.Fatalf("reclaim: %v jobs=%d", err, len(second))
	}
	if second[0].FencingToken <= first[0].FencingToken {
		t.Fatalf("fencing token did not advance: %d -> %d", first[0].FencingToken, second[0].FencingToken)
	}
	stale := first[0]
	if err := svc.CompleteJob(ctx, stale, "succeeded", 200, `{}`, "", time.Time{}); !errors.Is(err, ErrStaleLease) {
		t.Fatalf("stale completion should be rejected, got %v", err)
	}
	var status, owner string
	if err := pool.QueryRow(ctx, `SELECT status, lease_owner FROM eoi_core.provider_job
		WHERE tenant_id=$1 AND job_id='job-lease'`, tenant).Scan(&status, &owner); err != nil {
		t.Fatal(err)
	}
	if status != "running" || owner != "worker-b" {
		t.Fatalf("stale completion changed the job: status=%s owner=%s", status, owner)
	}
	if err := svc.CompleteJob(ctx, second[0], "succeeded", 200, `{"ok":true}`, "", time.Time{}); err != nil {
		t.Fatalf("current owner completion: %v", err)
	}
	if err := svc.CompleteJob(ctx, second[0], "succeeded", 200, `{"ok":true}`, "", time.Time{}); !errors.Is(err, ErrStaleLease) {
		t.Fatalf("double completion should be rejected, got %v", err)
	}
	var leaseUntil *time.Time
	if err := pool.QueryRow(ctx, `SELECT status, lease_owner, lease_until FROM eoi_core.provider_job
		WHERE tenant_id=$1 AND job_id='job-lease'`, tenant).Scan(&status, &owner, &leaseUntil); err != nil {
		t.Fatal(err)
	}
	if leaseUntil != nil {
		t.Fatalf("lease_until not cleared: %v", leaseUntil)
	}
	if status != "succeeded" || owner != "" {
		t.Fatalf("completion did not clear lease: status=%s owner=%s", status, owner)
	}
}

// TestProviderConcurrentClaimsNeverDuplicate exercises SKIP LOCKED: many
// workers polling the same tenant must partition the queue, not double-claim.
func TestProviderConcurrentClaimsNeverDuplicate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("concurrent_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "concurrent claims"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()
	const jobs = 24
	for i := 0; i < jobs; i++ {
		if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.provider_job
			(tenant_id, job_id, request_id, provider_id, capability, payload)
			VALUES ($1,$2,'req-'||$2,'prov','cap','{}'::jsonb)`, tenant, fmt.Sprintf("job-c-%02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	type claimed struct {
		id    string
		token int64
	}
	results := make(chan claimed, jobs)
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for {
				batch, err := svc.ClaimJobsFor(ctx, tenant, 4, fmt.Sprintf("worker-%d", worker), time.Minute)
				if err != nil {
					return
				}
				if len(batch) == 0 {
					return
				}
				for _, job := range batch {
					results <- claimed{id: job.JobID, token: job.FencingToken}
				}
			}
		}(w)
	}
	wg.Wait()
	close(results)
	seen := map[string]int64{}
	for c := range results {
		if _, ok := seen[c.id]; ok {
			t.Fatalf("job %s claimed twice", c.id)
		}
		seen[c.id] = c.token
	}
	if len(seen) != jobs {
		t.Fatalf("claimed %d/%d jobs", len(seen), jobs)
	}
}

// TestAsyncJobFencingRejectsStaleWorker covers the same invariant on the EEP
// queue: the loser of a lease race must learn it lost, including on the failure
// path where it would otherwise have written retry state over the winner.
func TestAsyncJobFencingRejectsStaleWorker(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("asyncfence_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "async fencing"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()
	req := eep.Request{
		ID: "req-async-fence", TenantID: tenant, Actor: governance.Identity{ID: "actor", TenantID: tenant},
		Capability: "cap", EntityType: "Visit", EntityID: "v1", Command: "open",
	}
	raw, _ := json.Marshal(req)
	if _, err := pool.Exec(ctx, `INSERT INTO eoi_core.eep_async_job
		(tenant_id, job_id, request_id, grant_id, request_payload, status)
		VALUES ($1,'job:req-async-fence','req-async-fence','grant-x',$2::jsonb,'queued')`, tenant, raw); err != nil {
		t.Fatal(err)
	}
	jobs, err := svc.ClaimAsyncJobs(ctx, tenant, 1, time.Minute)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("claim: %v jobs=%d", err, len(jobs))
	}
	stale := jobs[0]
	// Simulate another worker reclaiming the job after this lease expired.
	if _, err := pool.Exec(ctx, `UPDATE eoi_core.eep_async_job SET fencing_token=fencing_token+1
		WHERE tenant_id=$1 AND job_id=$2`, tenant, stale.ID); err != nil {
		t.Fatal(err)
	}
	err = svc.RunAsyncJob(ctx, stale)
	if !errors.Is(err, ErrStaleLease) {
		t.Fatalf("stale async worker should get ErrStaleLease, got %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM eoi_core.eep_async_job
		WHERE tenant_id=$1 AND job_id=$2`, tenant, stale.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "running" {
		t.Fatalf("stale worker changed queue state to %s", status)
	}
}
