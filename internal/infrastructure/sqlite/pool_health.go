package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"
)

// ErrConnectionWaitTimeout reports that a call inside a transaction waited longer than the
// configured bound for a database connection. The pool holds a single connection, so such a wait
// means a repository method used the pool directly instead of the transaction in its context.
var ErrConnectionWaitTimeout = errors.New("timed out waiting for a database connection")

// PoolStats returns the pool statistics as log attributes: connections in use and open, how many
// calls had to wait for one and for how long in total.
func PoolStats(db *sql.DB) []any {
	stats := db.Stats()
	return []any{
		"in_use", stats.InUse,
		"open", stats.OpenConnections,
		"wait_count", stats.WaitCount,
		"wait_duration_ms", stats.WaitDuration.Milliseconds(),
	}
}

// poolGuard watches the pool while a transaction holds its only connection.
type poolGuard struct {
	logger  *slog.Logger
	warn    time.Duration
	timeout time.Duration
}

const (
	minPollInterval = time.Millisecond
	maxPollInterval = 250 * time.Millisecond
	pollsPerBound   = 4
)

func (g poolGuard) enabled() bool { return g.warn > 0 || g.timeout > 0 }

func (g poolGuard) pollInterval() time.Duration {
	bound := g.timeout
	if bound <= 0 || (g.warn > 0 && g.warn < bound) {
		bound = g.warn
	}
	return min(max(bound/pollsPerBound, minPollInterval), maxPollInterval)
}

// watch returns the context to hand to the transaction function and a stop function to call
// when it returns. While the function runs, a call that queues for a connection is a call that
// cannot be served until the transaction ends: after the warn bound it is logged, and after the
// timeout bound the function's context is cancelled with ErrConnectionWaitTimeout as its cause,
// which aborts that call. Only that context is cancelled — never a statement or a model call, and
// the transaction itself is rolled back by its caller, not by the cancellation.
func (g poolGuard) watch(ctx context.Context, db *sql.DB) (context.Context, func() error) {
	if !g.enabled() {
		return ctx, func() error { return nil }
	}
	child, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	finished := make(chan struct{})
	baseline := db.Stats().WaitCount
	go func() {
		defer close(finished)
		g.poll(child, cancel, db, baseline, done)
	}()
	return child, func() error {
		close(done)
		<-finished
		cause := context.Cause(child)
		cancel(nil)
		if errors.Is(cause, ErrConnectionWaitTimeout) {
			return cause
		}
		return nil
	}
}

func (g poolGuard) poll(ctx context.Context, cancel context.CancelCauseFunc, db *sql.DB, baseline int64, done <-chan struct{}) {
	ticker := time.NewTicker(g.pollInterval())
	defer ticker.Stop()
	var waitingSince time.Time
	warned := false
	lastWaitDuration := db.Stats().WaitDuration
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			stats := db.Stats()
			if stats.WaitDuration != lastWaitDuration {
				// A waiter ended (served or cancelled): what is still counted may be gone, so start over.
				lastWaitDuration = stats.WaitDuration
				baseline, waitingSince, warned = stats.WaitCount, time.Time{}, false
				continue
			}
			if stats.WaitCount <= baseline {
				continue
			}
			if waitingSince.IsZero() {
				waitingSince = now
			}
			waited := now.Sub(waitingSince)
			if g.warn > 0 && !warned && waited >= g.warn {
				warned = true
				g.logger.Warn("waiting for a database connection", append([]any{"wait_ms", waited.Milliseconds()}, PoolStats(db)...)...)
			}
			if g.timeout > 0 && waited >= g.timeout {
				cancel(ErrConnectionWaitTimeout)
				return
			}
		}
	}
}
