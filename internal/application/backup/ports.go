package backup

import (
	"context"
	"io"

	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
)

// IndexGuard reserves the knowledge index against the knowledge mutations
// (imports, deletions) while a restore replaces the database under them.
// Implemented by knowledge.IndexLoader.
type IndexGuard interface {
	AwaitMutation(ctx context.Context) error
	EndMutation()
}

// IndexRebuilder builds the in-memory vector index of the restored database
// and never keeps the one of the replaced database, not even on failure.
// Implemented by knowledge.IndexLoader.
type IndexRebuilder interface {
	Rebuild(ctx context.Context) domainknowledge.IndexStatus
}

// OperationSuspender cancels the running operations that change local data,
// waits until their last write is done and keeps new ones from working until
// the returned function is called. Implemented by opgate.Gate.
type OperationSuspender interface {
	SuspendOperations(ctx context.Context) (resume func(), err error)
}

// RemoteCopies uploads the new backups and downloads the remote ones.
// Implemented by RemoteService.
type RemoteCopies interface {
	// UploadNew uploads the local backup called name when the copy is on.
	UploadNew(ctx context.Context, name string) error
	Download(ctx context.Context, name string, dst io.Writer) error
}

// SettingsApplier publishes the stored preferences (model choices) to the
// running app. Implemented by settings.Service.
type SettingsApplier interface {
	ApplyStored() error
}
