package pg

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestSharedLimiterAcrossInstances proves the PostgreSQL token bucket is
// authoritative across API processes rather than per-process state.
func TestSharedLimiterAcrossInstances(t *testing.T) {
	ctx := context.Background()
	pool, err := Open(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	key := fmt.Sprintf("ratelimit_test_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, `DELETE FROM eoi_core.rate_limit_bucket WHERE key = $1`, key); err != nil {
		t.Fatal(err)
	}
	a := NewSharedLimiter(pool, 1, 3)
	b := NewSharedLimiter(pool, 1, 3)
	for i := 0; i < 3; i++ {
		if !a.AllowWith(key, 1, 3) {
			t.Fatalf("call %d should consume an initial token", i+1)
		}
	}
	if b.AllowWith(key, 1, 3) {
		t.Fatal("second instance should observe the exhausted bucket")
	}
	time.Sleep(1100 * time.Millisecond)
	if !b.AllowWith(key, 1, 3) {
		t.Fatal("bucket should refill at one token per second")
	}
	if err := a.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM eoi_core.rate_limit_bucket WHERE key = $1`, key); err != nil {
		t.Fatal(err)
	}
}

func TestSharedLimiterFallsBackWhenDatabaseIsDown(t *testing.T) {
	ctx := context.Background()
	pool, err := Open(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	limiter := NewSharedLimiter(pool, 10, 10)
	pool.Close()
	if !limiter.Allow("fallback") {
		t.Fatal("closed database should fall back to the local bucket")
	}
}
