package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	modernc "modernc.org/sqlite"
)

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
