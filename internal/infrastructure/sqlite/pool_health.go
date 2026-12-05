package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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

// txLabel is the goroutine profile label that marks the goroutines running a transaction
// function, so the guard can tell a call that waits inside the transaction from one that waits
// outside it.
const txLabel = "athena_tx"

// txSequence numbers the guarded transactions of the process.
var txSequence atomic.Uint64

// watch returns the context to hand to the transaction function, the profile label value that
// identifies the function's goroutines and a stop function to call when it returns; calling stop
// again returns the same result, so it can also be deferred against a panicking function. While the
// function runs, a call that queues for a connection is a call that cannot be served until the
// transaction ends: after the warn bound it is logged. After the timeout bound the guard looks for
// the waiter among the function's own goroutines (those labelled with the returned value, see
// runGuarded): only then is it waiting for the connection the transaction itself holds, a wait
// that never ends, and the function's context is cancelled with ErrConnectionWaitTimeout as its
// cause. A waiter outside the transaction is only logged, because it is served as soon as the
// transaction ends.
func (g poolGuard) watch(ctx context.Context, db *sql.DB) (context.Context, string, func() error) {
	if !g.enabled() {
		return ctx, "", func() error { return nil }
	}
	label := strconv.FormatUint(txSequence.Add(1), 10)
	child, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	finished := make(chan struct{})
	baseline := db.Stats().WaitCount
	go func() {
		defer close(finished)
		g.poll(child, cancel, db, baseline, label, done)
	}()
	stop := sync.OnceValue(func() error {
		close(done)
		<-finished
		cause := context.Cause(child)
		cancel(nil)
		if errors.Is(cause, ErrConnectionWaitTimeout) {
			return cause
		}
		return nil
	})
	return child, label, stop
}

// runGuarded runs fn with the goroutine label of the transaction, which the goroutines fn starts
// inherit. An empty label (the guard is off) runs fn as is.
func runGuarded(ctx context.Context, label string, fn func(context.Context)) {
	if label == "" {
		fn(ctx)
		return
	}
	pprof.Do(ctx, pprof.Labels(txLabel, label), fn)
}

// poll starts its clock at the first wait counted since the transaction began. The wait count is
// pool-wide and only grows, so it says that someone waited, not who or whether they still do; the
// goroutine profile says both (see connectionWaiters). It is read at the warn bound, so the
// warning names a wait that is still going on, and at every timeout bound: a wait of the
// transaction's own goroutines cancels it, any other is only logged and the clock starts over.
// A waiter that ends never resets the baseline, so one that is still blocked is never lost.
func (g poolGuard) poll(ctx context.Context, cancel context.CancelCauseFunc, db *sql.DB, baseline int64, label string, done <-chan struct{}) {
	ticker := time.NewTicker(g.pollInterval())
	defer ticker.Stop()
	var waitingSince time.Time
	warned := false
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if db.Stats().WaitCount <= baseline {
				continue
			}
			if waitingSince.IsZero() {
				waitingSince = now
			}
			waited := now.Sub(waitingSince)
			if g.warn > 0 && !warned && waited >= g.warn {
				warned = true
				if _, waiting := connectionWaiters(label); waiting {
					g.logger.Warn("waiting for a database connection", append([]any{"wait_ms", waited.Milliseconds()}, PoolStats(db)...)...)
				}
			}
			if g.timeout <= 0 || waited < g.timeout {
				continue
			}
			own, waiting := connectionWaiters(label)
			if own {
				cancel(ErrConnectionWaitTimeout)
				return
			}
			if waiting {
				// Served as soon as the transaction ends; the transaction itself is fine.
				g.logger.Warn("a call outside the transaction is waiting for its connection",
					append([]any{"wait_ms", waited.Milliseconds()}, PoolStats(db)...)...)
			}
			waitingSince = now
		}
	}
}

// connectionWaiters reads the goroutine profile and reports whether a goroutine labelled with the
// transaction's label (own) and whether any goroutine at all (waiting) is blocked waiting for a
// pooled connection. The profile's debug=1 form groups the goroutines by stack and labels in
// blank-line separated records.
func connectionWaiters(label string) (own, waiting bool) {
	profile := pprof.Lookup("goroutine")
	if profile == nil {
		return false, false
	}
	var buffer bytes.Buffer
	if err := profile.WriteTo(&buffer, 1); err != nil {
		return false, false
	}
	labelled := strconv.Quote(txLabel) + ":" + strconv.Quote(label)
	for record := range strings.SplitSeq(buffer.String(), "\n\n") {
		if !strings.Contains(record, "database/sql.(*DB).conn+") {
			continue
		}
		waiting = true
		if strings.Contains(record, labelled) {
			return true, true
		}
	}
	return false, waiting
}
