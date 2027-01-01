package desktop

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applicationbackup "github.com/santaniello/athena/internal/application/backup"
	"github.com/santaniello/athena/internal/application/opgate"
	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	domainexercise "github.com/santaniello/athena/internal/domain/exercise"
)

// fakeBackupUseCases records the calls of the backup bindings.
type fakeBackupUseCases struct {
	infos          []domainbackup.Info
	err            error
	created        int
	deleted        string
	restored       string
	restoredRemote string
	restoreCtx     context.Context
}

func (f *fakeBackupUseCases) Create(context.Context) error {
	f.created++
	return f.err
}

func (f *fakeBackupUseCases) List() ([]domainbackup.Info, error) { return f.infos, f.err }

func (f *fakeBackupUseCases) Delete(name string) error {
	f.deleted = name
	return f.err
}

func (f *fakeBackupUseCases) Restore(ctx context.Context, name string) error {
	f.restored = name
	f.restoreCtx = ctx
	return f.err
}

func (f *fakeBackupUseCases) RestoreRemote(_ context.Context, name string) error {
	f.restoredRemote = name
	return f.err
}

func newTestBackupApp(t *testing.T, useCases *fakeBackupUseCases) (app *App, reloaded *bool, logged *bytes.Buffer) {
	t.Helper()
	logged = new(bytes.Buffer)
	app = NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		WithBackupService(useCases),
		WithLogger(slog.New(slog.NewTextHandler(logged, nil))))
	app.Startup(context.Background())
	reloaded = new(bool)
	app.reloadApp = func(context.Context) { *reloaded = true }
	return app, reloaded, logged
}

func TestApp_ListBackups_mapsTheStoredBackupsForTheFrontend(t *testing.T) {
	// Given a stored backup made in a zone ahead of UTC
	zone := time.FixedZone("ahead", 3*60*60)
	useCases := &fakeBackupUseCases{infos: []domainbackup.Info{{
		Name:      "athena-backup-20261215-102030.zip",
		SizeBytes: 2048,
		Manifest:  domainbackup.Manifest{AppVersion: "1.2.3", CreatedAt: time.Date(2026, 12, 15, 13, 20, 30, 0, zone)},
	}}}
	app, _, _ := newTestBackupApp(t, useCases)

	// When listing the backups
	items, err := app.ListBackups()

	// Then the item carries the name, the UTC date as RFC 3339, the size and the app version
	require.NoError(t, err)
	assert.Equal(t, []BackupItem{{
		Name:       "athena-backup-20261215-102030.zip",
		CreatedAt:  "2026-12-15T10:20:30Z",
		SizeBytes:  2048,
		AppVersion: "1.2.3",
	}}, items)
}

func TestApp_ListBackups_returnsAnEmptyListNotNull(t *testing.T) {
	// Given no stored backup
	app, _, _ := newTestBackupApp(t, &fakeBackupUseCases{})

	// When listing the backups
	items, err := app.ListBackups()

	// Then the list is empty but not nil, so the frontend gets [] instead of null
	require.NoError(t, err)
	assert.NotNil(t, items)
	assert.Empty(t, items)
}

func TestApp_ListBackups_propagatesTheError(t *testing.T) {
	// Given a use case that fails
	app, _, _ := newTestBackupApp(t, &fakeBackupUseCases{err: assert.AnError})

	// When listing the backups
	_, err := app.ListBackups()

	// Then the error is returned
	assert.ErrorIs(t, err, assert.AnError)
}

func TestApp_CreateBackup_delegatesAndPropagatesTheError(t *testing.T) {
	// Given a use case that succeeds, then one that fails
	useCases := &fakeBackupUseCases{}
	app, _, _ := newTestBackupApp(t, useCases)

	// When creating a backup
	err := app.CreateBackup()
	require.NoError(t, err)
	useCases.err = assert.AnError
	failed := app.CreateBackup()

	// Then it was delegated twice and the second error is returned
	assert.Equal(t, 2, useCases.created)
	assert.ErrorIs(t, failed, assert.AnError)
}

func TestApp_DeleteBackup_delegatesTheName(t *testing.T) {
	// Given a use case
	useCases := &fakeBackupUseCases{}
	app, _, _ := newTestBackupApp(t, useCases)

	// When deleting a backup
	err := app.DeleteBackup("athena-backup-20261215-102030.zip")

	// Then the name reached the use case
	require.NoError(t, err)
	assert.Equal(t, "athena-backup-20261215-102030.zip", useCases.deleted)
}

func TestApp_RestoreBackup_reloadsTheAppOnSuccess(t *testing.T) {
	// Given a use case that restores
	useCases := &fakeBackupUseCases{}
	app, reloaded, _ := newTestBackupApp(t, useCases)

	// When restoring a backup
	err := app.RestoreBackup("athena-backup-20261215-102030.zip")

	// Then the app reloads to show the restored content
	require.NoError(t, err)
	assert.Equal(t, "athena-backup-20261215-102030.zip", useCases.restored)
	assert.Equal(t, app.ctx, useCases.restoreCtx)
	assert.True(t, *reloaded)
}

func TestApp_RestoreBackup_doesNotReloadWhenNothingWasReplaced(t *testing.T) {
	// Given a use case that fails before replacing anything
	app, reloaded, _ := newTestBackupApp(t, &fakeBackupUseCases{err: domainbackup.ErrIncompatible})

	// When restoring a backup
	err := app.RestoreBackup("athena-backup-20261215-102030.zip")

	// Then the error is returned and the app stays as it is
	assert.ErrorIs(t, err, domainbackup.ErrIncompatible)
	assert.False(t, *reloaded)
}

func TestApp_RestoreBackup_reloadsAndLogsWhenOnlyThePreferencesFailed(t *testing.T) {
	// Given a restore that replaced the content but could not store the preferences
	app, reloaded, logged := newTestBackupApp(t, &fakeBackupUseCases{err: applicationbackup.ErrSettingsNotRestored})

	var warned string
	app.showWarning = func(_ context.Context, _, message string) error {
		assert.False(t, *reloaded, "the warning must come before the reload")
		warned = message
		return assert.AnError
	}

	// When restoring a backup
	err := app.RestoreBackup("athena-backup-20261215-102030.zip")

	// Then the user is told, the app still reloads (even if the warning cannot
	// be shown), so it never shows replaced data, and the failures are logged
	require.NoError(t, err)
	assert.Contains(t, warned, "preferences")
	assert.Contains(t, logged.String(), "showing the partial restore warning failed")
	assert.True(t, *reloaded)
	assert.Contains(t, logged.String(), "level=ERROR")
	assert.Contains(t, logged.String(), "restore left the preferences unchanged")
}

func TestApp_backupBindings_failWhenTheBackupServiceIsNotWired(t *testing.T) {
	// Given an App built without the backup service
	app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	app.Startup(context.Background())

	// When calling each binding
	_, listErr := app.ListBackups()
	createErr := app.CreateBackup()
	restoreErr := app.RestoreBackup("x")
	deleteErr := app.DeleteBackup("x")

	// Then each reports the service as unavailable instead of panicking
	assert.ErrorIs(t, listErr, errBackupUnavailable)
	assert.ErrorIs(t, createErr, errBackupUnavailable)
	assert.ErrorIs(t, restoreErr, errBackupUnavailable)
	assert.ErrorIs(t, deleteErr, errBackupUnavailable)
}

func TestApp_bindingsThatChangeDataDoNothingWhileARestoreRuns(t *testing.T) {
	// Given an App whose operations are suspended, as during a restore; the
	// services are nil, so reaching one would panic
	gate := opgate.New()
	resume, err := gate.SuspendOperations(context.Background())
	require.NoError(t, err)
	defer resume()
	app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, WithOperationGate(gate))
	app.Startup(context.Background())

	// When changing the configuration
	keyErr := app.SaveOpenRouterKey("sk-or-new")
	_, modelsErr := app.SaveModelSettings(ModelChoices{})
	scoreErr := app.SetPassScore(80)

	// Then each is refused, so none races the restored preferences
	assert.ErrorIs(t, keyErr, opgate.ErrSuspended)
	assert.ErrorIs(t, modelsErr, opgate.ErrSuspended)
	assert.ErrorIs(t, scoreErr, opgate.ErrSuspended)
}

// blockingHints is a hint use case that ignores its cancellation until it is
// told to end, like a use case that is still writing its result.
type blockingHints struct {
	hintGiver
	started chan context.Context
	finish  chan struct{}
}

func (b *blockingHints) RequestHint(ctx context.Context, _, _ string) (domainexercise.Hint, error) {
	b.started <- ctx
	<-b.finish
	return domainexercise.Hint{}, ctx.Err()
}

func TestApp_aSuspensionWaitsForTheWholeAIBinding(t *testing.T) {
	// Given a binding whose use case is still running
	gate := opgate.New()
	hints := &blockingHints{started: make(chan context.Context, 1), finish: make(chan struct{})}
	app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, WithOperationGate(gate))
	app.Startup(context.Background())
	app.hints = hints
	returned := make(chan error, 1)
	go func() {
		_, err := app.RequestHint("attempt-1", "<xml/>")
		returned <- err
	}()
	running := <-hints.started

	// When a restore suspends the operations
	suspended := make(chan error, 1)
	go func() {
		_, err := gate.SuspendOperations(context.Background())
		suspended <- err
	}()

	// Then the use case is cancelled, and the suspension waits for it to end
	<-running.Done()
	select {
	case <-suspended:
		t.Fatal("the suspension did not wait for the use case")
	case <-time.After(50 * time.Millisecond):
	}
	close(hints.finish)
	require.NoError(t, <-suspended)
	assert.Error(t, <-returned)
}
