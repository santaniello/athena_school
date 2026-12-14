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

	"github.com/santaniello/athena/internal/application/oplog"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	"github.com/santaniello/athena/internal/domain/knowledge"
	domainprofile "github.com/santaniello/athena/internal/domain/profile"
	domainreset "github.com/santaniello/athena/internal/domain/reset"
)

// Service implements ResetLocalData and FactoryReset against a
// domainreset.Resetter, a knowledge.VectorStore, a domainprofile.Store and a
// domainconfig.Store.
type Service struct {
	resetter    domainreset.Resetter
	vectorStore knowledge.VectorStore
	profiles    domainprofile.Store
	config      domainconfig.Store
	logger      *slog.Logger
}

// NewService creates a Service backed by the given ports. profiles and
// config are only used by FactoryReset.
func NewService(
	resetter domainreset.Resetter,
	vectorStore knowledge.VectorStore,
	profiles domainprofile.Store,
	config domainconfig.Store,
	options ...Option,
) *Service {
	service := &Service{resetter: resetter, vectorStore: vectorStore, profiles: profiles, config: config}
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
// the key: the other config settings are preferences and stay). The order
// leaves a working install if a late step fails — see
// specs/phases/phase-01-desktop-mvp/16-factory-reset.md.
func (s *Service) FactoryReset(ctx context.Context) error {
	if err := s.clearContent(ctx, domainreset.ScopeFactory, "factory_reset"); err != nil {
		return err
	}
	if err := s.profiles.Delete(); err != nil {
		return fmt.Errorf("reset: deleting the profile: %w", err)
	}
	return s.clearOpenRouterKey()
}

func (s *Service) clearContent(ctx context.Context, scope domainreset.Scope, operation string) error {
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
