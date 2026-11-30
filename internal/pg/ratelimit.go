package pg

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eoi/internal/ratelimit"
)

// SharedLimiter is a PostgreSQL-backed token bucket shared by all API
// instances. If the database is unavailable it falls back to a process-local
// bucket so an outage does not turn into an unbounded API outage.
type SharedLimiter struct {
	pool     *pgxpool.Pool
	fallback *ratelimit.Limiter
	rate     int
	burst    int
}

func NewSharedLimiter(pool *pgxpool.Pool, perSecond, burst int) *SharedLimiter {
	if perSecond <= 0 {
		perSecond = 100
	}
	if burst <= 0 {
		burst = perSecond * 2
	}
	return &SharedLimiter{pool: pool, fallback: ratelimit.New(perSecond, burst), rate: perSecond, burst: burst}
}

func (l *SharedLimiter) Allow(key string) bool {
	return l.AllowWith(key, l.rate, l.burst)
}

func (l *SharedLimiter) AllowWith(key string, perSecond, burst int) bool {
	if perSecond <= 0 {
		perSecond = 100
	}
	if burst <= 0 {
		burst = perSecond * 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var allowed bool
	err := l.pool.QueryRow(ctx,
		`SELECT eoi_core.take_rate_limit($1, $2, $3)`, key, float64(perSecond), float64(burst)).Scan(&allowed)
	if err != nil {
		return l.fallback.AllowWith(key, perSecond, burst)
	}
	return allowed
}

// Sweep removes stale buckets. It is safe to call from one instance at a low
// frequency; stale rows cannot influence decisions after their window passes.
func (l *SharedLimiter) Sweep(ctx context.Context) error {
	_, err := l.pool.Exec(ctx, `DELETE FROM eoi_core.rate_limit_bucket WHERE updated_at < now() - interval '10 minutes'`)
	return err
}
