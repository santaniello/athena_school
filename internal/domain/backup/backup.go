// Package backup holds the rules and ports of the local backup: what a
// backup file is called, whether a backup can be restored by this version of
// the app, and the ports that snapshot, store and restore the data. A backup
// never carries the onboarding profile or the OpenRouter key. See
// specs/phases/phase-01-desktop-mvp/17-backup.md.
package backup

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// FormatVersion is the layout version of the backup file this app writes.
const FormatVersion = 1

var (
	// ErrNotFound means no backup has the requested name.
	ErrNotFound = errors.New("backup not found")
	// ErrExists means a backup with that name is already stored. Names have a
	// one-second resolution, so a second backup in the same second collides.
	ErrExists = errors.New("a backup with this name already exists")
	// ErrIncompatible means the backup comes from a newer app (or a newer
	// file layout) than this one understands.
	ErrIncompatible = errors.New("backup was made by a newer version of Athena")
	// ErrInvalid means the file is not a readable Athena backup.
	ErrInvalid = errors.New("backup file is invalid")
)

const (
	nameLayout       = "20060102-150405"
	nameTemplate     = "athena-backup-%s%s.zip"
	preRestoreSuffix = "-pre-restore"
)

var namePattern = regexp.MustCompile(`^athena-backup-\d{8}-\d{6}(-pre-restore)?\.zip$`)

// NewName builds the file name of a backup made at the given moment. The
// time is written in UTC so names sort the same wherever the app runs.
func NewName(at time.Time, preRestore bool) string {
	suffix := ""
	if preRestore {
		suffix = preRestoreSuffix
	}
	return fmt.Sprintf(nameTemplate, at.UTC().Format(nameLayout), suffix)
}

// ValidName reports whether name is one this app generates. It is the guard
// that keeps a backup name from pointing outside the backups directory.
func ValidName(name string) bool {
	return namePattern.MatchString(name)
}

// Manifest describes a backup file.
type Manifest struct {
	FormatVersion int
	AppVersion    string
	// SchemaVersion is the number of database migrations the snapshot had
	// applied.
	SchemaVersion int
	CreatedAt     time.Time
}

// CheckRestorable says whether this app, whose database is at
// currentSchemaVersion, can restore the backup. An older schema is fine (it is
// migrated on restore); a newer one is not.
func (m Manifest) CheckRestorable(currentSchemaVersion int) error {
	if m.FormatVersion <= 0 || m.SchemaVersion <= 0 {
		return fmt.Errorf("%w: manifest is incomplete", ErrInvalid)
	}
	if m.FormatVersion > FormatVersion || m.SchemaVersion > currentSchemaVersion {
		return ErrIncompatible
	}
	return nil
}
