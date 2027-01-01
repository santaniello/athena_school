package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applicationbackup "github.com/santaniello/athena/internal/application/backup"
	"github.com/santaniello/athena/internal/application/opgate"
	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	configmocks "github.com/santaniello/athena/internal/domain/config/mocks"
	profilemocks "github.com/santaniello/athena/internal/domain/profile/mocks"
	domainreset "github.com/santaniello/athena/internal/domain/reset"
	resetmocks "github.com/santaniello/athena/internal/domain/reset/mocks"
)

const driveBackupName = "athena-backup-20261215-102030.zip"

// fakeDriveUseCases records the calls of the Google Drive bindings.
type fakeDriveUseCases struct {
	status      domainconfig.GoogleDrive
	infos       []domainbackup.Info
	err         error
	calls       []string
	credentials domainbackup.RemoteCredentials
	// login, when set, runs in place of a login.
	login func(ctx context.Context) error
}

func (f *fakeDriveUseCases) record(call string) error {
	f.calls = append(f.calls, call)
	return f.err
}

func (f *fakeDriveUseCases) Status() (domainconfig.GoogleDrive, error) { return f.status, f.err }

func (f *fakeDriveUseCases) Connect(ctx context.Context, credentials domainbackup.RemoteCredentials, folder string) error {
	f.credentials = credentials
	if f.login != nil {
		return f.login(ctx)
	}
	return f.record("connect " + folder)
}
func (f *fakeDriveUseCases) Reconnect(context.Context) error  { return f.record("reconnect") }
func (f *fakeDriveUseCases) Disconnect(context.Context) error { return f.record("disconnect") }
func (f *fakeDriveUseCases) SetEnabled(enabled bool) error {
	if enabled {
		return f.record("enable")
	}
	return f.record("disable")
}
func (f *fakeDriveUseCases) SetFolder(_ context.Context, name string) error {
	return f.record("folder " + name)
}
func (f *fakeDriveUseCases) List(context.Context) ([]domainbackup.Info, error) { return f.infos, f.err }
func (f *fakeDriveUseCases) Upload(_ context.Context, name string) error {
	return f.record("upload " + name)
}
func (f *fakeDriveUseCases) Delete(_ context.Context, name string) error {
	return f.record("delete " + name)
}

func newTestDriveApp(t *testing.T, drive *fakeDriveUseCases) *App {
	t.Helper()
	app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		WithDriveService(drive), WithOperationGate(opgate.New()))
	app.Startup(context.Background())
	return app
}

func TestApp_DriveStatus_hasNoSecretAndNoFolderID(t *testing.T) {
	// Given a connected Drive
	app := newTestDriveApp(t, &fakeDriveUseCases{status: domainconfig.GoogleDrive{
		Connected: true, Enabled: true, FolderName: "Mine", FolderID: "id-1",
	}})

	// When asking its status
	status, err := app.GetDriveStatus()
	require.NoError(t, err)
	data, err := json.Marshal(status)
	require.NoError(t, err)

	// Then the frontend gets only what it shows
	assert.JSONEq(t, `{"connected":true,"enabled":true,"folderName":"Mine"}`, string(data))
}

func TestApp_DriveBindings_delegateAndPropagateTheError(t *testing.T) {
	// Given use cases that fail
	drive := &fakeDriveUseCases{err: assert.AnError}
	app := newTestDriveApp(t, drive)

	// When calling every binding
	_, statusErr := app.GetDriveStatus()
	_, listErr := app.ListDriveBackups()
	errs := []error{
		statusErr, listErr,
		app.ConnectDrive(DriveConnectInput{ClientID: "id", ClientSecret: "shh", FolderName: "Mine"}),
		app.ReconnectDrive(), app.DisconnectDrive(), app.SetDriveEnabled(true), app.SetDriveEnabled(false),
		app.SetDriveFolder("Other"), app.UploadBackupToDrive(driveBackupName), app.DeleteDriveBackup(driveBackupName),
	}

	// Then each reached its use case and returned its error
	for _, err := range errs {
		assert.ErrorIs(t, err, assert.AnError)
	}
	assert.Equal(t, domainbackup.RemoteCredentials{ClientID: "id", ClientSecret: "shh"}, drive.credentials)
	assert.Equal(t, []string{
		"connect Mine", "reconnect", "disconnect", "enable", "disable", "folder Other",
		"upload " + driveBackupName, "delete " + driveBackupName,
	}, drive.calls)
}

func TestApp_ListDriveBackups_mapsLikeTheLocalOnes(t *testing.T) {
	// Given one remote backup, then none
	drive := &fakeDriveUseCases{infos: []domainbackup.Info{{
		Name: driveBackupName, SizeBytes: 5,
		Manifest: domainbackup.Manifest{AppVersion: "1.2.3", CreatedAt: time.Date(2026, 12, 15, 10, 20, 30, 0, time.UTC)},
	}}}
	app := newTestDriveApp(t, drive)

	// When listing
	items, err := app.ListDriveBackups()
	require.NoError(t, err)
	drive.infos = nil
	empty, err := app.ListDriveBackups()
	require.NoError(t, err)

	// Then the items carry the same fields, and no backup is [] instead of null
	assert.Equal(t, []BackupItem{{Name: driveBackupName, CreatedAt: "2026-12-15T10:20:30Z", SizeBytes: 5, AppVersion: "1.2.3"}}, items)
	assert.NotNil(t, empty)
}

func TestApp_DriveLogin_oneAtATimeAndCancellable(t *testing.T) {
	// Given a login waiting for the user
	started := make(chan struct{})
	app := newTestDriveApp(t, &fakeDriveUseCases{login: func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}})
	result := make(chan error, 1)
	go func() { result <- app.ConnectDrive(DriveConnectInput{}) }()
	<-started

	// When starting another one and cancelling the first
	second := app.ReconnectDrive()
	app.CancelDriveLogin()

	// Then the second was refused and the first ended
	assert.ErrorIs(t, second, errDriveLoginRunning)
	assert.ErrorIs(t, <-result, context.Canceled)
}

func TestApp_DriveLogin_isStoppedByARestore(t *testing.T) {
	// Given a login waiting for the user
	started := make(chan struct{})
	gate := opgate.New()
	drive := &fakeDriveUseCases{login: func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, WithDriveService(drive), WithOperationGate(gate))
	app.Startup(context.Background())
	result := make(chan error, 1)
	go func() { result <- app.ConnectDrive(DriveConnectInput{}) }()
	<-started

	// When a restore suspends the operations
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resume, err := gate.SuspendOperations(ctx)
	require.NoError(t, err)
	defer resume()

	// Then the login ended instead of writing the config meanwhile
	assert.ErrorIs(t, <-result, context.Canceled)
}

func TestApp_DriveBindings_withoutTheService(t *testing.T) {
	// Given an app built without Google Drive
	app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	// When calling the bindings, then each says it is unavailable
	_, statusErr := app.GetDriveStatus()
	_, listErr := app.ListDriveBackups()
	for _, err := range []error{
		statusErr, listErr, app.ConnectDrive(DriveConnectInput{}), app.ReconnectDrive(), app.DisconnectDrive(),
		app.SetDriveEnabled(true), app.SetDriveFolder("x"), app.UploadBackupToDrive("x"), app.DeleteDriveBackup("x"),
		app.RestoreDriveBackup("x"),
	} {
		assert.ErrorIs(t, err, errBackupUnavailable)
	}
}

func TestApp_RestoreDriveBackup_reloadsLikeALocalRestore(t *testing.T) {
	for name, tc := range map[string]struct {
		err      error
		want     error
		reloaded bool
	}{
		"restored":                 {nil, nil, true},
		"failed before replacing":  {domainbackup.ErrRemoteCorrupt, domainbackup.ErrRemoteCorrupt, false},
		"preferences not restored": {applicationbackup.ErrSettingsNotRestored, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a remote restore that ends that way
			useCases := &fakeBackupUseCases{err: tc.err}
			var reloaded *bool
			var app *App
			var logged *bytes.Buffer
			app, reloaded, logged = newTestBackupApp(t, useCases)
			warned := false
			app.showWarning = func(context.Context, string, string) error { warned = true; return nil }

			// When restoring
			err := app.RestoreDriveBackup(driveBackupName)

			// Then it reloads only once the content was replaced
			assert.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.reloaded, *reloaded)
			assert.Equal(t, driveBackupName, useCases.restoredRemote)
			assert.Equal(t, tc.reloaded && tc.err != nil, warned)
			assert.Equal(t, warned, logged.Len() > 0)
		})
	}
}

// pendingLogin is a login that waits for the user and takes a moment to stop.
// ended tells whether it has stopped.
func pendingLogin() (login func(context.Context) error, started chan struct{}, ended *atomic.Bool) {
	started, ended = make(chan struct{}), new(atomic.Bool)
	return func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		ended.Store(true)
		return ctx.Err()
	}, started, ended
}

func TestApp_DisconnectDrive_endsAPendingLoginFirst(t *testing.T) {
	// Given a login waiting for the user
	login, started, ended := pendingLogin()
	app := newTestDriveApp(t, &fakeDriveUseCases{login: login})
	result := make(chan error, 1)
	go func() { result <- app.ConnectDrive(DriveConnectInput{}) }()
	<-started

	// When disconnecting
	err := app.DisconnectDrive()

	// Then the login ended before, so it cannot bring the credentials back
	require.NoError(t, err)
	assert.True(t, ended.Load())
	assert.ErrorIs(t, <-result, context.Canceled)
}

func TestApp_FactoryReset_endsAPendingLoginFirst(t *testing.T) {
	// Given a login waiting for the user and a reset that stops at its first step
	login, started, ended := pendingLogin()
	resetter := resetmocks.NewMockResetter(t)
	endedBefore := false
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeFactory).
		RunAndReturn(func(context.Context, domainreset.Scope) error {
			endedBefore = ended.Load()
			return assert.AnError
		}).Once()
	app, _, _ := newTestFactoryResetApp(t, resetter, profilemocks.NewMockStore(t),
		configmocks.NewMockStore(t), suspendingLLM(t))
	WithDriveService(&fakeDriveUseCases{login: login})(app)
	result := make(chan error, 1)
	go func() { result <- app.ConnectDrive(DriveConnectInput{}) }()
	<-started

	// When running the factory reset
	err := app.FactoryReset()

	// Then the login had ended before anything was erased
	require.ErrorIs(t, err, assert.AnError)
	assert.True(t, endedBefore)
	assert.ErrorIs(t, <-result, context.Canceled)
}

func TestApp_withoutDriveLogin_keepsNewLoginsOut(t *testing.T) {
	// Given a factory reset that is running
	app := newTestDriveApp(t, &fakeDriveUseCases{})

	// When a login starts meanwhile
	var during error
	require.NoError(t, app.withoutDriveLogin(func() error {
		during = app.ReconnectDrive()
		return nil
	}))

	// Then it is refused, and allowed again afterwards
	assert.ErrorIs(t, during, errDriveLoginRunning)
	assert.NoError(t, app.ReconnectDrive())
}

func TestApp_withoutDriveLogin_givesUpOnALoginThatDoesNotStop(t *testing.T) {
	// Given a login that ignores the cancellation
	started, release := make(chan struct{}), make(chan struct{})
	app := newTestDriveApp(t, &fakeDriveUseCases{login: func(context.Context) error {
		close(started)
		<-release
		return nil
	}})
	app.driveLoginWait = 20 * time.Millisecond
	result := make(chan error, 1)
	go func() { result <- app.ConnectDrive(DriveConnectInput{}) }()
	<-started

	// When erasing the connection
	ran := false
	err := app.withoutDriveLogin(func() error { ran = true; return nil })

	// Then nothing is erased
	assert.ErrorIs(t, err, errDriveLoginRunning)
	assert.False(t, ran)
	close(release)
	assert.NoError(t, <-result)
}
