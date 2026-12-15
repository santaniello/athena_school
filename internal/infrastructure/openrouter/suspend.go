package openrouter

import (
	"context"
	"sync"

	domainllm "github.com/santaniello/athena/internal/domain/llm"
)

// callTracker knows the calls running right now, so SuspendCalls can cancel
// them and wait for them to return.
type callTracker struct {
	mu        sync.Mutex
	suspended bool
	nextID    uint64
	running   map[uint64]context.CancelFunc
	// drained is closed when the last running call returns while calls are
	// suspended; nil when nobody waits.
	drained chan struct{}
}

// beginCall registers a call. It returns the context its HTTP request must run
// under, which SuspendCalls cancels, and the function to call once the call
// has returned, usage recording included.
func (c *Client) beginCall(ctx context.Context) (context.Context, func(), error) {
	t := &c.calls
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.suspended {
		return nil, nil, domainllm.ErrCallsSuspended
	}
	if t.running == nil {
		t.running = make(map[uint64]context.CancelFunc)
	}
	ctx, cancel := context.WithCancel(ctx)
	id := t.nextID
	t.nextID++
	t.running[id] = cancel
	return ctx, func() {
		cancel()
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.running, id)
		if len(t.running) == 0 && t.drained != nil {
			close(t.drained)
			t.drained = nil
		}
	}, nil
}

// SuspendCalls makes new Chat, ChatStream, Embeddings and EmbeddingsBatch
// calls fail with domainllm.ErrCallsSuspended, cancels the running ones and
// waits until they have returned. See domainllm.CallSuspender.
func (c *Client) SuspendCalls(ctx context.Context) (func(), error) {
	t := &c.calls
	t.mu.Lock()
	if t.suspended {
		t.mu.Unlock()
		return nil, domainllm.ErrCallsSuspended
	}
	t.suspended = true
	var drained chan struct{}
	if len(t.running) > 0 {
		drained = make(chan struct{})
		t.drained = drained
		for _, cancel := range t.running {
			cancel()
		}
	}
	t.mu.Unlock()

	var once sync.Once
	resume := func() {
		once.Do(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.suspended = false
			t.drained = nil
		})
	}
	if drained == nil {
		return resume, nil
	}
	select {
	case <-drained:
		return resume, nil
	case <-ctx.Done():
		resume()
		return nil, ctx.Err()
	}
}
