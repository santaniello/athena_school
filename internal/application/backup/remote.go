package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
)

// RemoteService implements the use cases of the Google Drive copy of the
// backups. Whether it is connected is read from the config, so the keychain is
// only touched by an account in use. See
// specs/phases/phase-01-desktop-mvp/18-google-drive-backup.md.
type RemoteService struct {
	account domainbackup.RemoteAccount
	store   domainbackup.RemoteStore
	archive domainbackup.Archive
	config  domainconfig.Store
}

// NewRemoteService creates a RemoteService.
func NewRemoteService(account domainbackup.RemoteAccount, store domainbackup.RemoteStore,
	archive domainbackup.Archive, config domainconfig.Store) *RemoteService {
	return &RemoteService{account: account, store: store, archive: archive, config: config}
}

// Status returns the state of the copy.
func (s *RemoteService) Status() (domainconfig.GoogleDrive, error) {
	cfg, err := s.loadConfig()
	return cfg.GoogleDrive, err
}

// Connect logs in with the user's OAuth client, prepares the folder and turns
// the copy on. When only the folder fails the account stays connected and the
// folder can be saved again.
func (s *RemoteService) Connect(ctx context.Context, credentials domainbackup.RemoteCredentials, folderName string) error {
	folderName, err := domainbackup.NormalizeFolderName(folderName)
	if err != nil {
		return err
	}
	credentials.ClientID = strings.TrimSpace(credentials.ClientID)
	credentials.ClientSecret = strings.TrimSpace(credentials.ClientSecret)
	if err := credentials.Validate(); err != nil {
		return err
	}
	if err := s.account.Connect(ctx, credentials); err != nil {
		return err
	}
	folderID, folderErr := s.store.EnsureFolder(ctx, folderName)
	if err := s.saveDrive(domainconfig.GoogleDrive{
		Connected: true, Enabled: true, FolderName: folderName, FolderID: folderID,
	}); err != nil {
		// The app would not know about the credentials: do not leave them.
		return errors.Join(err, s.account.Disconnect(ctx))
	}
	return folderErr
}

// Reconnect logs in again after the access expired or was revoked.
func (s *RemoteService) Reconnect(ctx context.Context) error {
	if _, err := s.connected(); err != nil {
		return err
	}
	return s.account.Reconnect(ctx)
}

// Disconnect removes the credentials and the settings; the remote backups
// stay. ErrNotRevoked means only the revocation at Google failed. Without a
// connection it does nothing.
func (s *RemoteService) Disconnect(ctx context.Context) error {
	if _, err := s.connected(); errors.Is(err, domainbackup.ErrNotConnected) {
		return nil
	} else if err != nil {
		return err
	}
	err := s.account.Disconnect(ctx)
	if err != nil && !errors.Is(err, domainbackup.ErrNotRevoked) {
		return err
	}
	saveErr := s.saveDrive(domainconfig.GoogleDrive{})
	if saveErr != nil && err != nil {
		// Only the text of ErrNotRevoked is kept: callers take that error for a
		// disconnection that is otherwise complete, and this one is not.
		return fmt.Errorf("%w (%v)", saveErr, err)
	}
	return errors.Join(err, saveErr)
}

// SetEnabled says whether every new backup is uploaded.
func (s *RemoteService) SetEnabled(enabled bool) error {
	drive, err := s.connected()
	if err != nil {
		return err
	}
	drive.Enabled = enabled
	return s.saveDrive(drive)
}

// SetFolder finds or creates the folder called name and uses it from now on.
func (s *RemoteService) SetFolder(ctx context.Context, name string) error {
	name, err := domainbackup.NormalizeFolderName(name)
	if err != nil {
		return err
	}
	if _, err := s.connected(); err != nil {
		return err
	}
	folderID, err := s.store.EnsureFolder(ctx, name)
	if err != nil {
		return err
	}
	// Read again: the request above may have taken a while.
	drive, err := s.connected()
	if err != nil {
		return err
	}
	drive.FolderName, drive.FolderID = name, folderID
	return s.saveDrive(drive)
}

// List returns the backups in the folder, newest first.
func (s *RemoteService) List(ctx context.Context) ([]domainbackup.Info, error) {
	drive, err := s.connected()
	if err != nil {
		return nil, err
	}
	return s.store.List(ctx, drive.FolderID)
}

// Upload copies the local backup called name to the folder.
func (s *RemoteService) Upload(ctx context.Context, name string) (err error) {
	drive, err := s.connected()
	if err != nil {
		return err
	}
	stored, err := s.archive.Read(name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stored.Content.Close()) }()
	return s.store.Upload(ctx, drive.FolderID, stored.Info, stored.Content)
}

// UploadNew uploads a backup that was just made, when the copy is on.
func (s *RemoteService) UploadNew(ctx context.Context, name string) error {
	drive, err := s.Status()
	if err != nil {
		return err
	}
	if !drive.Connected || !drive.Enabled {
		return nil
	}
	return s.Upload(ctx, name)
}

// Download writes the remote backup called name to dst.
func (s *RemoteService) Download(ctx context.Context, name string, dst io.Writer) error {
	drive, err := s.connected()
	if err != nil {
		return err
	}
	return s.store.Download(ctx, drive.FolderID, name, dst)
}

// Delete moves the remote backup called name to the trash.
func (s *RemoteService) Delete(ctx context.Context, name string) error {
	drive, err := s.connected()
	if err != nil {
		return err
	}
	return s.store.Trash(ctx, drive.FolderID, name)
}

func (s *RemoteService) connected() (domainconfig.GoogleDrive, error) {
	drive, err := s.Status()
	if err == nil && !drive.Connected {
		err = domainbackup.ErrNotConnected
	}
	return drive, err
}

func (s *RemoteService) saveDrive(drive domainconfig.GoogleDrive) error {
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	cfg.GoogleDrive = drive
	if err := s.config.Save(cfg); err != nil {
		return fmt.Errorf("backup: saving the google drive settings: %w", err)
	}
	return nil
}

func (s *RemoteService) loadConfig() (domainconfig.Config, error) {
	cfg, err := s.config.Load()
	if errors.Is(err, os.ErrNotExist) {
		return domainconfig.Config{}, nil
	}
	if err != nil {
		return domainconfig.Config{}, fmt.Errorf("backup: reading the config: %w", err)
	}
	return cfg, nil
}
