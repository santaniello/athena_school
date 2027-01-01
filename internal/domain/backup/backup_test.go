package backup

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewName_formatsTheTimestampInUTC(t *testing.T) {
	// Given a moment in a zone ahead of UTC
	zone := time.FixedZone("ahead", 3*60*60)
	at := time.Date(2026, 12, 15, 1, 2, 3, 0, zone)

	// When naming a backup
	name := NewName(at, false)

	// Then the name carries the UTC date and time
	assert.Equal(t, "athena-backup-20261214-220203.zip", name)
}

func TestNewName_marksThePreRestoreBackup(t *testing.T) {
	// Given a moment
	at := time.Date(2026, 12, 15, 10, 20, 30, 0, time.UTC)

	// When naming the automatic backup taken before a restore
	name := NewName(at, true)

	// Then the name says so
	assert.Equal(t, "athena-backup-20261215-102030-pre-restore.zip", name)
}

func TestValidName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		valid bool
	}{
		{"regular backup", "athena-backup-20261215-102030.zip", true},
		{"pre-restore backup", "athena-backup-20261215-102030-pre-restore.zip", true},
		{"empty", "", false},
		{"parent directory", "../athena-backup-20261215-102030.zip", false},
		{"nested path", "sub/athena-backup-20261215-102030.zip", false},
		{"absolute path", "/etc/passwd", false},
		{"backslash path", `..\athena-backup-20261215-102030.zip`, false},
		{"wrong extension", "athena-backup-20261215-102030.db", false},
		{"short timestamp", "athena-backup-2026121-102030.zip", false},
		{"trailing text", "athena-backup-20261215-102030.zip.bak", false},
		{"leading text", "x-athena-backup-20261215-102030.zip", false},
		{"unknown suffix", "athena-backup-20261215-102030-other.zip", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given a candidate backup name
			// When validating it
			valid := ValidName(tt.input)

			// Then only names this app generates are accepted
			assert.Equal(t, tt.valid, valid)
		})
	}
}

func TestManifestCheckRestorable(t *testing.T) {
	tests := []struct {
		name     string
		manifest Manifest
		current  int
		wantErr  error
	}{
		{"same schema", Manifest{FormatVersion: FormatVersion, SchemaVersion: 10}, 10, nil},
		{"older schema", Manifest{FormatVersion: FormatVersion, SchemaVersion: 9}, 10, nil},
		{"newer schema", Manifest{FormatVersion: FormatVersion, SchemaVersion: 11}, 10, ErrIncompatible},
		{"unknown format", Manifest{FormatVersion: FormatVersion + 1, SchemaVersion: 10}, 10, ErrIncompatible},
		{"missing format", Manifest{SchemaVersion: 10}, 10, ErrInvalid},
		{"missing schema", Manifest{FormatVersion: FormatVersion}, 10, ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given a manifest read from a backup and the app's schema version
			// When checking whether it can be restored
			err := tt.manifest.CheckRestorable(tt.current)

			// Then only a readable manifest of a schema the app knows passes
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
