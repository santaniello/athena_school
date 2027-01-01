package backup_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/application/backup"
	backupmocks "github.com/santaniello/athena/internal/application/backup/mocks"
	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	backupdomainmocks "github.com/santaniello/athena/internal/domain/backup/mocks"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	configmocks "github.com/santaniello/athena/internal/domain/config/mocks"
	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
	llmmocks "github.com/santaniello/athena/internal/domain/llm/mocks"
)

const (
	appVersion    = "1.2.3"
	schemaVersion = 42
	extractedDB   = "/scratch/athena.db"
)

var fixedNow = time.Date(2026, 12, 15, 10, 20, 30, 0, time.UTC)

type fixture struct {
	archive     *backupdomainmocks.MockArchive
	snapshotter *backupdomainmocks.MockSnapshotter
	restorer    *backupdomainmocks.MockRestorer
	config      *configmocks.MockStore
	index       *backupmocks.MockIndexGuard
	rebuilder   *backupmocks.MockIndexRebuilder
	llm         *llmmocks.MockCallSuspender
	operations  *backupmocks.MockOperationSuspender
	settings    *backupmocks.MockSettingsApplier
	remote      *backupmocks.MockRemoteCopies
	logs        *bytes.Buffer
	service     *backup.Service
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		archive:     backupdomainmocks.NewMockArchive(t),
		snapshotter: backupdomainmocks.NewMockSnapshotter(t),
		restorer:    backupdomainmocks.NewMockRestorer(t),
		config:      configmocks.NewMockStore(t),
		index:       backupmocks.NewMockIndexGuard(t),
		rebuilder:   backupmocks.NewMockIndexRebuilder(t),
		llm:         llmmocks.NewMockCallSuspender(t),
		operations:  backupmocks.NewMockOperationSuspender(t),
		settings:    backupmocks.NewMockSettingsApplier(t),
		remote:      backupmocks.NewMockRemoteCopies(t),
		logs:        new(bytes.Buffer),
	}
	f.service = backup.NewService(backup.Ports{
		Archive: f.archive, Snapshotter: f.snapshotter, Restorer: f.restorer, Config: f.config,
		Index: f.index, Rebuilder: f.rebuilder, Operations: f.operations, LLM: f.llm, Settings: f.settings, Remote: f.remote,
	}, appVersion, schemaVersion,
		backup.WithClock(func() time.Time { return fixedNow }),
		backup.WithLogger(slog.New(slog.NewTextHandler(f.logs, nil))))
	return f
}

func hasDeadline() interface{} {
	return mock.MatchedBy(func(ctx context.Context) bool {
		_, ok := ctx.Deadline()
		return ok
	})
}

func isFunc() interface{} {
	return mock.MatchedBy(func(fn func(context.Context, string) error) bool { return fn != nil })
}

func storedConfig() domainconfig.Config {
	return domainconfig.Config{
		OpenRouterKey: "sk-or-secret",
		Models:        domainconfig.ModelSettings{Study: "model/study"},
		PassScore:     70,
		Logging:       domainconfig.Logging{Level: "debug"},
	}
}

func manifestOf(schema int) domainbackup.Manifest {
	return domainbackup.Manifest{FormatVersion: domainbackup.FormatVersion, AppVersion: "1.0.0", SchemaVersion: schema, CreatedAt: fixedNow}
}

func backedUpSettings() domainbackup.Settings {
	return domainbackup.Settings{
		Models:    domainconfig.ModelSettings{Quiz: "backup/quiz"},
		PassScore: 55,
		Logging:   domainconfig.Logging{Level: "info"},
	}
}

func TestCreate_snapshotsTheDatabaseAndStoresItWithTheSettingsAndNoKey(t *testing.T) {
	// Given a stored config holding a key and preferences
	f := newFixture(t)
	f.config.EXPECT().Load().Return(storedConfig(), nil).Once()
	f.archive.EXPECT().Create(
		context.Background(),
		"athena-backup-20261215-102030.zip",
		domainbackup.Manifest{FormatVersion: domainbackup.FormatVersion, AppVersion: appVersion, SchemaVersion: schemaVersion, CreatedAt: fixedNow},
		domainbackup.SettingsFromConfig(storedConfig()),
		isFunc(),
	).RunAndReturn(func(ctx context.Context, _ string, _ domainbackup.Manifest, _ domainbackup.Settings,
		writeDatabase func(context.Context, string) error) error {
		return writeDatabase(ctx, extractedDB)
	}).Once()
	f.snapshotter.EXPECT().Snapshot(context.Background(), extractedDB).Return(nil).Once()
	f.remote.EXPECT().UploadNew(context.Background(), "athena-backup-20261215-102030.zip").Return(nil).Once()

	// When creating a backup
	err := f.service.Create(context.Background())

	// Then it succeeds: the archive got the snapshot and settings without a key
	require.NoError(t, err)
}

func TestCreate_storesEmptySettingsWhenThereIsNoConfigFileYet(t *testing.T) {
	// Given no config file
	f := newFixture(t)
	f.config.EXPECT().Load().Return(domainconfig.Config{}, os.ErrNotExist).Once()
	f.archive.EXPECT().Create(context.Background(), "athena-backup-20261215-102030.zip",
		domainbackup.Manifest{FormatVersion: domainbackup.FormatVersion, AppVersion: appVersion, SchemaVersion: schemaVersion, CreatedAt: fixedNow},
		domainbackup.Settings{}, isFunc()).Return(nil).Once()
	f.remote.EXPECT().UploadNew(context.Background(), "athena-backup-20261215-102030.zip").Return(nil).Once()

	// When creating a backup
	err := f.service.Create(context.Background())

	// Then it still succeeds
	require.NoError(t, err)
}

func TestCreate_failsWithoutStoringWhenTheConfigCannotBeRead(t *testing.T) {
	// Given a config that cannot be read
	f := newFixture(t)
	f.config.EXPECT().Load().Return(domainconfig.Config{}, assert.AnError).Once()

	// When creating a backup
	err := f.service.Create(context.Background())

	// Then it fails and nothing is stored
	assert.ErrorIs(t, err, assert.AnError)
}

func TestCreate_propagatesTheArchiveError(t *testing.T) {
	// Given an archive that fails
	f := newFixture(t)
	f.config.EXPECT().Load().Return(storedConfig(), nil).Once()
	f.archive.EXPECT().Create(context.Background(), "athena-backup-20261215-102030.zip",
		domainbackup.Manifest{FormatVersion: domainbackup.FormatVersion, AppVersion: appVersion, SchemaVersion: schemaVersion, CreatedAt: fixedNow},
		domainbackup.SettingsFromConfig(storedConfig()), isFunc()).Return(assert.AnError).Once()

	// When creating a backup
	err := f.service.Create(context.Background())

	// Then the error is returned
	assert.ErrorIs(t, err, assert.AnError)
}

func TestList_returnsTheStoredBackups(t *testing.T) {
	// Given two stored backups
	f := newFixture(t)
	infos := []domainbackup.Info{{Name: "a.zip"}, {Name: "b.zip"}}
	f.archive.EXPECT().List().Return(infos, nil).Once()

	// When listing
	got, err := f.service.List()

	// Then they come back as they are
	require.NoError(t, err)
	assert.Equal(t, infos, got)
}

func TestList_propagatesTheArchiveError(t *testing.T) {
	// Given an archive that cannot list
	f := newFixture(t)
	f.archive.EXPECT().List().Return(nil, assert.AnError).Once()

	// When listing
	_, err := f.service.List()

	// Then the error is returned
	assert.ErrorIs(t, err, assert.AnError)
}

func TestDelete_removesTheNamedBackup(t *testing.T) {
	// Given a stored backup
	f := newFixture(t)
	f.archive.EXPECT().Delete("athena-backup-20261215-102030.zip").Return(nil).Once()

	// When deleting it
	err := f.service.Delete("athena-backup-20261215-102030.zip")

	// Then it succeeds
	require.NoError(t, err)
}

func TestDelete_propagatesTheArchiveError(t *testing.T) {
	// Given a missing backup
	f := newFixture(t)
	f.archive.EXPECT().Delete("x.zip").Return(domainbackup.ErrNotFound).Once()

	// When deleting it
	err := f.service.Delete("x.zip")

	// Then it is reported as not found
	assert.ErrorIs(t, err, domainbackup.ErrNotFound)
}

const restoreName = "athena-backup-20261201-080000.zip"

// expectOpen makes the archive hand out the backup, recording when it is closed.
func (f *fixture) expectOpen(events *[]string, manifest domainbackup.Manifest) {
	f.archive.EXPECT().Open(restoreName).Return(&domainbackup.Opened{
		Contents: domainbackup.Contents{Manifest: manifest, Settings: backedUpSettings(), DBPath: extractedDB},
		Close: func() error {
			*events = append(*events, "close backup")
			return nil
		},
	}, nil).Once()
}

func (f *fixture) expectSuspendOperations(events *[]string) {
	f.operations.EXPECT().SuspendOperations(hasDeadline()).RunAndReturn(func(context.Context) (func(), error) {
		*events = append(*events, "suspend operations")
		return func() { *events = append(*events, "resume operations") }, nil
	}).Once()
}

func (f *fixture) expectSuspend(events *[]string) {
	f.expectSuspendOperations(events)
	f.llm.EXPECT().SuspendCalls(hasDeadline()).RunAndReturn(func(context.Context) (func(), error) {
		*events = append(*events, "suspend llm")
		return func() { *events = append(*events, "resume llm") }, nil
	}).Once()
}

func (f *fixture) expectReserve(events *[]string) {
	f.index.EXPECT().AwaitMutation(hasDeadline()).RunAndReturn(func(context.Context) error {
		*events = append(*events, "reserve index")
		return nil
	}).Once()
	f.index.EXPECT().EndMutation().Run(func() { *events = append(*events, "release index") }).Once()
}

func (f *fixture) expectSafetyBackup(events *[]string, result error) {
	f.config.EXPECT().Load().RunAndReturn(func() (domainconfig.Config, error) {
		*events = append(*events, "read config for safety backup")
		return storedConfig(), nil
	}).Once()
	f.archive.EXPECT().Create(context.Background(), "athena-backup-20261215-102030-pre-restore.zip",
		domainbackup.Manifest{FormatVersion: domainbackup.FormatVersion, AppVersion: appVersion, SchemaVersion: schemaVersion, CreatedAt: fixedNow},
		domainbackup.SettingsFromConfig(storedConfig()), isFunc()).
		RunAndReturn(func(context.Context, string, domainbackup.Manifest, domainbackup.Settings, func(context.Context, string) error) error {
			*events = append(*events, "safety backup")
			return result
		}).Once()
}

func TestRestore_replacesTheContentKeepsTheKeyAndReloadsEverything(t *testing.T) {
	// Given a restorable backup and a config with a key
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion-1))
	f.expectSuspend(&events)
	f.expectReserve(&events)
	f.expectSafetyBackup(&events, nil)
	f.restorer.EXPECT().Restore(context.Background(), extractedDB).RunAndReturn(func(context.Context, string) error {
		events = append(events, "restore database")
		return nil
	}).Once()
	f.config.EXPECT().Load().RunAndReturn(func() (domainconfig.Config, error) {
		events = append(events, "read config")
		return storedConfig(), nil
	}).Once()
	f.config.EXPECT().Save(domainconfig.Config{
		OpenRouterKey: "sk-or-secret",
		Models:        domainconfig.ModelSettings{Quiz: "backup/quiz"},
		PassScore:     55,
		Logging:       domainconfig.Logging{Level: "info"},
	}).RunAndReturn(func(domainconfig.Config) error {
		events = append(events, "save config")
		return nil
	}).Once()
	f.settings.EXPECT().ApplyStored().RunAndReturn(func() error {
		events = append(events, "apply settings")
		return nil
	}).Once()
	f.rebuilder.EXPECT().Rebuild(context.Background()).RunAndReturn(func(context.Context) domainknowledge.IndexStatus {
		events = append(events, "reload index")
		return domainknowledge.IndexStatus{State: domainknowledge.IndexStateReady}
	}).Once()

	// When restoring it
	err := f.service.Restore(context.Background(), restoreName)

	// Then every step ran in order: a safety backup before the replacement,
	// and the index reload after the reservation is released
	require.NoError(t, err)
	assert.Equal(t, []string{
		"suspend operations", "suspend llm", "reserve index", "read config for safety backup", "safety backup", "restore database",
		"read config", "save config", "apply settings", "release index", "reload index", "resume llm", "resume operations", "close backup",
	}, events)
}

func TestRestore_savesOnlyTheBackedUpSettingsWhenThereIsNoConfigFile(t *testing.T) {
	// Given a restorable backup and no config file at all
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.expectSuspend(&events)
	f.expectReserve(&events)
	f.expectSafetyBackup(&events, nil)
	f.restorer.EXPECT().Restore(context.Background(), extractedDB).Return(nil).Once()
	f.config.EXPECT().Load().Return(domainconfig.Config{}, os.ErrNotExist).Once()
	f.config.EXPECT().Save(backedUpSettings().ApplyTo(domainconfig.Config{})).Return(nil).Once()
	f.settings.EXPECT().ApplyStored().Return(nil).Once()
	f.rebuilder.EXPECT().Rebuild(context.Background()).Return(domainknowledge.IndexStatus{State: domainknowledge.IndexStateReady}).Once()

	// When restoring it
	err := f.service.Restore(context.Background(), restoreName)

	// Then the preferences are saved with an empty key
	require.NoError(t, err)
}

func TestRestore_refusesABackupFromANewerSchemaBeforeTouchingAnything(t *testing.T) {
	// Given a backup made by a newer app
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion+1))

	// When restoring it
	err := f.service.Restore(context.Background(), restoreName)

	// Then it is refused, and the extracted copy is still cleaned up
	require.ErrorIs(t, err, domainbackup.ErrIncompatible)
	assert.Equal(t, []string{"close backup"}, events)
}

func TestRestore_failsWhenTheBackupCannotBeOpened(t *testing.T) {
	// Given a backup that does not exist
	f := newFixture(t)
	f.archive.EXPECT().Open(restoreName).Return(nil, domainbackup.ErrNotFound).Once()

	// When restoring it
	err := f.service.Restore(context.Background(), restoreName)

	// Then it is not found
	assert.ErrorIs(t, err, domainbackup.ErrNotFound)
}

func TestRestore_failsWhenTheRunningAICallsCannotBeStopped(t *testing.T) {
	// Given AI calls that do not stop in time
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.expectSuspendOperations(&events)
	f.llm.EXPECT().SuspendCalls(hasDeadline()).Return(nil, assert.AnError).Once()

	// When restoring
	err := f.service.Restore(context.Background(), restoreName)

	// Then nothing was replaced
	assert.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []string{"suspend operations", "resume operations", "close backup"}, events)
}

func TestRestore_failsWhenTheRunningOperationsDoNotEnd(t *testing.T) {
	// Given operations that do not end in time
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.operations.EXPECT().SuspendOperations(hasDeadline()).Return(nil, assert.AnError).Once()

	// When restoring
	err := f.service.Restore(context.Background(), restoreName)

	// Then nothing was replaced
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []string{"close backup"}, events)
}

func TestRestore_failsWhenARunningImportDoesNotLeaveTheIndex(t *testing.T) {
	// Given an import that keeps the index reserved
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.expectSuspend(&events)
	f.index.EXPECT().AwaitMutation(hasDeadline()).Return(context.DeadlineExceeded).Once()

	// When restoring
	err := f.service.Restore(context.Background(), restoreName)

	// Then nothing was replaced and the AI calls run again
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, []string{"suspend operations", "suspend llm", "resume llm", "resume operations", "close backup"}, events)
}

func TestRestore_doesNotReplaceAnythingWhenTheSafetyBackupFails(t *testing.T) {
	// Given a safety backup that cannot be written
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.expectSuspend(&events)
	f.expectReserve(&events)
	f.expectSafetyBackup(&events, assert.AnError)

	// When restoring
	err := f.service.Restore(context.Background(), restoreName)

	// Then the current data is untouched, the index is released and the calls resume
	assert.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []string{
		"suspend operations", "suspend llm", "reserve index", "read config for safety backup", "safety backup", "release index", "resume llm", "resume operations", "close backup",
	}, events)
}

func TestRestore_leavesTheSettingsAndTheIndexAloneWhenTheDatabaseRestoreFails(t *testing.T) {
	// Given a database restore that fails (and so rolled back)
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.expectSuspend(&events)
	f.expectReserve(&events)
	f.expectSafetyBackup(&events, nil)
	f.restorer.EXPECT().Restore(context.Background(), extractedDB).Return(assert.AnError).Once()

	// When restoring
	err := f.service.Restore(context.Background(), restoreName)

	// Then the error is returned and neither the config nor the index were touched
	assert.ErrorIs(t, err, assert.AnError)
}

func TestRestore_reportsThatTheContentWasRestoredWhenTheSettingsCannotBeSaved(t *testing.T) {
	// Given a restore whose database step works but whose config cannot be saved
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.expectSuspend(&events)
	f.expectReserve(&events)
	f.expectSafetyBackup(&events, nil)
	f.restorer.EXPECT().Restore(context.Background(), extractedDB).Return(nil).Once()
	f.config.EXPECT().Load().Return(storedConfig(), nil).Once()
	f.config.EXPECT().Save(backedUpSettings().ApplyTo(storedConfig())).Return(assert.AnError).Once()
	f.rebuilder.EXPECT().Rebuild(context.Background()).Return(domainknowledge.IndexStatus{State: domainknowledge.IndexStateReady}).Once()

	// When restoring
	err := f.service.Restore(context.Background(), restoreName)

	// Then the caller learns the content is restored, and the index was still reloaded
	require.ErrorIs(t, err, backup.ErrSettingsNotRestored)
	assert.ErrorIs(t, err, assert.AnError)
}

func TestRestore_reportsThatTheContentWasRestoredWhenTheConfigCannotBeRead(t *testing.T) {
	// Given a restore whose config cannot be read afterwards
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.expectSuspend(&events)
	f.expectReserve(&events)
	f.expectSafetyBackup(&events, nil)
	f.restorer.EXPECT().Restore(context.Background(), extractedDB).Return(nil).Once()
	f.config.EXPECT().Load().Return(domainconfig.Config{}, assert.AnError).Once()
	f.rebuilder.EXPECT().Rebuild(context.Background()).Return(domainknowledge.IndexStatus{State: domainknowledge.IndexStateReady}).Once()

	// When restoring
	err := f.service.Restore(context.Background(), restoreName)

	// Then the key is never overwritten blindly: the settings step fails instead
	require.ErrorIs(t, err, backup.ErrSettingsNotRestored)
}

func TestRestore_succeedsAndLogsWhenThePreferencesCannotBeAppliedOrTheIndexFailsToReload(t *testing.T) {
	// Given a restore whose late steps fail without affecting the data
	f := newFixture(t)
	var events []string
	f.expectOpen(&events, manifestOf(schemaVersion))
	f.expectSuspend(&events)
	f.expectReserve(&events)
	f.expectSafetyBackup(&events, nil)
	f.restorer.EXPECT().Restore(context.Background(), extractedDB).Return(nil).Once()
	f.config.EXPECT().Load().Return(storedConfig(), nil).Once()
	f.config.EXPECT().Save(backedUpSettings().ApplyTo(storedConfig())).Return(nil).Once()
	f.settings.EXPECT().ApplyStored().Return(errors.New("apply failed")).Once()
	f.rebuilder.EXPECT().Rebuild(context.Background()).
		Return(domainknowledge.IndexStatus{State: domainknowledge.IndexStateFailed, LastError: "boom"}).Once()

	// When restoring
	err := f.service.Restore(context.Background(), restoreName)

	// Then it still succeeds, with a WARN for each failed step
	require.NoError(t, err)
	assert.Contains(t, f.logs.String(), "applying the restored preferences failed")
	assert.Contains(t, f.logs.String(), "rebuilding the knowledge index failed")
}

func TestRestore_logsTheIndexReloadOnlyWhenItFailed(t *testing.T) {
	tests := []struct {
		name   string
		status domainknowledge.IndexStatus
		logged bool
	}{
		{"ready", domainknowledge.IndexStatus{State: domainknowledge.IndexStateReady}, false},
		{"ready with warnings", domainknowledge.IndexStatus{State: domainknowledge.IndexStateReadyWithWarnings}, false},
		{"failed without a message", domainknowledge.IndexStatus{State: domainknowledge.IndexStateFailed}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given a restore whose index reload ends in this status
			f := newFixture(t)
			var events []string
			f.expectOpen(&events, manifestOf(schemaVersion))
			f.expectSuspend(&events)
			f.expectReserve(&events)
			f.expectSafetyBackup(&events, nil)
			f.restorer.EXPECT().Restore(context.Background(), extractedDB).Return(nil).Once()
			f.config.EXPECT().Load().Return(storedConfig(), nil).Once()
			f.config.EXPECT().Save(backedUpSettings().ApplyTo(storedConfig())).Return(nil).Once()
			f.settings.EXPECT().ApplyStored().Return(nil).Once()
			f.rebuilder.EXPECT().Rebuild(context.Background()).Return(tt.status).Once()

			// When restoring
			err := f.service.Restore(context.Background(), restoreName)

			// Then it succeeds and only a failed reload is logged
			require.NoError(t, err)
			assert.Equal(t, tt.logged, bytes.Contains(f.logs.Bytes(), []byte("rebuilding the knowledge index failed")))
		})
	}
}

func TestRestore_logsWhenTheExtractedCopyCannotBeRemoved(t *testing.T) {
	// Given a backup whose extracted copy cannot be removed
	f := newFixture(t)
	f.archive.EXPECT().Open(restoreName).Return(&domainbackup.Opened{
		Contents: domainbackup.Contents{Manifest: manifestOf(schemaVersion + 1)},
		Close:    func() error { return assert.AnError },
	}, nil).Once()

	// When restoring (refused for its schema)
	err := f.service.Restore(context.Background(), restoreName)

	// Then the refusal is returned and the cleanup failure is logged
	require.ErrorIs(t, err, domainbackup.ErrIncompatible)
	assert.Contains(t, f.logs.String(), "removing the extracted backup failed")
}

func TestCreate_keepsTheLocalBackupWhenTheUploadFails(t *testing.T) {
	// Given a backup that is stored but cannot be uploaded
	f := newFixture(t)
	f.config.EXPECT().Load().Return(domainconfig.Config{}, nil).Once()
	f.archive.EXPECT().Create(context.Background(), "athena-backup-20261215-102030.zip",
		domainbackup.Manifest{FormatVersion: domainbackup.FormatVersion, AppVersion: appVersion, SchemaVersion: schemaVersion, CreatedAt: fixedNow},
		domainbackup.Settings{}, isFunc()).Return(nil).Once()
	f.remote.EXPECT().UploadNew(context.Background(), "athena-backup-20261215-102030.zip").Return(domainbackup.ErrRemoteQuota).Once()

	// When creating a backup
	err := f.service.Create(context.Background())

	// Then the error says that only the upload failed, and why; the mock
	// archive proves the local backup was not deleted
	require.ErrorIs(t, err, backup.ErrNotUploaded)
	assert.ErrorIs(t, err, domainbackup.ErrRemoteQuota)
}

func TestRestoreRemote_restoresTheDownloadLikeALocalBackup(t *testing.T) {
	// Given a backup in the remote folder
	f := newFixture(t)
	var events []string
	f.remote.EXPECT().Download(context.Background(), restoreName, io.Discard).RunAndReturn(func(context.Context, string, io.Writer) error {
		events = append(events, "download")
		return nil
	}).Once()
	f.archive.EXPECT().OpenFrom(context.Background(), isDownload()).RunAndReturn(
		func(ctx context.Context, download func(context.Context, io.Writer) error) (*domainbackup.Opened, error) {
			require.NoError(t, download(ctx, io.Discard))
			return &domainbackup.Opened{
				Contents: domainbackup.Contents{Manifest: manifestOf(schemaVersion), Settings: backedUpSettings(), DBPath: extractedDB},
				Close:    func() error { events = append(events, "close backup"); return nil },
			}, nil
		}).Once()
	f.expectSuspend(&events)
	f.expectReserve(&events)
	f.expectSafetyBackup(&events, nil)
	f.restorer.EXPECT().Restore(context.Background(), extractedDB).Return(nil).Once()
	f.config.EXPECT().Load().Return(storedConfig(), nil).Once()
	f.config.EXPECT().Save(backedUpSettings().ApplyTo(storedConfig())).Return(nil).Once()
	f.settings.EXPECT().ApplyStored().Return(nil).Once()
	f.rebuilder.EXPECT().Rebuild(context.Background()).Return(domainknowledge.IndexStatus{State: domainknowledge.IndexStateReady}).Once()

	// When restoring it
	err := f.service.RestoreRemote(context.Background(), restoreName)

	// Then the download ended before anything was suspended, and the safety
	// backup was not uploaded
	require.NoError(t, err)
	assert.Equal(t, []string{
		"download", "suspend operations", "suspend llm", "reserve index", "read config for safety backup", "safety backup",
		"release index", "resume llm", "resume operations", "close backup",
	}, events)
}

func TestRestoreRemote_changesNothingWhenTheDownloadFails(t *testing.T) {
	// Given a download that fails
	f := newFixture(t)
	f.archive.EXPECT().OpenFrom(context.Background(), isDownload()).Return(nil, domainbackup.ErrRemoteCorrupt).Once()

	// When restoring, then it fails; no other port may be called
	err := f.service.RestoreRemote(context.Background(), restoreName)
	assert.ErrorIs(t, err, domainbackup.ErrRemoteCorrupt)
}

func isDownload() interface{} {
	return mock.MatchedBy(func(fn func(context.Context, io.Writer) error) bool { return fn != nil })
}
