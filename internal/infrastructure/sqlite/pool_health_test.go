package sqlite

import (
	"bytes"
	"context"
	"database/sql"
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
