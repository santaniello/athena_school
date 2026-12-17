package backup

import (
	"context"

	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
)

// IndexGuard reserves the knowledge index against the knowledge mutations
// (imports, deletions) while a restore replaces the database under them.
// Implemented by knowledge.IndexLoader.
type IndexGuard interface {
	AwaitMutation(ctx context.Context) error
	EndMutation()
}

// IndexReloader rebuilds the in-memory vector index from the database.
// Implemented by knowledge.IndexLoader.
type IndexReloader interface {
	Retry(ctx context.Context) domainknowledge.IndexStatus
}

// SettingsApplier publishes the stored preferences (model choices) to the
// running app. Implemented by settings.Service.
type SettingsApplier interface {
	ApplyStored() error
}
