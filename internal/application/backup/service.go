// Package backup holds the use cases of the Backup section: creating,
// listing, deleting and restoring backups of the study content, the usage
// history and the preferences. A backup never carries the onboarding profile
// or the OpenRouter key, and a restore never touches either. See
// specs/phases/phase-01-desktop-mvp/17-backup.md.
package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/santaniello/athena/internal/application/oplog"
	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
)

// ErrSettingsNotRestored wraps the error of a restore that replaced the
// database but then failed to store the backed-up preferences. The content is
// already replaced, so the caller must refresh whatever still shows the old
// one; the preferences can be fixed in Settings.
var ErrSettingsNotRestored = errors.New("backup: the content was restored but the preferences were not")

// ErrNotUploaded wraps the error of a backup that was stored on this computer
// but could not be copied to Google Drive.
var ErrNotUploaded = errors.New("backup: stored on this computer but not uploaded")

// waitTimeout bounds each wait a restore does before replacing anything: for
// the running operations and LLM calls to return once cancelled, and for a running import to
// leave the knowledge index. Past it the restore gives up and replaces
// nothing.
const waitTimeout = 30 * time.Second

// Ports are the collaborators of a Service.
type Ports struct {
	Archive     domainbackup.Archive
	Snapshotter domainbackup.Snapshotter
	Restorer    domainbackup.Restorer
	Config      domainconfig.Store
	Index       IndexGuard
	Rebuilder   IndexRebuilder
	Operations  OperationSuspender
	LLM         domainllm.CallSuspender
	Settings    SettingsApplier
	Remote      RemoteCopies
}

// Service implements the backup use cases.
type Service struct {
	ports         Ports
	appVersion    string
	schemaVersion int
	now           func() time.Time
	logger        *slog.Logger
}

// NewService creates a Service. appVersion and schemaVersion are written into
// every manifest; schemaVersion is also the newest schema a restore accepts.
func NewService(ports Ports, appVersion string, schemaVersion int, options ...Option) *Service {
	service := &Service{ports: ports, appVersion: appVersion, schemaVersion: schemaVersion, now: time.Now}
	for _, option := range options {
		option(service)
	}
	return service
}

// Option configures a Service.
type Option func(*Service)

// WithLogger injects the module-scoped logger. Without it the service logs nothing.
func WithLogger(logger *slog.Logger) Option {
	return func(s *Service) { s.logger = logger }
}

// WithClock replaces the clock that names and dates the backups.
func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// Create stores a backup of the current content and preferences, then uploads
// it when the Google Drive copy is on. ErrNotUploaded means the local backup is
// there and only the upload failed.
func (s *Service) Create(ctx context.Context) error {
	name, err := s.create(ctx, false)
	if err != nil {
		return err
	}
	if err := s.ports.Remote.UploadNew(ctx, name); err != nil {
		return fmt.Errorf("%w: %w", ErrNotUploaded, err)
	}
	return nil
}

// create stores a backup on this computer and returns its name.
func (s *Service) create(ctx context.Context, preRestore bool) (string, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return "", fmt.Errorf("backup: reading the config: %w", err)
	}
	at := s.now()
	manifest := domainbackup.Manifest{
		FormatVersion: domainbackup.FormatVersion,
		AppVersion:    s.appVersion,
		SchemaVersion: s.schemaVersion,
		CreatedAt:     at,
	}
	name := domainbackup.NewName(at, preRestore)
	err = s.ports.Archive.Create(ctx, name, manifest,
		domainbackup.SettingsFromConfig(cfg), s.ports.Snapshotter.Snapshot)
	if err != nil {
		return "", fmt.Errorf("backup: creating the backup: %w", err)
	}
	return name, nil
}

// loadConfig reads the stored config; a config file that does not exist yet
// reads as an empty one.
func (s *Service) loadConfig() (domainconfig.Config, error) {
	cfg, err := s.ports.Config.Load()
	if errors.Is(err, os.ErrNotExist) {
		return domainconfig.Config{}, nil
	}
	return cfg, err
}

// List returns the stored backups, newest first.
func (s *Service) List() ([]domainbackup.Info, error) {
	return s.ports.Archive.List()
}

// Delete removes the backup called name.
func (s *Service) Delete(name string) error {
	return s.ports.Archive.Delete(name)
}

// Restore replaces the study content, the usage history and the preferences
// with the ones in the backup called name. The OpenRouter key and the profile
// are never read from the backup nor overwritten.
//
// Before anything is replaced it refuses a backup of a newer schema, stops
// the operations that change local data and waits for their last write (so
// none writes into the restored database, and none is lost between the safety
// backup and the replacement), stops the running AI calls, waits for a running import to leave the knowledge index and
// stores a safety backup of the current state; if any of those fails nothing
// is replaced. The database is then restored all or nothing, the preferences
// are merged into the current config and the vector index is rebuilt.
func (s *Service) Restore(ctx context.Context, name string) error {
	opened, err := s.ports.Archive.Open(name)
	if err != nil {
		return fmt.Errorf("backup: opening the backup: %w", err)
	}
	return s.restoreOpened(ctx, opened)
}

// RestoreRemote does what Restore does with the Google Drive backup called
// name. It is downloaded, verified and unpacked before anything is stopped or
// replaced, and it is not kept on this computer.
func (s *Service) RestoreRemote(ctx context.Context, name string) error {
	opened, err := s.ports.Archive.OpenFrom(ctx, func(ctx context.Context, dst io.Writer) error {
		return s.ports.Remote.Download(ctx, name, dst)
	})
	if err != nil {
		return fmt.Errorf("backup: opening the google drive backup: %w", err)
	}
	return s.restoreOpened(ctx, opened)
}

// restoreOpened restores an unpacked backup and closes it.
func (s *Service) restoreOpened(ctx context.Context, opened *domainbackup.Opened) error {
	defer s.closeOpened(opened)

	if err := opened.Manifest.CheckRestorable(s.schemaVersion); err != nil {
		return err
	}

	operationsCtx, cancelOperations := context.WithTimeout(ctx, waitTimeout)
	resumeOperations, err := s.ports.Operations.SuspendOperations(operationsCtx)
	cancelOperations()
	if err != nil {
		return fmt.Errorf("backup: stopping the running operations: %w", err)
	}
	defer resumeOperations()

	suspendCtx, cancel := context.WithTimeout(ctx, waitTimeout)
	resume, err := s.ports.LLM.SuspendCalls(suspendCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("backup: stopping the running AI calls: %w", err)
	}
	defer resume()

	err = s.replaceContent(ctx, opened)
	if err == nil || errors.Is(err, ErrSettingsNotRestored) {
		s.rebuildIndex(ctx)
	}
	return err
}

func (s *Service) closeOpened(opened *domainbackup.Opened) {
	if err := opened.Close(); err != nil {
		oplog.Safe(s.logger).Warn("removing the extracted backup failed", "operation", "restore_backup", "error", err)
	}
}

// replaceContent runs the replacement while the knowledge index is reserved,
// so an import cannot publish chunks between the new database and the index
// rebuild.
func (s *Service) replaceContent(ctx context.Context, opened *domainbackup.Opened) error {
	waitCtx, cancel := context.WithTimeout(ctx, waitTimeout)
	err := s.ports.Index.AwaitMutation(waitCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("backup: waiting for a running import to finish: %w", err)
	}
	defer s.ports.Index.EndMutation()

	if _, err := s.create(ctx, true); err != nil {
		return fmt.Errorf("backup: saving a safety backup of the current data: %w", err)
	}
	if err := s.ports.Restorer.Restore(ctx, opened.DBPath); err != nil {
		return fmt.Errorf("backup: restoring the database: %w", err)
	}
	return s.restoreSettings(opened.Settings)
}

// restoreSettings merges the backed-up preferences into the current config,
// which keeps the current OpenRouter key. A config that cannot be read is not
// overwritten blindly: the key in it would be lost.
func (s *Service) restoreSettings(settings domainbackup.Settings) error {
	cfg, err := s.loadConfig()
	if err != nil {
		return fmt.Errorf("%w: reading the config: %w", ErrSettingsNotRestored, err)
	}
	if err := s.ports.Config.Save(settings.ApplyTo(cfg)); err != nil {
		return fmt.Errorf("%w: saving the config: %w", ErrSettingsNotRestored, err)
	}
	if err := s.ports.Settings.ApplyStored(); err != nil {
		oplog.Safe(s.logger).Warn("applying the restored preferences failed", "operation", "restore_backup", "error", err)
	}
	return nil
}

// rebuildIndex builds the vector index of the restored database. A failure is
// only logged: the database is already replaced, the old index is discarded,
// and the index screen offers a retry.
func (s *Service) rebuildIndex(ctx context.Context) {
	status := s.ports.Rebuilder.Rebuild(ctx)
	if status.State == domainknowledge.IndexStateFailed {
		oplog.Safe(s.logger).Warn("rebuilding the knowledge index failed", "operation", "restore_backup", "error", status.LastError)
	}
}
