package configfile

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/domain/config"
)

func TestStore_SaveThenLoad_roundTrips(t *testing.T) {
	// Given a store pointing at a config file and a config to persist
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)
	original := config.Config{OpenRouterKey: "sk-or-abc123"}

	// When saving it and loading it back
	require.NoError(t, store.Save(original))
	loaded, err := store.Load()

	// Then the loaded config matches what was saved
	require.NoError(t, err)
	assert.Equal(t, original, loaded)
}

func TestStore_Load_ignoresTheRemovedExtractionLimitKey(t *testing.T) {
	// Given a config file written before the extraction limit was removed
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("openrouter_key: sk-or-legacy\nmax_knowledge_extraction_items: 12\n"), 0o600))
	store := NewStore(path)

	// When loading it
	loaded, err := store.Load()

	// Then it still loads and keeps the key it does understand
	require.NoError(t, err)
	assert.Equal(t, config.Config{OpenRouterKey: "sk-or-legacy"}, loaded)
}

func TestStore_Save_writesOpenRouterKeyAsYAML(t *testing.T) {
	// Given a store pointing at a config file
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)

	// When saving a config
	require.NoError(t, store.Save(config.Config{OpenRouterKey: "sk-or-abc123"}))

	// Then the file on disk uses the documented openrouter_key YAML field
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.Contains(t, string(data), "openrouter_key: sk-or-abc123")
}

func TestStore_Save_dropsTheRemovedExtractionLimitKeyFromAnOldFile(t *testing.T) {
	// Given a config file that still carries the removed extraction limit
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("openrouter_key: sk-or-old\nmax_knowledge_extraction_items: 12\n"), 0o600))
	store := NewStore(path)
	loaded, err := store.Load()
	require.NoError(t, err)

	// When saving the loaded config back
	require.NoError(t, store.Save(loaded))

	// Then the removed key no longer appears in the file
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "max_knowledge_extraction_items")
	assert.Contains(t, string(data), "openrouter_key: sk-or-old")
}

func TestStore_Save_writesFileWithOwnerOnlyPermissions(t *testing.T) {
	// Given a store pointing at a config file
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)

	// When saving a config
	require.NoError(t, store.Save(config.Config{OpenRouterKey: "sk-or-abc123"}))

	// Then the file is written with owner-only permissions
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestStore_Save_createsMissingParentDirectory(t *testing.T) {
	// Given a store whose target directory does not exist yet
	path := filepath.Join(t.TempDir(), "nested", "config.yaml")
	store := NewStore(path)

	// When saving a config
	err := store.Save(config.Config{OpenRouterKey: "sk-or-abc123"})

	// Then it succeeds and the file exists
	require.NoError(t, err)
	_, statErr := os.Stat(path)
	assert.NoError(t, statErr)
}

func TestStore_Load_returnsErrorWhenNoConfigExists(t *testing.T) {
	// Given a store pointing at a config file that was never saved
	store := NewStore(filepath.Join(t.TempDir(), "config.yaml"))

	// When loading it
	_, err := store.Load()

	// Then it returns an error instead of a zero-value config
	assert.Error(t, err)
}

func fullModelSettings() config.ModelSettings {
	return config.ModelSettings{
		Study:               "anthropic/claude-sonnet-4.5",
		ConversationSummary: "openai/gpt-4o-mini",
		QueryEnrichment:     "openai/gpt-4o-mini",
		NoteFormatting:      "anthropic/claude-sonnet-4.5",
		ArchitectureLab:     "anthropic/claude-opus-4.5",
		Quiz:                "openai/gpt-5",
		MindMap:             "openai/gpt-4o-mini",
		Embedding:           "openai/text-embedding-3-small",
	}
}

func TestStore_SaveThenLoad_roundTripsTheModelsSection(t *testing.T) {
	// Given a config carrying a key and every model setting
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)
	original := config.Config{OpenRouterKey: "sk-or-abc123", Models: fullModelSettings()}

	// When saving it and loading it back
	require.NoError(t, store.Save(original))
	loaded, err := store.Load()

	// Then nothing is lost
	require.NoError(t, err)
	assert.Equal(t, original, loaded)
}

func TestStore_Save_writesTheDocumentedModelsKeys(t *testing.T) {
	// Given a store and a config with every model setting
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)

	// When saving it
	require.NoError(t, store.Save(config.Config{OpenRouterKey: "sk-or-abc123", Models: fullModelSettings()}))

	// Then the file uses the documented models section and keys
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	text := string(data)
	assert.Contains(t, text, "models:")
	assert.Contains(t, text, "  study: anthropic/claude-sonnet-4.5")
	assert.Contains(t, text, "  conversation_summary: openai/gpt-4o-mini")
	assert.Contains(t, text, "  query_enrichment: openai/gpt-4o-mini")
	assert.Contains(t, text, "  note_formatting: anthropic/claude-sonnet-4.5")
	assert.Contains(t, text, "  architecture_lab: anthropic/claude-opus-4.5")
	assert.Contains(t, text, "  quiz: openai/gpt-5")
	assert.Contains(t, text, "  mind_map: openai/gpt-4o-mini")
	assert.Contains(t, text, "  embedding: openai/text-embedding-3-small")
	assert.Contains(t, text, "openrouter_key: sk-or-abc123")
}

func TestStore_Save_omitsEmptyModelSettings(t *testing.T) {
	// Given a config with only one model setting
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)

	// When saving it
	require.NoError(t, store.Save(config.Config{OpenRouterKey: "k", Models: config.ModelSettings{Study: "a/b"}}))

	// Then the unset keys are not written, so absent still means the default
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.Contains(t, string(data), "study: a/b")
	assert.NotContains(t, string(data), "embedding")
	assert.NotContains(t, string(data), "note_formatting")
}

func TestStore_Save_writesNoModelsSectionWhenNothingIsSet(t *testing.T) {
	// Given a config with a key and no model settings
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)

	// When saving it
	require.NoError(t, store.Save(config.Config{OpenRouterKey: "k"}))

	// Then the file stays exactly as before this feature
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "models")
}

func TestStore_Load_legacyFileWithOnlyTheKeyHasNoModelSettings(t *testing.T) {
	// Given a config file written before models existed
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("openrouter_key: sk-or-legacy\n"), 0o600))

	// When loading it
	loaded, err := NewStore(path).Load()

	// Then every model setting is empty, meaning the defaults
	require.NoError(t, err)
	assert.Equal(t, config.Config{OpenRouterKey: "sk-or-legacy"}, loaded)
	assert.Equal(t, config.ModelSettings{}, loaded.Models)
}

func TestStore_SaveThenLoad_roundTripsThePassScore(t *testing.T) {
	// Given a config with a chosen minimum passing score
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)
	original := config.Config{OpenRouterKey: "k", PassScore: 65}

	// When saving it and loading it back
	require.NoError(t, store.Save(original))
	loaded, err := store.Load()

	// Then the score survives, under its documented key
	require.NoError(t, err)
	assert.Equal(t, original, loaded)
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.Contains(t, string(data), "pass_score: 65")
}

func TestStore_Save_omitsAnUnsetPassScore(t *testing.T) {
	// Given a config without a minimum passing score
	path := filepath.Join(t.TempDir(), "config.yaml")

	// When saving it
	require.NoError(t, NewStore(path).Save(config.Config{OpenRouterKey: "k"}))

	// Then no pass_score key is written, so "nothing stored" stays distinguishable
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "pass_score")
}

func TestStore_LoggingSection_roundTripsAndIsOmittedWhenEmpty(t *testing.T) {
	// Given a config with a logging section
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)
	original := config.Config{OpenRouterKey: "k", Logging: config.Logging{
		Level: "DEBUG", RetentionDays: 3, MaxTotalSizeMB: 50, MaxFileSizeMB: 10,
		SlowOperationSeconds: 40, DBWaitWarnSeconds: 6, DBWaitTimeoutSeconds: 31,
	}}

	// When saving and loading it back
	require.NoError(t, store.Save(original))
	loaded, err := store.Load()

	// Then the section round-trips with snake_case keys
	require.NoError(t, err)
	assert.Equal(t, original, loaded)
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.Contains(t, string(data), "retention_days: 3")
	assert.Contains(t, string(data), "db_wait_timeout_seconds: 31")

	// And an empty section is not written
	require.NoError(t, store.Save(config.Config{OpenRouterKey: "k"}))
	data, err = os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "logging")
}

func TestStore_Load_readsPartialUserEditedLoggingSection(t *testing.T) {
	// Given a hand-edited file with a partial logging section
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("openrouter_key: k\nlogging:\n  level: DEBUG\n  retention_days: 2\n"), 0o600))

	// When loading it
	loaded, err := NewStore(path).Load()

	// Then the given keys are read and the rest stay zero
	require.NoError(t, err)
	assert.Equal(t, config.Logging{Level: "DEBUG", RetentionDays: 2}, loaded.Logging)
}

func TestStore_Load_wrongTypeInLoggingDefaultsOnlyThatKey(t *testing.T) {
	// Given a hand-edited file with a typo in one logging value
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "openrouter_key: sk-test\npass_score: 70\nlogging:\n  level: DEBUG\n  retention_days: 7d\n  max_file_size_mb: big\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	store := NewStore(path)

	// When loading it
	loaded, err := store.Load()

	// Then the rest of the config is kept and only the bad keys are reported
	require.NoError(t, err)
	assert.Equal(t, "sk-test", loaded.OpenRouterKey)
	assert.Equal(t, 70, loaded.PassScore)
	assert.Equal(t, config.Logging{
		Level: "DEBUG", InvalidKeys: []string{"max_file_size_mb", "retention_days"},
	}, loaded.Logging)
}

func TestStore_Load_loggingSectionThatIsNotAMappingIsReported(t *testing.T) {
	// Given a logging section written as a scalar
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("openrouter_key: sk-test\nlogging: verbose\n"), 0o600))
	store := NewStore(path)

	// When loading it
	loaded, err := store.Load()

	// Then the key survives and the whole section is reported
	require.NoError(t, err)
	assert.Equal(t, "sk-test", loaded.OpenRouterKey)
	assert.Equal(t, []string{"(section)"}, loaded.Logging.InvalidKeys)
}

func TestStore_Load_emptyLoggingSectionIsNotAnError(t *testing.T) {
	// Given a logging key with no value
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("openrouter_key: sk-test\nlogging:\n"), 0o600))
	store := NewStore(path)

	// When loading it
	loaded, err := store.Load()

	// Then the section is simply empty
	require.NoError(t, err)
	assert.Equal(t, config.Logging{}, loaded.Logging)
}

// readOnlyTemp makes writeFileAtomic's temporary file refuse writes for the
// rest of the test.
func readOnlyTemp(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { createTemp = os.CreateTemp })
	createTemp = func(dir, pattern string) (*os.File, error) {
		file, err := os.CreateTemp(dir, pattern)
		if err != nil {
			return nil, err
		}
		if err := file.Close(); err != nil {
			return nil, err
		}
		return os.Open(file.Name())
	}
}

func TestStore_Save_keepsThePreviousFileAndNoTemporaryFileWhenTheWriteFails(t *testing.T) {
	// Given a saved config, and a write that will fail half-way
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	store := NewStore(path)
	previous := config.Config{OpenRouterKey: "sk-or-old", PassScore: 70}
	require.NoError(t, store.Save(previous))
	readOnlyTemp(t)

	// When saving a new config
	err := store.Save(config.Config{})

	// Then the save fails, the previous file is intact and the temporary
	// file is gone
	require.Error(t, err)
	loaded, loadErr := store.Load()
	require.NoError(t, loadErr)
	assert.Equal(t, previous, loaded)
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	require.Len(t, entries, 1)
	assert.Equal(t, "config.yaml", entries[0].Name())
}

func TestStore_Save_leavesNoTemporaryFileBehindWhenTheRenameFails(t *testing.T) {
	// Given a config path whose target cannot be replaced, because it is a
	// directory with something in it
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.MkdirAll(filepath.Join(path, "child"), 0o700))
	store := NewStore(path)

	// When saving, and then saving successfully elsewhere in the same directory
	err := store.Save(config.Config{OpenRouterKey: "k"})
	require.Error(t, err)
	require.NoError(t, NewStore(filepath.Join(dir, "other.yaml")).Save(config.Config{OpenRouterKey: "k"}))

	// Then only the two targets are left: no temporary file
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	assert.ElementsMatch(t, []string{"config.yaml", "other.yaml"}, names)
}

func TestStore_roundTripsTheGoogleDriveSection(t *testing.T) {
	// Given a config connected to Google Drive
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := NewStore(path)
	want := config.GoogleDrive{Connected: true, Enabled: true, FolderName: "Athena Backups", FolderID: "folder-1"}

	// When saving and loading it
	require.NoError(t, store.Save(config.Config{OpenRouterKey: "k", GoogleDrive: want}))
	got, err := store.Load()

	// Then the section comes back as it was
	require.NoError(t, err)
	assert.Equal(t, want, got.GoogleDrive)
}

func TestStore_omitsTheGoogleDriveSectionWhenItIsNotUsed(t *testing.T) {
	// Given a config without Google Drive
	path := filepath.Join(t.TempDir(), "config.yaml")

	// When saving it
	require.NoError(t, NewStore(path).Save(config.Config{OpenRouterKey: "k"}))

	// Then the file has no such section
	data, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "google_drive")
}
