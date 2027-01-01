// Package reset holds the use cases for permanently clearing locally-stored
// data: the study content (spec 13) and, for the factory reset, also the
// registration — profile and OpenRouter key (spec 16). See
// specs/phases/phase-01-desktop-mvp/13-reset-local-data.md and
// specs/phases/phase-01-desktop-mvp/16-factory-reset.md.
package reset

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/santaniello/athena/internal/application/oplog"
	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	"github.com/santaniello/athena/internal/domain/knowledge"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
	domainprofile "github.com/santaniello/athena/internal/domain/profile"
	domainreset "github.com/santaniello/athena/internal/domain/reset"
)

// ErrRegistrationNotErased wraps the error of a factory reset that erased the
// study content and the usage history but then failed to erase the profile or
// the OpenRouter key. The content is gone for good, so the caller must refresh
// whatever still shows it; running the factory reset again finishes the job.
var ErrRegistrationNotErased = errors.New("reset: the study data was erased but the registration was not")

// waitTimeout bounds each wait a reset does before deleting anything: for the
// running LLM calls to return once cancelled, and for a running import to
// leave the knowledge index. Past it the reset gives up and deletes nothing.
const waitTimeout = 30 * time.Second

// IndexGuard reserves the knowledge index against the knowledge mutations
// (imports, deletions), which hold the same reservation from their commit to
// their VectorStore reconciliation. Implemented by knowledge.IndexLoader.
type IndexGuard interface {
	AwaitMutation(ctx context.Context) error
	EndMutation()
}

// LiveLLM is the running LLM client: the factory reset stops its calls while
// it deletes the usage history, then makes it forget the key.
type LiveLLM interface {
	domainllm.CallSuspender
	domainllm.APIKeyUpdater
}

// RemoteDisconnector removes the Google Drive credentials and settings.
// Implemented by backup.RemoteService.
type RemoteDisconnector interface {
	Disconnect(ctx context.Context) error
}

// Service implements ResetLocalData and FactoryReset against a
// domainreset.Resetter, a knowledge.VectorStore and its IndexGuard, a
// domainprofile.Store, a domainconfig.Store and the live LLM client.
type Service struct {
	resetter    domainreset.Resetter
	vectorStore knowledge.VectorStore
	index       IndexGuard
	profiles    domainprofile.Store
	config      domainconfig.Store
	llm         LiveLLM
	remote      RemoteDisconnector
	logger      *slog.Logger
}

// NewService creates a Service backed by the given ports. profiles, config
// and llm are only used by FactoryReset.
func NewService(
	resetter domainreset.Resetter,
	vectorStore knowledge.VectorStore,
	index IndexGuard,
	profiles domainprofile.Store,
	config domainconfig.Store,
	llm LiveLLM,
	options ...Option,
) *Service {
	service := &Service{resetter: resetter, vectorStore: vectorStore, index: index, profiles: profiles, config: config, llm: llm}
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

// WithRemoteBackups makes the factory reset also disconnect Google Drive. The
// backups stored there are kept, like the local ones.
func WithRemoteBackups(remote RemoteDisconnector) Option {
	return func(s *Service) { s.remote = remote }
}

// ResetLocalData permanently deletes every study session, non-default
// folder, and knowledge-domain row from durable storage, then empties the
// in-memory vector index so it stays coherent with SQLite — the same
// invariant every other knowledge mutation already keeps (see ADR-004). It
// never touches the OpenRouter config or the onboarding profile.
//
// Once the durable delete succeeds, a failure to clear the vector index is
// only logged, not returned: the caller (App.ResetLocalData) reloads the UI
// whenever this returns nil, and by that point the data is already
// irreversibly gone from SQLite. Surfacing an error here would leave the UI
// showing stale sessions/folders that no longer exist, which is worse than
// a briefly stale in-memory index that the next successful ReplaceAll (e.g.
// an import) will overwrite anyway.
func (s *Service) ResetLocalData(ctx context.Context) error {
	return s.clearContent(ctx, domainreset.ScopeContent, "reset_local_data")
}

// FactoryReset does what ResetLocalData does, also deletes the LLM usage
// history, then the onboarding profile and finally the OpenRouter key (only
// the key: the other config settings are preferences and stay), on disk and
// in the live LLM client. It first suspends the LLM calls and waits for the
// running ones to return, so none records usage after the delete. On success
// they stay suspended until the live key is gone; a failure after the content
// is erased is wrapped in ErrRegistrationNotErased, and they resume with the
// key still on disk — see
// specs/phases/phase-01-desktop-mvp/16-factory-reset.md.
func (s *Service) FactoryReset(ctx context.Context) error {
	suspendCtx, cancel := context.WithTimeout(ctx, waitTimeout)
	resume, err := s.llm.SuspendCalls(suspendCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("reset: stopping the running AI calls: %w", err)
	}
	// On a registration failure the calls resume with the old key on purpose:
	// it is still on disk, and the live client must match what Settings and
	// the key gate read from there.
	defer resume()

	if err := s.clearContent(ctx, domainreset.ScopeFactory, "factory_reset"); err != nil {
		return err
	}
	if err := s.profiles.Delete(); err != nil {
		return fmt.Errorf("%w: deleting the profile: %w", ErrRegistrationNotErased, err)
	}
	// A keychain that is locked must not keep the OpenRouter key in place, so
	// its failure is only returned at the end.
	remoteErr := s.disconnectRemote(ctx)
	if err := s.clearOpenRouterKey(); err != nil {
		return fmt.Errorf("%w: %w", ErrRegistrationNotErased, errors.Join(err, remoteErr))
	}
	s.llm.SetAPIKey("")
	if remoteErr != nil {
		return fmt.Errorf("%w: disconnecting google drive: %w", ErrRegistrationNotErased, remoteErr)
	}
	return nil
}

// disconnectRemote only logs an access that could not be revoked: nothing of
// it is left on this computer.
func (s *Service) disconnectRemote(ctx context.Context) error {
	if s.remote == nil {
		return nil
	}
	err := s.remote.Disconnect(ctx)
	if errors.Is(err, domainbackup.ErrNotRevoked) {
		oplog.Safe(s.logger).Warn("the google drive access could not be revoked", "operation", "factory_reset")
		return nil
	}
	return err
}

func (s *Service) clearContent(ctx context.Context, scope domainreset.Scope, operation string) error {
	// The reservation keeps an import from publishing its chunks into the
	// index between the delete and the ReplaceAll below.
	waitCtx, cancel := context.WithTimeout(ctx, waitTimeout)
	err := s.index.AwaitMutation(waitCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("reset: waiting for a running import to finish: %w", err)
	}
	defer s.index.EndMutation()

	if err := s.resetter.Reset(ctx, scope); err != nil {
		return fmt.Errorf("reset: clearing local storage: %w", err)
	}
	if err := s.vectorStore.ReplaceAll(ctx, nil); err != nil {
		oplog.Safe(s.logger).Warn("clearing the vector index failed", "operation", operation, "error", err)
	}
	return nil
}

// clearOpenRouterKey empties the key and writes the rest of the config back
// as it was. A config file that does not exist has no key to clear.
func (s *Service) clearOpenRouterKey() error {
	cfg, err := s.config.Load()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reset: reading the config: %w", err)
	}
	cfg.OpenRouterKey = ""
	if err := s.config.Save(cfg); err != nil {
		return fmt.Errorf("reset: clearing the OpenRouter key: %w", err)
	}
	return nil
}
