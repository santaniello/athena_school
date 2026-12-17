package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"

	modernc "modernc.org/sqlite"

	"github.com/santaniello/athena/internal/domain/backup"
)

// coreTables are tables every Athena database has had since its first
// migrations. A file without all of them is not an Athena backup, and
// restoring it would wipe the live content for nothing.
var coreTables = []string{"usage", "sessions", "messages", "folders"}

// SchemaVersion is the number of migrations the app applies. A backup stores
// it so a restore can tell a backup of a newer app from an older one.
func SchemaVersion() int {
	return len(migrations)
}

// Snapshotter is the SQLite-backed implementation of backup.Snapshotter.
type Snapshotter struct {
	db *sql.DB
}

// NewSnapshotter creates a Snapshotter backed by db.
func NewSnapshotter(db *sql.DB) *Snapshotter {
	return &Snapshotter{db: db}
}

// Snapshot writes a consistent copy of the database to destPath with
// VACUUM INTO. The pool has one connection, so no write can land halfway
// through the copy. destPath must not exist yet.
func (s *Snapshotter) Snapshot(ctx context.Context, destPath string) error {
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, destPath); err != nil {
		return fmt.Errorf("sqlite: snapshotting the database: %w", err)
	}
	// The driver creates the file with the default mode, which depends on the
	// umask; files under ~/.athena must be owner-only.
	if err := os.Chmod(destPath, 0o600); err != nil {
		return fmt.Errorf("sqlite: restricting the snapshot permissions: %w", err)
	}
	return nil
}

// Restorer is the SQLite-backed implementation of backup.Restorer.
type Restorer struct {
	db *sql.DB
}

// NewRestorer creates a Restorer backed by db.
func NewRestorer(db *sql.DB) *Restorer {
	return &Restorer{db: db}
}

// restoreConn is what the driver's connection offers to restore a database
// from a file.
type restoreConn interface {
	NewRestore(sourcePath string) (*modernc.Backup, error)
}

// Restore replaces the whole live database with the SQLite file at
// sourcePath. The driver's restore copies the pages in a single write
// transaction on the live connection, so a failure leaves the live data as
// it was. The file is first opened with Open, which applies the migrations
// it lacks (a backup of an older app) and checks its foreign keys, so it
// must be a scratch copy the caller can discard.
func (r *Restorer) Restore(ctx context.Context, sourcePath string) error {
	if err := checkAthenaDatabase(ctx, sourcePath); err != nil {
		return err
	}
	migrated, err := Open(sourcePath)
	if err != nil {
		return fmt.Errorf("sqlite: opening the backup database: %w", err)
	}
	if err := migrated.Close(); err != nil {
		return fmt.Errorf("sqlite: closing the migrated backup database: %w", err)
	}

	conn, err := r.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("sqlite: taking a connection to restore: %w", err)
	}
	defer func() { _ = conn.Close() }()

	err = conn.Raw(func(driverConn any) error {
		restorer, ok := driverConn.(restoreConn)
		if !ok {
			return errors.New("the database driver cannot restore a database")
		}
		return copyAllPages(restorer, sourcePath)
	})
	if err != nil {
		return fmt.Errorf("sqlite: restoring the database: %w", err)
	}
	return nil
}

func copyAllPages(restorer restoreConn, sourcePath string) (err error) {
	backup, err := restorer.NewRestore(sourcePath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, backup.Finish()) }()
	_, err = backup.Step(-1)
	return err
}

// checkAthenaDatabase opens the file read-only, so nothing is migrated or
// written, and makes sure it holds the core Athena tables. Anything else
// fails with backup.ErrInvalid.
func checkAthenaDatabase(ctx context.Context, sourcePath string) (err error) {
	dsn := (&url.URL{Scheme: "file", Opaque: (&url.URL{Path: sourcePath}).EscapedPath(), RawQuery: "mode=ro"}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("sqlite: opening the backup database to check it: %w", err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return fmt.Errorf("%w: the database cannot be read: %v", backup.ErrInvalid, err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	found := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("sqlite: reading the backup tables: %w", err)
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%w: the database cannot be read: %v", backup.ErrInvalid, err)
	}
	for _, table := range coreTables {
		if !found[table] {
			return fmt.Errorf("%w: the database has no %s table", backup.ErrInvalid, table)
		}
	}
	return nil
}
