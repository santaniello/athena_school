package backup

import "context"

// Info is a stored backup as listed to the user.
type Info struct {
	Name      string
	SizeBytes int64
	Manifest  Manifest
}

// Contents is what a backup holds: its manifest, the preferences and the
// path of a SQLite database file.
type Contents struct {
	Manifest Manifest
	Settings Settings
	DBPath   string
}

// Opened is a stored backup unpacked for reading. DBPath points at a
// temporary file that Close removes.
type Opened struct {
	Contents
	Close func() error
}

// Snapshotter writes a consistent copy of the live database to destPath.
// Implemented by internal/infrastructure/sqlite.
type Snapshotter interface {
	Snapshot(ctx context.Context, destPath string) error
}

// Restorer replaces the content of the live database with the one in the
// SQLite file at sourcePath, all or nothing. Implemented by
// internal/infrastructure/sqlite.
type Restorer interface {
	Restore(ctx context.Context, sourcePath string) error
}

// Archive stores backups under their names. Implemented by
// internal/infrastructure/backupfile.
type Archive interface {
	// Create stores a backup called name. It calls writeDatabase with the
	// path where the database snapshot must be written.
	Create(ctx context.Context, name string, manifest Manifest, settings Settings,
		writeDatabase func(ctx context.Context, destPath string) error) error
	// List returns the stored backups, newest first.
	List() ([]Info, error)
	// Open unpacks the backup called name; the caller must Close it.
	Open(name string) (*Opened, error)
	// Delete removes the backup called name.
	Delete(name string) error
}
