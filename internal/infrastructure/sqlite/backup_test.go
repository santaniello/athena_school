package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/domain/backup"
)

func openBackupTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "athena.db")
	db, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db, path
}

func rowsIn(t *testing.T, db *sql.DB, tableAndFilter string) int {
	t.Helper()
	return countRows(t, db, `SELECT COUNT(*) FROM `+tableAndFilter)
}

func TestSchemaVersion_countsTheMigrations(t *testing.T) {
	// Given the migrations the app applies on every Open
	// When asking for the schema version
	version := SchemaVersion()

	// Then it is their number
	assert.Equal(t, len(migrations), version)
	assert.Positive(t, version)
}

func TestSnapshot_writesAConsistentCopyOfTheDatabase(t *testing.T) {
	// Given a database with a session and a usage row
	db, _ := openBackupTestDB(t)
	_, err := db.Exec(`
		INSERT INTO folders (id, name, created_at) VALUES ('f1', 'F', CURRENT_TIMESTAMP);
		INSERT INTO sessions (id, topic, mode, folder_id, started_at) VALUES ('s1', 'Go', 'socratic', 'f1', CURRENT_TIMESTAMP);
		INSERT INTO usage (id, session_id, model, input_tokens, output_tokens, cost, created_at) VALUES ('u1', 's1', 'm', 1, 2, 0.5, CURRENT_TIMESTAMP);`)
	require.NoError(t, err)
	dest := filepath.Join(t.TempDir(), "snapshot.db")

	// When snapshotting it
	err = NewSnapshotter(db).Snapshot(context.Background(), dest)

	// Then the copy is a database holding the same rows
	require.NoError(t, err)
	copyDB, err := Open(dest)
	require.NoError(t, err)
	defer func() { assert.NoError(t, copyDB.Close()) }()
	assert.Equal(t, 1, rowsIn(t, copyDB, "sessions"))
	assert.Equal(t, 1, rowsIn(t, copyDB, "usage"))
}

func TestSnapshot_makesTheCopyReadableByTheOwnerOnly(t *testing.T) {
	// Given a database and the usual umask
	db, _ := openBackupTestDB(t)
	dest := filepath.Join(t.TempDir(), "snapshot.db")

	// When snapshotting it
	require.NoError(t, NewSnapshotter(db).Snapshot(context.Background(), dest))

	// Then the copy is 0600
	info, err := os.Stat(dest)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestSnapshot_failsWhenTheDestinationAlreadyExists(t *testing.T) {
	// Given a destination file that already exists
	db, _ := openBackupTestDB(t)
	dest := filepath.Join(t.TempDir(), "snapshot.db")
	require.NoError(t, os.WriteFile(dest, []byte("taken"), 0o600))

	// When snapshotting into it
	err := NewSnapshotter(db).Snapshot(context.Background(), dest)

	// Then it fails and does not overwrite the file
	require.Error(t, err)
	root, rootErr := os.OpenRoot(filepath.Dir(dest))
	require.NoError(t, rootErr)
	defer func() { assert.NoError(t, root.Close()) }()
	content, readErr := root.ReadFile(filepath.Base(dest))
	require.NoError(t, readErr)
	assert.Equal(t, "taken", string(content))
}

func seedBackupSource(t *testing.T, path string) {
	t.Helper()
	source, err := Open(path)
	require.NoError(t, err)
	_, err = source.Exec(`
		INSERT INTO folders (id, name, created_at) VALUES ('f-backup', 'From backup', CURRENT_TIMESTAMP);
		INSERT INTO sessions (id, topic, mode, folder_id, started_at) VALUES ('s-backup', 'Backup topic', 'socratic', 'f-backup', CURRENT_TIMESTAMP);
		INSERT INTO messages (id, session_id, role, content, created_at) VALUES ('m-backup', 's-backup', 'user', 'hi', CURRENT_TIMESTAMP);
		INSERT INTO usage (id, session_id, model, input_tokens, output_tokens, cost, created_at) VALUES ('u-backup', 's-backup', 'm', 1, 2, 0.5, CURRENT_TIMESTAMP);`)
	require.NoError(t, err)
	require.NoError(t, source.Close())
}

func seedLiveContent(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.Exec(`
		INSERT INTO folders (id, name, created_at) VALUES ('f-live', 'Live', CURRENT_TIMESTAMP);
		INSERT INTO sessions (id, topic, mode, folder_id, started_at) VALUES ('s-live', 'Live topic', 'socratic', 'f-live', CURRENT_TIMESTAMP);
		INSERT INTO messages (id, session_id, role, content, created_at) VALUES ('m-live', 's-live', 'user', 'hello', CURRENT_TIMESTAMP);
		INSERT INTO usage (id, session_id, model, input_tokens, output_tokens, cost, created_at) VALUES ('u-live', 's-live', 'm', 1, 2, 0.5, CURRENT_TIMESTAMP);`)
	require.NoError(t, err)
}

func TestRestore_replacesTheLiveContentWithTheBackupContent(t *testing.T) {
	// Given a live database with its own content and a backup file with another
	db, _ := openBackupTestDB(t)
	seedLiveContent(t, db)
	source := filepath.Join(t.TempDir(), "backup.db")
	seedBackupSource(t, source)

	// When restoring the backup
	err := NewRestorer(db).Restore(context.Background(), source)

	// Then only the backup content is left, linked as it was
	require.NoError(t, err)
	var topic, usageSession string
	require.NoError(t, db.QueryRow(`SELECT topic FROM sessions`).Scan(&topic))
	require.NoError(t, db.QueryRow(`SELECT session_id FROM usage`).Scan(&usageSession))
	assert.Equal(t, "Backup topic", topic)
	assert.Equal(t, "s-backup", usageSession)
	assert.Equal(t, 1, rowsIn(t, db, "sessions"))
	assert.Equal(t, 1, rowsIn(t, db, "messages"))
	assert.Equal(t, 1, rowsIn(t, db, "usage"))
	assert.Equal(t, 1, rowsIn(t, db, "folders WHERE id = 'f-backup'"))
	assert.Equal(t, 0, rowsIn(t, db, "folders WHERE id = 'f-live'"))
}

func TestRestore_acceptsABackupMissingATableOfALaterMigration(t *testing.T) {
	// Given a backup made before a table existed and live data in that table
	db, _ := openBackupTestDB(t)
	_, err := db.Exec(`INSERT INTO study_plans (id, year, created_at) VALUES ('p-live', 2026, 'now')`)
	require.NoError(t, err)
	source := filepath.Join(t.TempDir(), "backup.db")
	seedBackupSource(t, source)
	sourceDB, err := sql.Open("sqlite", source)
	require.NoError(t, err)
	for _, drop := range []string{
		`DROP TABLE study_plan_materials`, `DROP TABLE study_plan_subtopics`,
		`DROP TABLE study_plan_topics`, `DROP TABLE study_plans`,
	} {
		_, err = sourceDB.Exec(drop)
		require.NoError(t, err)
	}
	require.NoError(t, sourceDB.Close())

	// When restoring it
	err = NewRestorer(db).Restore(context.Background(), source)

	// Then the table is migrated into the backup first and ends up empty
	require.NoError(t, err)
	assert.Equal(t, 0, rowsIn(t, db, "study_plans"))
	assert.Equal(t, 1, rowsIn(t, db, "sessions"))
}

func TestRestore_leavesTheLiveContentUntouchedWhenTheFileIsNotADatabase(t *testing.T) {
	// Given live content and a source that is not a SQLite database
	db, _ := openBackupTestDB(t)
	seedLiveContent(t, db)
	source := filepath.Join(t.TempDir(), "backup.db")
	require.NoError(t, os.WriteFile(source, []byte("this is not a database, just text padding to be long enough"), 0o600))

	// When restoring it
	err := NewRestorer(db).Restore(context.Background(), source)

	// Then it fails as an invalid backup and the live content is as it was
	require.ErrorIs(t, err, backup.ErrInvalid)
	assert.Equal(t, 1, rowsIn(t, db, "sessions WHERE id = 's-live'"))
	assert.Equal(t, 1, rowsIn(t, db, "messages"))
}

func TestRestore_refusesADatabaseThatIsNotAnAthenaBackup(t *testing.T) {
	// Given live content and sources that are valid SQLite files without the
	// Athena tables: a zero-byte file and a database of some other app
	other := filepath.Join(t.TempDir(), "other.db")
	otherDB, err := sql.Open("sqlite", other)
	require.NoError(t, err)
	_, err = otherDB.Exec(`CREATE TABLE notes (id TEXT PRIMARY KEY)`)
	require.NoError(t, err)
	require.NoError(t, otherDB.Close())
	empty := filepath.Join(t.TempDir(), "empty.db")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))

	for name, source := range map[string]string{"zero-byte file": empty, "other app database": other} {
		t.Run(name, func(t *testing.T) {
			db, _ := openBackupTestDB(t)
			seedLiveContent(t, db)

			// When restoring it
			err := NewRestorer(db).Restore(context.Background(), source)

			// Then it is refused as invalid and the live content is untouched
			require.ErrorIs(t, err, backup.ErrInvalid)
			assert.Equal(t, 1, rowsIn(t, db, "sessions WHERE id = 's-live'"))
			assert.Equal(t, 1, rowsIn(t, db, "usage"))
		})
	}
}

func TestRestore_leavesTheSourceUnmigratedWhenItIsRefused(t *testing.T) {
	// Given a SQLite file without the Athena tables
	db, _ := openBackupTestDB(t)
	source := filepath.Join(t.TempDir(), "other.db")
	otherDB, err := sql.Open("sqlite", source)
	require.NoError(t, err)
	_, err = otherDB.Exec(`CREATE TABLE notes (id TEXT PRIMARY KEY)`)
	require.NoError(t, err)
	require.NoError(t, otherDB.Close())

	// When restoring it
	require.ErrorIs(t, NewRestorer(db).Restore(context.Background(), source), backup.ErrInvalid)

	// Then the check did not run the migrations on it
	check, err := sql.Open("sqlite", source)
	require.NoError(t, err)
	defer func() { assert.NoError(t, check.Close()) }()
	assert.Equal(t, 0, countRows(t, check, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'sessions'`))
}

func TestRestore_rollsBackWhenTheBackupBreaksAForeignKey(t *testing.T) {
	// Given live content and a backup holding a message of a missing session
	db, _ := openBackupTestDB(t)
	seedLiveContent(t, db)
	source := filepath.Join(t.TempDir(), "backup.db")
	seedBackupSource(t, source)
	sourceDB, err := sql.Open("sqlite", source)
	require.NoError(t, err)
	_, err = sourceDB.Exec(`INSERT INTO messages (id, session_id, role, content, created_at) VALUES ('orphan', 'missing', 'user', 'x', CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	require.NoError(t, sourceDB.Close())

	// When restoring it
	err = NewRestorer(db).Restore(context.Background(), source)

	// Then the whole restore is rolled back
	require.Error(t, err)
	assert.Equal(t, 1, rowsIn(t, db, "sessions WHERE id = 's-live'"))
	assert.Equal(t, 0, rowsIn(t, db, "sessions WHERE id = 's-backup'"))
	assert.Equal(t, 1, rowsIn(t, db, "messages WHERE id = 'm-live'"))
}

func TestRestore_leavesTheDatabaseUsableAfterwards(t *testing.T) {
	// Given a restored database
	db, _ := openBackupTestDB(t)
	source := filepath.Join(t.TempDir(), "backup.db")
	seedBackupSource(t, source)
	require.NoError(t, NewRestorer(db).Restore(context.Background(), source))

	// When writing again and restoring a second time
	_, err := db.Exec(`INSERT INTO folders (id, name, created_at) VALUES ('after', 'After', CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	second := filepath.Join(t.TempDir(), "backup2.db")
	seedBackupSource(t, second)
	err = NewRestorer(db).Restore(context.Background(), second)

	// Then the second backup replaced it and the connection still works
	require.NoError(t, err)
	assert.Equal(t, 0, rowsIn(t, db, "folders WHERE id = 'after'"))
	_, err = db.Exec(`INSERT INTO folders (id, name, created_at) VALUES ('again', 'Again', CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
}
