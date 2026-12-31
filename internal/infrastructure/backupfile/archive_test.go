package backupfile

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/domain/backup"
	"github.com/santaniello/athena/internal/domain/config"
)

const testName = "athena-backup-20261215-102030.zip"

func testManifest(createdAt time.Time) backup.Manifest {
	return backup.Manifest{FormatVersion: backup.FormatVersion, AppVersion: "1.2.3", SchemaVersion: 42, CreatedAt: createdAt}
}

func testSettings() backup.Settings {
	return backup.Settings{
		Models:    config.ModelSettings{Study: "model/study"},
		PassScore: 70,
		Logging:   config.Logging{Level: "debug", RetentionDays: 7},
	}
}

func writeDatabaseWith(content string) func(context.Context, string) error {
	return func(_ context.Context, destPath string) error {
		return os.WriteFile(destPath, []byte(content), 0o600)
	}
}

func newTestArchive(t *testing.T) (*Archive, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "backups")
	return NewArchive(dir), dir
}

func createTestBackup(t *testing.T, archive *Archive, name string, createdAt time.Time, database string) {
	t.Helper()
	require.NoError(t, archive.Create(context.Background(), name, testManifest(createdAt), testSettings(), writeDatabaseWith(database)))
}

func zipEntryNames(t *testing.T, path string) []string {
	t.Helper()
	reader, err := zip.OpenReader(path)
	require.NoError(t, err)
	defer func() { assert.NoError(t, reader.Close()) }()
	var names []string
	for _, file := range reader.File {
		names = append(names, file.Name)
	}
	sort.Strings(names)
	return names
}

func TestCreate_storesTheManifestTheSettingsAndTheDatabaseWithOwnerOnlyPermissions(t *testing.T) {
	// Given an archive whose directory does not exist yet
	archive, dir := newTestArchive(t)

	// When creating a backup
	createTestBackup(t, archive, testName, time.Now(), "database-bytes")

	// Then the zip holds exactly the three entries, owner-only, in an owner-only directory
	path := filepath.Join(dir, testName)
	assert.Equal(t, []string{"athena.db", "manifest.json", "settings.json"}, zipEntryNames(t, path))
	fileInfo, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())
	dirInfo, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
}

func TestCreate_neverWritesAnOpenRouterKeyField(t *testing.T) {
	// Given a backup created from settings
	archive, dir := newTestArchive(t)
	createTestBackup(t, archive, testName, time.Now(), "db")

	// When reading the settings entry back
	reader, err := zip.OpenReader(filepath.Join(dir, testName))
	require.NoError(t, err)
	defer func() { assert.NoError(t, reader.Close()) }()
	var settingsJSON string
	for _, file := range reader.File {
		if file.Name != "settings.json" {
			continue
		}
		entry, openErr := file.Open()
		require.NoError(t, openErr)
		buf := new(strings.Builder)
		_, copyErr := copyLimited(buf, entry, maxJSONBytes)
		require.NoError(t, copyErr)
		require.NoError(t, entry.Close())
		settingsJSON = buf.String()
	}

	// Then it has no key field at all
	assert.NotEmpty(t, settingsJSON)
	assert.NotContains(t, strings.ToLower(settingsJSON), "key")
	assert.NotContains(t, strings.ToLower(settingsJSON), "openrouter")
}

func TestCreate_leavesNothingBehindBesidesTheBackup(t *testing.T) {
	// Given an archive
	archive, dir := newTestArchive(t)

	// When creating a backup
	createTestBackup(t, archive, testName, time.Now(), "db")

	// Then the directory holds only the zip (no staging leftovers)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, testName, entries[0].Name())
}

func TestCreate_leavesNothingWhenTheDatabaseCannotBeWritten(t *testing.T) {
	// Given a database writer that fails
	archive, dir := newTestArchive(t)
	failure := errors.New("snapshot failed")

	// When creating a backup
	err := archive.Create(context.Background(), testName, testManifest(time.Now()), testSettings(),
		func(context.Context, string) error { return failure })

	// Then the error comes back and the directory is empty
	require.ErrorIs(t, err, failure)
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	assert.Empty(t, entries)
}

func TestCreate_rejectsANameThatIsNotOneTheAppGenerates(t *testing.T) {
	// Given an archive
	archive, dir := newTestArchive(t)

	// When creating a backup whose name climbs out of the directory
	err := archive.Create(context.Background(), "../escape.zip", testManifest(time.Now()), testSettings(), writeDatabaseWith("db"))

	// Then it is refused and nothing is written
	require.ErrorIs(t, err, backup.ErrInvalid)
	_, statErr := os.Stat(filepath.Join(filepath.Dir(dir), "escape.zip"))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestOpen_returnsTheStoredContentsAndCloseRemovesTheExtractedDatabase(t *testing.T) {
	// Given a stored backup
	archive, dir := newTestArchive(t)
	createdAt := time.Date(2026, 12, 15, 10, 20, 30, 0, time.UTC)
	createTestBackup(t, archive, testName, createdAt, "database-bytes")

	// When opening it
	opened, err := archive.Open(testName)

	// Then the manifest, settings and database are all there
	require.NoError(t, err)
	assert.Equal(t, testManifest(createdAt), opened.Manifest)
	assert.Equal(t, testSettings(), opened.Settings)
	content, readErr := os.ReadFile(opened.DBPath)
	require.NoError(t, readErr)
	assert.Equal(t, "database-bytes", string(content))
	assert.Equal(t, dir, filepath.Dir(filepath.Dir(opened.DBPath)), "extracted inside the backups directory")

	// And closing removes the extracted copy and leaves the backup
	require.NoError(t, opened.Close())
	_, statErr := os.Stat(opened.DBPath)
	assert.ErrorIs(t, statErr, os.ErrNotExist)
	entries, dirErr := os.ReadDir(dir)
	require.NoError(t, dirErr)
	assert.Len(t, entries, 1)
}

func TestOpen_reportsAMissingBackupAsNotFound(t *testing.T) {
	// Given an archive without that backup
	archive, _ := newTestArchive(t)

	// When opening it
	_, err := archive.Open(testName)

	// Then it is not found
	assert.ErrorIs(t, err, backup.ErrNotFound)
}

func TestOpen_refusesANameOutsideTheBackupsDirectory(t *testing.T) {
	// Given a backup-looking file beside the backups directory
	archive, dir := newTestArchive(t)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	createTestBackup(t, archive, testName, time.Now(), "db")
	require.NoError(t, os.Rename(filepath.Join(dir, testName), filepath.Join(filepath.Dir(dir), testName)))

	// When opening it through a traversal name
	_, err := archive.Open("../" + testName)

	// Then it is not found
	assert.ErrorIs(t, err, backup.ErrNotFound)
}

func writeRawZip(t *testing.T, dir, name string, entries map[string]string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o700))
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	defer func() { assert.NoError(t, root.Close()) }()
	file, err := root.Create(name)
	require.NoError(t, err)
	writer := zip.NewWriter(file)
	for entryName, content := range entries {
		entry, createErr := writer.Create(entryName)
		require.NoError(t, createErr)
		_, writeErr := entry.Write([]byte(content))
		require.NoError(t, writeErr)
	}
	require.NoError(t, writer.Close())
	require.NoError(t, file.Close())
}

const validManifestJSON = `{"formatVersion":1,"appVersion":"1","schemaVersion":3,"createdAt":"2026-12-15T10:20:30Z"}`

func TestOpen_rejectsFilesThatAreNotAValidBackup(t *testing.T) {
	tests := []struct {
		name    string
		content map[string]string
		notZip  bool
	}{
		{name: "not a zip", notZip: true},
		{name: "no database", content: map[string]string{"manifest.json": validManifestJSON, "settings.json": "{}"}},
		{name: "no manifest", content: map[string]string{"athena.db": "x", "settings.json": "{}"}},
		{name: "no settings", content: map[string]string{"athena.db": "x", "manifest.json": validManifestJSON}},
		{name: "manifest is not json", content: map[string]string{"athena.db": "x", "manifest.json": "nope", "settings.json": "{}"}},
		{name: "settings are not json", content: map[string]string{"athena.db": "x", "manifest.json": validManifestJSON, "settings.json": "nope"}},
		{name: "database over the size cap", content: map[string]string{"athena.db": "0123456789", "manifest.json": validManifestJSON, "settings.json": "{}"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given a stored file with that content
			archive, dir := newTestArchive(t)
			archive.maxDatabaseBytes = 5
			if tt.notZip {
				require.NoError(t, os.MkdirAll(dir, 0o700))
				require.NoError(t, os.WriteFile(filepath.Join(dir, testName), []byte("plain text"), 0o600))
			} else {
				writeRawZip(t, dir, testName, tt.content)
			}

			// When opening it
			_, err := archive.Open(testName)

			// Then it is invalid, and nothing is left extracted
			assert.ErrorIs(t, err, backup.ErrInvalid)
			entries, readErr := os.ReadDir(dir)
			require.NoError(t, readErr)
			assert.Len(t, entries, 1)
		})
	}
}

func TestList_returnsTheBackupsNewestFirstAndSkipsWhatIsNotABackup(t *testing.T) {
	// Given two backups, a stray file and a corrupt zip with a backup name
	archive, dir := newTestArchive(t)
	older := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	createTestBackup(t, archive, "athena-backup-20261201-080000.zip", older, "older")
	createTestBackup(t, archive, "athena-backup-20261210-080000.zip", newer, "newer-database")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "athena-backup-20261205-080000.zip"), []byte("corrupt"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "athena-backup-20261206-080000.zip"), 0o700))

	// When listing
	infos, err := archive.List()

	// Then only the two real backups come, newest first, with their sizes
	require.NoError(t, err)
	require.Len(t, infos, 2)
	assert.Equal(t, "athena-backup-20261210-080000.zip", infos[0].Name)
	assert.Equal(t, newer, infos[0].Manifest.CreatedAt)
	assert.Equal(t, "athena-backup-20261201-080000.zip", infos[1].Name)
	stat, statErr := os.Stat(filepath.Join(dir, infos[0].Name))
	require.NoError(t, statErr)
	assert.Equal(t, stat.Size(), infos[0].SizeBytes)
}

func TestList_isEmptyWhenTheDirectoryDoesNotExistYet(t *testing.T) {
	// Given an archive that never created its directory
	archive, _ := newTestArchive(t)

	// When listing
	infos, err := archive.List()

	// Then there is nothing and no error
	require.NoError(t, err)
	assert.Empty(t, infos)
}

func TestDelete_removesTheBackup(t *testing.T) {
	// Given a stored backup
	archive, dir := newTestArchive(t)
	createTestBackup(t, archive, testName, time.Now(), "db")

	// When deleting it
	err := archive.Delete(testName)

	// Then the file is gone
	require.NoError(t, err)
	_, statErr := os.Stat(filepath.Join(dir, testName))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestDelete_reportsAMissingOrOutOfBoundsBackupAsNotFound(t *testing.T) {
	// Given an archive with one backup and a victim file outside it
	archive, dir := newTestArchive(t)
	createTestBackup(t, archive, testName, time.Now(), "db")
	victim := filepath.Join(filepath.Dir(dir), "victim.zip")
	require.NoError(t, os.WriteFile(victim, []byte("keep"), 0o600))

	// When deleting a missing name and a traversal name
	missing := archive.Delete("athena-backup-20200101-000000.zip")
	traversal := archive.Delete("../victim.zip")

	// Then both are not found and the victim survives
	assert.ErrorIs(t, missing, backup.ErrNotFound)
	assert.ErrorIs(t, traversal, backup.ErrNotFound)
	_, statErr := os.Stat(victim)
	assert.NoError(t, statErr)
}

func TestCreate_leavesNothingWhenTheSnapshotWasNotWritten(t *testing.T) {
	// Given a database writer that reports success without writing a file
	archive, dir := newTestArchive(t)

	// When creating a backup
	err := archive.Create(context.Background(), testName, testManifest(time.Now()), testSettings(),
		func(context.Context, string) error { return nil })

	// Then it fails and no partial zip or staging directory remains
	require.Error(t, err)
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	assert.Empty(t, entries)
}

func TestCreate_doesNotReplaceABackupWithTheSameName(t *testing.T) {
	// Given a stored backup
	archive, dir := newTestArchive(t)
	createTestBackup(t, archive, testName, time.Now(), "first")

	// When creating another one with the same name
	err := archive.Create(context.Background(), testName, testManifest(time.Now()), testSettings(), writeDatabaseWith("second"))

	// Then it is refused, the first backup is intact and nothing is left over
	require.ErrorIs(t, err, backup.ErrExists)
	opened, openErr := archive.Open(testName)
	require.NoError(t, openErr)
	defer func() { assert.NoError(t, opened.Close()) }()
	content, readErr := os.ReadFile(opened.DBPath)
	require.NoError(t, readErr)
	assert.Equal(t, "first", string(content))
	entries, dirErr := os.ReadDir(dir)
	require.NoError(t, dirErr)
	assert.Len(t, entries, 2, "the backup and the extraction directory of Open")
}

func TestCreate_refusesADatabaseTooLargeToBeOpenedLater(t *testing.T) {
	tests := []struct {
		name     string
		database string
		wantErr  bool
	}{
		{name: "exactly the limit", database: "01234", wantErr: false},
		{name: "one byte over the limit", database: "012345", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given an archive that opens databases of up to 5 bytes
			archive, dir := newTestArchive(t)
			archive.maxDatabaseBytes = 5

			// When creating a backup with that database
			err := archive.Create(context.Background(), testName, testManifest(time.Now()), testSettings(), writeDatabaseWith(tt.database))

			// Then only a database that Open would accept is stored
			entries, readErr := os.ReadDir(dir)
			require.NoError(t, readErr)
			if tt.wantErr {
				require.Error(t, err)
				assert.Empty(t, entries)
				return
			}
			require.NoError(t, err)
			assert.Len(t, entries, 1)
		})
	}
}

func TestRead_returnsTheBackupFileAsItIsStored(t *testing.T) {
	// Given a stored backup
	archive, dir := newTestArchive(t)
	createdAt := time.Date(2026, 12, 15, 10, 20, 30, 0, time.UTC)
	createTestBackup(t, archive, testName, createdAt, "database-bytes")
	want, err := fs.ReadFile(os.DirFS(dir), testName)
	require.NoError(t, err)

	// When reading it
	stored, err := archive.Read(testName)
	require.NoError(t, err)
	got, err := io.ReadAll(stored.Content)
	require.NoError(t, err)
	require.NoError(t, stored.Content.Close())

	// Then its bytes and its description come back
	assert.Equal(t, want, got)
	assert.Equal(t, backup.Info{Name: testName, SizeBytes: int64(len(want)), Manifest: testManifest(createdAt)}, stored.Info)
}

func TestRead_refusesWhatIsNotAStoredBackup(t *testing.T) {
	// Given no directory, then one with a file that is not a zip
	archive, dir := newTestArchive(t)
	_, missingDir := archive.Read(testName)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	_, missing := archive.Read(testName)
	_, outside := archive.Read("../" + testName)
	require.NoError(t, os.WriteFile(filepath.Join(dir, testName), []byte("nope"), 0o600))
	_, invalid := archive.Read(testName)

	// Then each is refused
	assert.ErrorIs(t, missingDir, backup.ErrNotFound)
	assert.ErrorIs(t, missing, backup.ErrNotFound)
	assert.ErrorIs(t, outside, backup.ErrNotFound)
	assert.ErrorIs(t, invalid, backup.ErrInvalid)
}

func TestOpenFrom_unpacksADownloadAndCloseRemovesEverything(t *testing.T) {
	// Given a backup that is somewhere else, and an archive without a directory
	source, sourceDir := newTestArchive(t)
	createTestBackup(t, source, testName, time.Now(), "database-bytes")
	content, err := fs.ReadFile(os.DirFS(sourceDir), testName)
	require.NoError(t, err)
	archive, dir := newTestArchive(t)

	// When opening the download
	opened, err := archive.OpenFrom(context.Background(), func(_ context.Context, dst io.Writer) error {
		_, err := dst.Write(content)
		return err
	})
	require.NoError(t, err)

	// Then its content is readable, and it never becomes a stored backup
	database, err := os.ReadFile(opened.DBPath)
	require.NoError(t, err)
	assert.Equal(t, "database-bytes", string(database))
	assert.Equal(t, testSettings(), opened.Settings)
	infos, err := archive.List()
	require.NoError(t, err)
	assert.Empty(t, infos)
	// and nothing is left once closed
	require.NoError(t, opened.Close())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestOpenFrom_leavesNothingWhenItFails(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		err     error
		want    error
	}{
		"the download fails": {"partial", assert.AnError, assert.AnError},
		"it is not a backup": {"not a zip", nil, backup.ErrInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a download that goes wrong
			archive, dir := newTestArchive(t)

			// When opening it
			_, err := archive.OpenFrom(context.Background(), func(_ context.Context, dst io.Writer) error {
				_, writeErr := io.WriteString(dst, tc.content)
				assert.NoError(t, writeErr)
				return tc.err
			})

			// Then the error is returned and no temporary file stays
			require.ErrorIs(t, err, tc.want)
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
}
