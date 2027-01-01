// Package reset holds the port for permanently clearing locally-stored
// study and knowledge data. See
// specs/phases/phase-01-desktop-mvp/13-reset-local-data.md and
// specs/phases/phase-01-desktop-mvp/16-factory-reset.md.
package reset

import "context"

// Scope says how much a reset deletes from local storage.
type Scope int

const (
	// ScopeContent deletes every study session, message, folder and
	// knowledge-domain row, and keeps the LLM usage history.
	ScopeContent Scope = iota
	// ScopeFactory deletes what ScopeContent does and also the LLM usage
	// history.
	ScopeFactory
)

// Resetter permanently deletes the locally-stored study content (sessions,
// messages, folders and the knowledge, Architecture Lab, quiz, mind map and
// study plan rows) and, for ScopeFactory, the usage history too. It never
// touches the OpenRouter config or the onboarding profile: those files are
// the application layer's concern. Implemented by
// internal/infrastructure/sqlite.
type Resetter interface {
	Reset(ctx context.Context, scope Scope) error
}
