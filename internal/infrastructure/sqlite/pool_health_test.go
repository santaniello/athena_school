package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func capturedLogger() (*slog.Logger, *bytes.Buffer) {
	var buffer bytes.Buffer
	return slog.New(slog.NewTextHandler(&buffer, nil)), &buffer
}

// TestWithinTx_whenAMethodIgnoresTheTransaction_failsWithTheConnectionTimeout reproduces the
// 2026-11-27 incident: the single pooled connection is held by the transaction, and a repository
// method that uses the pool directly waits for a second one forever.
func TestWithinTx_whenAMethodIgnoresTheTransaction_failsWithTheConnectionTimeout(t *testing.T) {
	// Given a transactor that warns after 20ms and gives up after 100ms
	db := newTestDB(t)
	logger, logged := capturedLogger()
	transactor := NewSQLTransactor(db, WithPoolHealth(logger, 20*time.Millisecond, 100*time.Millisecond))

	// When the function reads through the pool instead of the transaction
	started := time.Now()
	err := transactor.WithinTx(context.Background(), func(ctx context.Context) error {
		rows, queryErr := db.QueryContext(ctx, `SELECT 1`)
		if queryErr != nil {
			return queryErr
		}
		defer func() { _ = rows.Close() }()
		return nil
	})

	// Then it fails within the bound with an error naming the cause, and the log shows the
	// warning and the error
	require.ErrorIs(t, err, ErrConnectionWaitTimeout)
	assert.Less(t, time.Since(started), 5*time.Second)
	out := logged.String()
	assert.Contains(t, out, "transaction started")
	assert.Contains(t, out, "caller=sqlite.TestWithinTx_whenAMethodIgnoresTheTransaction_failsWithTheConnectionTimeout")
	assert.Contains(t, out, "transaction failed")
	assert.Contains(t, out, "level=WARN")
	assert.Contains(t, out, "waiting for a database connection")
	assert.Contains(t, out, "wait_ms=")
	assert.Contains(t, out, "in_use=1")
	assert.Contains(t, out, "level=ERROR")
	assert.Contains(t, out, "timed out waiting for a database connection")

	// and the pool is usable again: the transaction was rolled back
	var one int
	require.NoError(t, db.QueryRow(`SELECT 1`).Scan(&one))
}

func TestWithinTx_whenNothingWaitsForTheConnection_logsNothingAndKeepsTheResult(t *testing.T) {
	// Given a transactor with the guard on
	db := newTestDB(t)
	logger, logged := capturedLogger()
	transactor := NewSQLTransactor(db, WithPoolHealth(logger, 20*time.Millisecond, 100*time.Millisecond))

	// When the function uses the transaction and takes longer than the bound
	err := transactor.WithinTx(context.Background(), func(ctx context.Context) error {
		_, execErr := execer(ctx, db).ExecContext(ctx, `CREATE TABLE IF NOT EXISTS guard_probe (id INTEGER)`)
		time.Sleep(150 * time.Millisecond)
		return execErr
	})

	// Then a long transaction is not cut and nothing but its start and end is logged
	require.NoError(t, err)
	assert.NotContains(t, logged.String(), "level=WARN")
	assert.NotContains(t, logged.String(), "level=ERROR")
	assert.Contains(t, logged.String(), "transaction finished")
}

func TestWithinTx_whenACallOutsideTheTransactionWaits_keepsTheTransaction(t *testing.T) {
	// Given a transactor that gives up after 100ms and a transaction that holds the connection
	// for longer than that while using it
	db := newTestDB(t)
	logger, logged := capturedLogger()
	transactor := NewSQLTransactor(db, WithPoolHealth(logger, 20*time.Millisecond, 100*time.Millisecond))
	holding := make(chan struct{})
	outsideRead := make(chan error, 1)
	go func() {
		<-holding
		var one int
		outsideRead <- db.QueryRowContext(context.Background(), `SELECT 1`).Scan(&one)
	}()

	// When another goroutine, outside the transaction, waits for the connection meanwhile
	err := transactor.WithinTx(context.Background(), func(ctx context.Context) error {
		close(holding)
		time.Sleep(300 * time.Millisecond)
		_, execErr := execer(ctx, db).ExecContext(ctx, `CREATE TABLE IF NOT EXISTS guard_probe (id INTEGER)`)
		return execErr
	})

	// Then the transaction commits, the outside read is served after it and the wait is only
	// logged as a warning
	require.NoError(t, err)
	require.NoError(t, <-outsideRead)
	out := logged.String()
	assert.Contains(t, out, "a call outside the transaction is waiting for its connection")
	assert.Contains(t, out, "transaction finished")
	assert.NotContains(t, out, "level=ERROR")
}

func TestWithinTx_whenAnOutsideWaiterGivesUp_stillTimesOutTheTransactionsOwnWait(t *testing.T) {
	// Given a transactor that gives up after 100ms and a caller outside the transaction whose
	// read is cancelled while it waits
	db := newTestDB(t)
	logger, _ := capturedLogger()
	transactor := NewSQLTransactor(db, WithPoolHealth(logger, 20*time.Millisecond, 100*time.Millisecond))
	outsideCtx, cancelOutside := context.WithCancel(context.Background())
	defer cancelOutside()
	holding := make(chan struct{})
	outsideRead := make(chan error, 1)
	go func() {
		<-holding
		rows, queryErr := db.QueryContext(outsideCtx, `SELECT 1`)
		if queryErr == nil {
			defer func() { _ = rows.Close() }()
		}
		outsideRead <- queryErr
	}()

	// When the function also reads through the pool and the outside caller gives up meanwhile
	result := make(chan error, 1)
	go func() {
		result <- transactor.WithinTx(context.Background(), func(ctx context.Context) error {
			close(holding)
			time.Sleep(20 * time.Millisecond)
			time.AfterFunc(40*time.Millisecond, cancelOutside)
			rows, queryErr := db.QueryContext(ctx, `SELECT 1`)
			if queryErr != nil {
				return queryErr
			}
			defer func() { _ = rows.Close() }()
			return nil
		})
	}()

	// Then the outside read ends cancelled and the transaction's own wait still times out
	require.ErrorIs(t, <-outsideRead, context.Canceled)
	select {
	case err := <-result:
		require.ErrorIs(t, err, ErrConnectionWaitTimeout)
	case <-time.After(5 * time.Second):
		t.Fatal("the transaction's own wait was never timed out")
	}
}

func TestWithinTx_whenTheFunctionSwallowsTheTimeout_rollsBackWhatItWrote(t *testing.T) {
	// Given a table and a transactor that gives up after 100ms
	db := newTestDB(t)
	_, err := db.Exec(`CREATE TABLE guard_writes (id INTEGER)`)
	require.NoError(t, err)
	logger, _ := capturedLogger()
	transactor := NewSQLTransactor(db, WithPoolHealth(logger, 20*time.Millisecond, 100*time.Millisecond))

	// When the function writes through the transaction, then waits on the pool, ignores the
	// cancellation and reports success
	err = transactor.WithinTx(context.Background(), func(ctx context.Context) error {
		if _, execErr := execer(ctx, db).ExecContext(ctx, `INSERT INTO guard_writes (id) VALUES (1)`); execErr != nil {
			return execErr
		}
		rows, queryErr := db.QueryContext(ctx, `SELECT 1`)
		if queryErr == nil {
			defer func() { _ = rows.Close() }()
		}
		return nil
	})

	// Then the timeout is returned and the write is not committed
	require.ErrorIs(t, err, ErrConnectionWaitTimeout)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM guard_writes`).Scan(&count))
	assert.Equal(t, 0, count)
}

func TestPoolStats_reportsTheConnectionsInUse(t *testing.T) {
	// Given a pool with its only connection held by a transaction
	db := newTestDB(t)
	tx, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()

	// When reading the stats
	attrs := PoolStats(db)

	// Then they name the in-use and open counts
	assert.Equal(t, []any{
		"in_use", 1, "open", 1, "wait_count", int64(0), "wait_duration_ms", int64(0),
	}, attrs)
}

func TestOpen_logsTheStartAndTheEndOfTheInitialization(t *testing.T) {
	// Given a fresh database file and a logger
	logger, logged := capturedLogger()

	// When opening it
	db, err := Open(filepath.Join(t.TempDir(), "athena.db"), WithOpenLogger(logger))

	// Then both the start and the end are INFO events, the end with the migrations and duration
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	out := logged.String()
	assert.Contains(t, out, "opening database")
	assert.Contains(t, out, "database ready")
	assert.Contains(t, out, "migrations=")
	assert.Contains(t, out, "duration_ms=")
}

func TestOpen_whenTheDatabaseCannotBeOpened_logsAnError(t *testing.T) {
	// Given a path that is a directory, which SQLite cannot open as a database
	logger, logged := capturedLogger()

	// When opening it
	var db *sql.DB
	var err error
	db, err = Open(t.TempDir(), WithOpenLogger(logger))

	// Then it fails and the failure is an ERROR in the log
	require.Error(t, err)
	assert.Nil(t, db)
	assert.Contains(t, logged.String(), "level=ERROR")
	assert.Contains(t, logged.String(), "opening database failed")
}

func TestWithinTx_whenTheFunctionPanics_logsAPanicNotASuccess(t *testing.T) {
	// Given a transactor with a logger
	db := newTestDB(t)
	logger, logged := capturedLogger()
	transactor := NewSQLTransactor(db, WithPoolHealth(logger, 0, 0))

	// When the function panics
	assert.PanicsWithValue(t, "boom", func() {
		_ = transactor.WithinTx(context.Background(), func(context.Context) error { panic("boom") })
	})

	// Then the file says the transaction panicked and never that it finished
	assert.Contains(t, logged.String(), "transaction panicked")
	assert.NotContains(t, logged.String(), "transaction finished")
}

func TestWithinTx_whenTheFunctionReturnsAnError_logsARollbackNotAFailure(t *testing.T) {
	// Given a transactor with a logger
	db := newTestDB(t)
	logger, logged := capturedLogger()
	transactor := NewSQLTransactor(db, WithPoolHealth(logger, 0, 0))
	rejection := errors.New("validation failed")

	// When the function returns its own error
	err := transactor.WithinTx(context.Background(), func(context.Context) error { return rejection })

	// Then the error comes back unchanged and the storage module logs an INFO rollback, leaving the
	// level of the error to the caller
	require.ErrorIs(t, err, rejection)
	out := logged.String()
	assert.Contains(t, out, "transaction rolled back")
	assert.NotContains(t, out, "level=ERROR")
}

func TestNilLoggers_whenOpeningAndRunningATransaction_doNotPanic(t *testing.T) {
	// Given the options given nil loggers
	path := filepath.Join(t.TempDir(), "athena.db")

	// When opening the database and running a transaction through them
	openAndRun := func() {
		db, err := Open(path, WithOpenLogger(nil))
		require.NoError(t, err)
		defer func() { _ = db.Close() }()
		transactor := NewSQLTransactor(db, WithPoolHealth(nil, time.Second, time.Second))
		require.NoError(t, transactor.WithinTx(context.Background(), func(context.Context) error { return nil }))
	}

	// Then the defaults that discard the events are kept
	assert.NotPanics(t, openAndRun)
}
