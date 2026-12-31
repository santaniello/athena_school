// Package opgate tracks the operations that change local data, from their
// start to their last write, so a backup restore can stop them and wait for
// them before it replaces the database. See
// specs/phases/phase-01-desktop-mvp/17-backup.md.
package opgate

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrSuspended is the cancellation cause of the operations stopped by a
// suspension and of the ones that begin during it.
var ErrSuspended = errors.New("a backup is being restored, try again when it finishes")

// Gate lets operations through until it is suspended. The zero value is not
// usable; create one with New.
type Gate struct {
	mu        sync.Mutex
	suspended bool
	running   int
	// ctx is shared by every operation begun since the last resume; nil until
	// the first one begins.
	ctx    context.Context
	cancel context.CancelCauseFunc
	// drained is closed, and replaced, whenever running reaches zero.
	drained chan struct{}
}

// New creates a Gate that lets operations through.
func New() *Gate {
	return &Gate{drained: make(chan struct{})}
}

// Begin registers an operation. It returns the context the operation must run
// under and the function to call once it has returned, its writes included.
// While the gate is suspended the context is already cancelled. parent must be
// the application-lifetime context: the returned one is shared by the
// operations and is not cancelled when the operation ends, so work it leaves
// in the background goes on until a suspension stops it.
func (g *Gate) Begin(parent context.Context) (context.Context, func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ctx == nil {
		g.ctx, g.cancel = context.WithCancelCause(parent)
	}
	if g.suspended {
		g.cancel(ErrSuspended)
		return g.ctx, func() {}
	}
	g.running++
	return g.ctx, sync.OnceFunc(g.end)
}

func (g *Gate) end() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.running--
	if g.running == 0 {
		close(g.drained)
		g.drained = make(chan struct{})
	}
}

// SuspendOperations cancels the running operations, waits until they have
// returned and makes the ones that begin meanwhile start cancelled, until the
// returned function is called. If ctx ends first it gives up, lets operations
// through again and returns ctx's error.
func (g *Gate) SuspendOperations(ctx context.Context) (func(), error) {
	g.mu.Lock()
	if g.suspended {
		g.mu.Unlock()
		return nil, ErrSuspended
	}
	g.suspended = true
	if g.cancel != nil {
		g.cancel(ErrSuspended)
	}
	running, drained := g.running, g.drained
	g.mu.Unlock()

	resume := sync.OnceFunc(g.resume)
	if running == 0 {
		return resume, nil
	}
	select {
	case <-drained:
		return resume, nil
	case <-ctx.Done():
		resume()
		return nil, fmt.Errorf("waiting for the running operations: %w", ctx.Err())
	}
}

func (g *Gate) resume() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.suspended = false
	g.ctx, g.cancel = nil, nil
}
