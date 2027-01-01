package backup_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/santaniello/athena/internal/domain/backup"
)

func TestRemoteCredentials_Validate(t *testing.T) {
	for name, tc := range map[string]struct {
		clientID string
		want     error
	}{
		"a desktop client":           {"123-abc.apps.googleusercontent.com", nil},
		"empty":                      {"", backup.ErrInvalidClientID},
		"another domain":             {"123-abc.example.com", backup.ErrInvalidClientID},
		"text before the client":     {"x 123-abc.apps.googleusercontent.com", backup.ErrInvalidClientID},
		"text after the client":      {"123-abc.apps.googleusercontent.com.evil", backup.ErrInvalidClientID},
		"dots that are not the host": {"123-abcxapps.googleusercontent.com", backup.ErrInvalidClientID},
	} {
		t.Run(name, func(t *testing.T) {
			// Given credentials with that client ID, when validating them
			err := backup.RemoteCredentials{ClientID: tc.clientID}.Validate()

			// Then only a Google client ID passes
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestNormalizeFolderName(t *testing.T) {
	longest := strings.Repeat("ã", 100)
	for name, tc := range map[string]struct {
		in   string
		want string
		err  error
	}{
		"kept":              {"Athena Backups", "Athena Backups", nil},
		"trimmed":           {"  Backups ", "Backups", nil},
		"longest":           {longest, longest, nil},
		"empty":             {"   ", "", backup.ErrInvalidFolderName},
		"too long":          {longest + "a", "", backup.ErrInvalidFolderName},
		"a path":            {"a/b", "", backup.ErrInvalidFolderName},
		"control character": {"a\nb", "", backup.ErrInvalidFolderName},
		"invalid text":      {"a\xff", "", backup.ErrInvalidFolderName},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a typed folder name, when normalizing it
			got, err := backup.NormalizeFolderName(tc.in)

			// Then it is trimmed, or refused
			assert.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}
