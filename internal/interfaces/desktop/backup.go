package desktop

import (
	"context"
	"errors"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	applicationbackup "github.com/santaniello/athena/internal/application/backup"
	domainbackup "github.com/santaniello/athena/internal/domain/backup"
)

// errBackupUnavailable is returned by the backup bindings of an App built
// without WithBackupService.
var errBackupUnavailable = errors.New("backup is not available")

// backupUseCases is the use cases behind the Backup section (spec 1.17).
type backupUseCases interface {
	Create(ctx context.Context) error
	List() ([]domainbackup.Info, error)
	Delete(name string) error
	Restore(ctx context.Context, name string) error
	RestoreRemote(ctx context.Context, name string) error
}

// operationGate tracks the operations that change local data. Implemented by
// opgate.Gate.
type operationGate interface {
	Begin(parent context.Context) (ctx context.Context, done func())
}

// WithOperationGate makes the bindings that change local data run through the
// gate a restore suspends.
func WithOperationGate(gate operationGate) Option {
	return func(a *App) { a.operations = gate }
}

// beginOperation registers a binding that changes local data. It returns the
// context the use case must run under, already cancelled while a backup is
// being restored, and the function to defer until its last write is done.
// Every new binding that writes to the database or the config must call it, or
// a restore could lose its write or let it land on the restored data.
func (a *App) beginOperation() (context.Context, func()) {
	if a.operations == nil {
		return a.ctx, func() {}
	}
	return a.operations.Begin(a.ctx)
}

// preferencesNotRestoredMessage tells the user about a partial restore.
const preferencesNotRestoredMessage = "Your study content and usage history were restored, but your preferences (models, passing score and logging) could not be saved and stay as they were. You can review them in Settings."

func showNativeWarning(ctx context.Context, title, message string) error {
	_, err := wailsruntime.MessageDialog(ctx, wailsruntime.MessageDialogOptions{
		Type: wailsruntime.WarningDialog, Title: title, Message: message,
	})
	return err
}

// WithBackupService wires the Backup section.
func WithBackupService(useCases backupUseCases) Option {
	return func(a *App) { a.backups = useCases }
}

// BackupItem is a stored backup as the Backup screen lists it.
type BackupItem struct {
	Name string `json:"name"`
	// CreatedAt is an RFC 3339 UTC timestamp.
	CreatedAt  string `json:"createdAt"`
	SizeBytes  int64  `json:"sizeBytes"`
	AppVersion string `json:"appVersion"`
}

// ListBackups returns the stored backups, newest first. See
// specs/phases/phase-01-desktop-mvp/17-backup.md.
func (a *App) ListBackups() ([]BackupItem, error) {
	if a.backups == nil {
		return nil, errBackupUnavailable
	}
	infos, err := a.backups.List()
	if err != nil {
		return nil, err
	}
	return backupItems(infos), nil
}

func backupItems(infos []domainbackup.Info) []BackupItem {
	items := make([]BackupItem, 0, len(infos))
	for _, info := range infos {
		items = append(items, BackupItem{
			Name:       info.Name,
			CreatedAt:  info.Manifest.CreatedAt.UTC().Format(time.RFC3339),
			SizeBytes:  info.SizeBytes,
			AppVersion: info.Manifest.AppVersion,
		})
	}
	return items
}

// CreateBackup stores a backup of the study content, the usage history and
// the preferences, and copies it to Google Drive when that is on. It never
// includes the profile or the OpenRouter key.
func (a *App) CreateBackup() error {
	if a.backups == nil {
		return errBackupUnavailable
	}
	return a.backups.Create(a.ctx)
}

// DeleteBackup removes a stored backup.
func (a *App) DeleteBackup(name string) error {
	if a.backups == nil {
		return errBackupUnavailable
	}
	return a.backups.Delete(name)
}

// RestoreBackup replaces the study content, the usage history and the
// preferences with the ones in the backup, then reloads the app. The profile
// and the OpenRouter key stay as they are. A failure before anything is
// replaced returns without reloading. Once the content is replaced the app
// always reloads, so the UI never shows replaced data: a failure to store the
// preferences after that is logged and shown to the user in a native dialog,
// which a reload cannot discard, and they can be fixed in Settings.
func (a *App) RestoreBackup(name string) error {
	if a.backups == nil {
		return errBackupUnavailable
	}
	return a.finishRestore(a.backups.Restore(a.ctx, name))
}

// finishRestore reloads the app unless the restore failed before replacing
// anything.
func (a *App) finishRestore(err error) error {
	if err != nil && !errors.Is(err, applicationbackup.ErrSettingsNotRestored) {
		return err
	}
	if err != nil {
		a.events().Error("restore left the preferences unchanged", "error", err)
		if err := a.showWarning(a.ctx, "Backup partially restored", preferencesNotRestoredMessage); err != nil {
			a.events().Error("showing the partial restore warning failed", "error", err)
		}
	}
	a.reloadApp(a.ctx)
	return nil
}
