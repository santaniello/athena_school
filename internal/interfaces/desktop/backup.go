package desktop

import (
	"context"
	"errors"
	"time"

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
	items := make([]BackupItem, 0, len(infos))
	for _, info := range infos {
		items = append(items, BackupItem{
			Name:       info.Name,
			CreatedAt:  info.Manifest.CreatedAt.UTC().Format(time.RFC3339),
			SizeBytes:  info.SizeBytes,
			AppVersion: info.Manifest.AppVersion,
		})
	}
	return items, nil
}

// CreateBackup stores a backup of the study content, the usage history and
// the preferences. It never includes the profile or the OpenRouter key.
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
// preferences after that is logged and they can be fixed in Settings.
func (a *App) RestoreBackup(name string) error {
	if a.backups == nil {
		return errBackupUnavailable
	}
	err := a.backups.Restore(a.ctx, name)
	if err != nil && !errors.Is(err, applicationbackup.ErrSettingsNotRestored) {
		return err
	}
	if err != nil {
		a.events().Error("restore left the preferences unchanged", "error", err)
	}
	a.reloadApp(a.ctx)
	return nil
}
