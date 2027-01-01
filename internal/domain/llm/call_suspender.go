package llm

import (
	"context"
	"errors"
)

// ErrCallsSuspended is returned by a Provider call started while its calls
// are suspended, e.g. during a factory reset.
var ErrCallsSuspended = errors.New("llm calls are suspended")

// CallSuspender is implemented by Provider adapters that can stop every LLM
// call at once. The factory reset suspends calls before it deletes the usage
// history, so no call still running records usage after the delete. See
// specs/phases/phase-01-desktop-mvp/16-factory-reset.md.
type CallSuspender interface {
	// SuspendCalls makes new calls fail with ErrCallsSuspended, cancels the
	// running ones and waits until all of them have returned, usage recording
	// included. resume lets calls run again. When ctx ends before the running
	// calls have returned, calls are resumed and ctx's error is returned.
	SuspendCalls(ctx context.Context) (resume func(), err error)
}
