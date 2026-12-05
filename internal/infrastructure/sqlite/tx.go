package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// sqlExecer is satisfied by both *sql.DB and *sql.Tx, letting every
// repository route its calls through execer(ctx, r.db) instead of r.db
// directly, so they transparently participate in a transaction started by
// SQLTransactor.WithinTx without changing any repository's constructor or
// the domain Repository interfaces they implement.
type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type txKey struct{}

// execer returns the *sql.Tx stashed on ctx by an enclosing WithinTx call,
// or db itself when there is none — a plain, auto-committing call.
func execer(ctx context.Context, db *sql.DB) sqlExecer {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx
	}
	return db
}

// SQLTransactor runs a sequence of repository calls inside one SQLite
// transaction. It is the infrastructure implementation of any application
// package's own Transactor port (see internal/application/ingest).
type SQLTransactor struct {
	db     *sql.DB
	logger *slog.Logger
	guard  poolGuard
}

// TransactorOption customizes a SQLTransactor at construction.
type TransactorOption func(*SQLTransactor)

// WithPoolHealth makes the transactor log storage events and watch the pool while a transaction
// runs: a call waiting for the connection longer than warn is logged, and longer than timeout
// fails with ErrConnectionWaitTimeout. A zero bound turns that check off.
func WithPoolHealth(logger *slog.Logger, warn, timeout time.Duration) TransactorOption {
	return func(t *SQLTransactor) {
		if logger != nil {
			t.logger = logger
		}
		t.guard = poolGuard{logger: t.logger, warn: warn, timeout: timeout}
	}
}

// NewSQLTransactor creates a SQLTransactor backed by db.
func NewSQLTransactor(db *sql.DB, options ...TransactorOption) *SQLTransactor {
	transactor := &SQLTransactor{db: db, logger: slog.New(slog.DiscardHandler)}
	for _, option := range options {
		option(transactor)
	}
	return transactor
}

// WithinTx begins a transaction, stashes it on the context passed to fn so
// every repository call made through it shares the same transaction (see
// execer above), and commits on success. An error from fn rolls the
// transaction back; the original error is returned, joined with a
// rollback failure if one also occurs. A commit failure is returned as-is.
// A deferred best-effort rollback guards against fn panicking: db.go caps
// the pool at one connection, so a transaction left open by an unwound
// panic would otherwise wedge every later call behind busy_timeout.
func (t *SQLTransactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	rejected := false
	defer t.traceTransaction(callerName())(&err, &rejected)
	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		t.logger.Error("beginning transaction failed", append([]any{"error", err}, PoolStats(t.db)...)...)
		return fmt.Errorf("sqlite: beginning transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	fnCtx, label, stopGuard := t.guard.watch(ctx, t.db)
	defer func() { _ = stopGuard() }()
	var fnErr error
	runGuarded(context.WithValue(fnCtx, txKey{}, tx), label, func(ctx context.Context) { fnErr = fn(ctx) })
	if timeout := stopGuard(); timeout != nil {
		// A function that swallowed the cancellation still must not commit what it wrote.
		if fnErr != nil {
			fnErr = fmt.Errorf("sqlite: %w: %w", timeout, fnErr)
		} else {
			fnErr = fmt.Errorf("sqlite: %w", timeout)
		}
		t.logger.Error("timed out waiting for a database connection inside a transaction",
			append([]any{"error", fnErr}, PoolStats(t.db)...)...)
	}
	if fnErr != nil {
		rejected = !errors.Is(fnErr, ErrConnectionWaitTimeout)
		if rbErr := tx.Rollback(); rbErr != nil {
			rejected = false
			t.logger.Error("rolling back transaction failed", "error", rbErr)
			return errors.Join(fnErr, fmt.Errorf("sqlite: rolling back transaction: %w", rbErr))
		}
		return fnErr
	}

	if err := tx.Commit(); err != nil {
		t.logger.Error("committing transaction failed", append([]any{"error", err}, PoolStats(t.db)...)...)
		return fmt.Errorf("sqlite: committing transaction: %w", err)
	}
	committed = true
	return nil
}

// withTx runs fn in the transaction already on ctx, or in a new one that
// commits when fn succeeds and rolls back otherwise.
func withTx(ctx context.Context, db *sql.DB, fn func(sqlExecer) error) error {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return fn(tx)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}
