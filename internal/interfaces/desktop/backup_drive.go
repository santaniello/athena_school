package desktop

import (
	"context"
	"errors"
	"time"

	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
)

// errDriveLoginRunning is returned when a Google login is already waiting.
var errDriveLoginRunning = errors.New("a google login is already running")

// defaultDriveLoginWait bounds the wait for a cancelled Google login to end.
const defaultDriveLoginWait = 30 * time.Second

// driveUseCases is the use cases behind the Google Drive part of the Backup
// section (spec 1.18).
type driveUseCases interface {
	Status() (domainconfig.GoogleDrive, error)
	Connect(ctx context.Context, credentials domainbackup.RemoteCredentials, folderName string) error
	Reconnect(ctx context.Context) error
	Disconnect(ctx context.Context) error
	SetEnabled(enabled bool) error
	SetFolder(ctx context.Context, name string) error
	List(ctx context.Context) ([]domainbackup.Info, error)
	Upload(ctx context.Context, name string) error
	Delete(ctx context.Context, name string) error
}

// WithDriveService wires the Google Drive copy of the backups.
func WithDriveService(useCases driveUseCases) Option {
	return func(a *App) { a.drive = useCases }
}

// DriveStatus is the state of the Google Drive copy. It carries no credential.
type DriveStatus struct {
	Connected  bool   `json:"connected"`
	Enabled    bool   `json:"enabled"`
	FolderName string `json:"folderName"`
}

// DriveConnectInput is the user's own Google OAuth client and the folder. The
// client only goes in: no binding returns it.
type DriveConnectInput struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	FolderName   string `json:"folderName"`
}

// GetDriveStatus returns the state of the Google Drive copy. See
// specs/phases/phase-01-desktop-mvp/18-google-drive-backup.md.
func (a *App) GetDriveStatus() (DriveStatus, error) {
	if a.drive == nil {
		return DriveStatus{}, errBackupUnavailable
	}
	drive, err := a.drive.Status()
	if err != nil {
		return DriveStatus{}, err
	}
	return DriveStatus{Connected: drive.Connected, Enabled: drive.Enabled, FolderName: drive.FolderName}, nil
}

// ConnectDrive opens the Google login in the browser and returns once the user
// answered, the login timed out or CancelDriveLogin was called.
func (a *App) ConnectDrive(input DriveConnectInput) error {
	return a.driveLogin(func(ctx context.Context) error {
		return a.drive.Connect(ctx, domainbackup.RemoteCredentials{
			ClientID: input.ClientID, ClientSecret: input.ClientSecret,
		}, input.FolderName)
	})
}

// ReconnectDrive runs the login again with the stored client.
func (a *App) ReconnectDrive() error {
	return a.driveLogin(func(ctx context.Context) error { return a.drive.Reconnect(ctx) })
}

// driveLogin runs one login at a time, inside the operation gate: a restore
// cancels it, so it never writes the config meanwhile.
func (a *App) driveLogin(login func(ctx context.Context) error) error {
	if a.drive == nil {
		return errBackupUnavailable
	}
	operationCtx, done := a.beginOperation()
	defer done()
	ctx, free, ok := a.driveLoginSlot.begin(operationCtx)
	if !ok {
		return errDriveLoginRunning
	}
	defer free()
	return login(ctx)
}

// CancelDriveLogin stops the login that is waiting for the user, if any.
func (a *App) CancelDriveLogin() {
	a.driveLoginSlot.cancel()
}

// DisconnectDrive removes the Google credentials and settings. The backups in
// Drive are kept.
func (a *App) DisconnectDrive() error {
	if a.drive == nil {
		return errBackupUnavailable
	}
	return a.withoutDriveLogin(func() error {
		return a.driveOperation(func(ctx context.Context) error { return a.drive.Disconnect(ctx) })
	})
}

// withoutDriveLogin ends a pending login, keeps new ones out and runs erase.
// Otherwise a consent given afterwards would bring the erased connection back.
// A login that does not end in time fails the call and erases nothing.
func (a *App) withoutDriveLogin(erase func() error) error {
	ctx, cancel := context.WithTimeout(a.ctx, a.driveLoginWait)
	defer cancel()
	free, ok := a.driveLoginSlot.takeOver(ctx)
	if !ok {
		return errDriveLoginRunning
	}
	defer free()
	return erase()
}

// SetDriveEnabled says whether every new backup is copied to Drive.
func (a *App) SetDriveEnabled(enabled bool) error {
	return a.driveOperation(func(context.Context) error { return a.drive.SetEnabled(enabled) })
}

// SetDriveFolder finds or creates the folder and uses it from now on.
func (a *App) SetDriveFolder(name string) error {
	return a.driveOperation(func(ctx context.Context) error { return a.drive.SetFolder(ctx, name) })
}

// driveOperation runs a use case that writes the config.
func (a *App) driveOperation(run func(ctx context.Context) error) error {
	if a.drive == nil {
		return errBackupUnavailable
	}
	ctx, done := a.beginOperation()
	defer done()
	return run(ctx)
}

// ListDriveBackups returns the backups in the Drive folder, newest first.
func (a *App) ListDriveBackups() ([]BackupItem, error) {
	if a.drive == nil {
		return nil, errBackupUnavailable
	}
	infos, err := a.drive.List(a.ctx)
	if err != nil {
		return nil, err
	}
	return backupItems(infos), nil
}

// UploadBackupToDrive copies a stored backup to Drive.
func (a *App) UploadBackupToDrive(name string) error {
	if a.drive == nil {
		return errBackupUnavailable
	}
	return a.drive.Upload(a.ctx, name)
}

// DeleteDriveBackup moves a backup in Drive to the trash.
func (a *App) DeleteDriveBackup(name string) error {
	if a.drive == nil {
		return errBackupUnavailable
	}
	return a.drive.Delete(a.ctx, name)
}

// RestoreDriveBackup does what RestoreBackup does with a backup in Drive.
func (a *App) RestoreDriveBackup(name string) error {
	if a.backups == nil {
		return errBackupUnavailable
	}
	return a.finishRestore(a.backups.RestoreRemote(a.ctx, name))
}
