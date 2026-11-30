package tenantstatus

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Channel is the PostgreSQL NOTIFY channel used by SetTenantStatus. The
// payload is a tenant ID, or an empty string for a full invalidation.
const Channel = "eoi_tenant_status"

// Listener keeps a dedicated PostgreSQL connection in LISTEN mode. If the
// connection drops, it invalidates the local cache and retries; the cache TTL
// remains the hard upper bound on propagation even when notifications are lost.
type Listener struct {
	Pool      *pgxpool.Pool
	Cache     *Cache
	Reconnect time.Duration
	Logf      func(format string, args ...any)
}

func (l *Listener) Run(ctx context.Context) error {
	if l.Pool == nil || l.Cache == nil {
		return errors.New("tenant status listener requires pool and cache")
	}
	if l.Reconnect <= 0 {
		l.Reconnect = time.Second
	}
	logf := l.Logf
	if logf == nil {
		logf = log.Printf
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		err := l.listenOnce(ctx, logf)
		if ctx.Err() != nil {
			return nil
		}
		// A dropped listener may have missed notifications. Clear everything so
		// the next request rebuilds from PostgreSQL rather than serving stale
		// suspended/active state.
		l.Cache.InvalidateAll()
		logf("tenant status listener disconnected: %v; retrying in %s", err, l.Reconnect)
		timer := time.NewTimer(l.Reconnect)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

func (l *Listener) listenOnce(ctx context.Context, logf func(string, ...any)) error {
	conn, err := l.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "LISTEN "+Channel); err != nil {
		return err
	}
	logf("tenant status listener started channel=%s", Channel)
	for {
		notification, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if notification == nil {
			continue
		}
		tenantID := strings.TrimSpace(notification.Payload)
		if tenantID == "" {
			l.Cache.InvalidateAll()
			continue
		}
		l.Cache.Invalidate(tenantID)
	}
}
