package desktop

import (
	"context"
	"sync"
)

// generationSlot lets one generation run at a time and be cancelled.
type generationSlot struct {
	mu       sync.Mutex
	cancelFn context.CancelFunc
	subject  string // what the running generation is for, e.g. a canonical problem id; empty when it has none
}

// begin reserves the slot. It returns the context the generation runs under and
// the function that frees the slot, or false when a generation already runs.
func (s *generationSlot) begin(parent context.Context) (context.Context, func(), bool) {
	return s.beginFor(parent, "")
}

// beginFor reserves the slot for a generation about subject, which busyWith
// reports while it runs.
func (s *generationSlot) beginFor(parent context.Context, subject string) (context.Context, func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelFn != nil {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancelFn = cancel
	s.subject = subject
	return ctx, func() {
		cancel()
		s.mu.Lock()
		s.cancelFn = nil
		s.subject = ""
		s.mu.Unlock()
	}, true
}

// cancel stops the running generation, if any.
func (s *generationSlot) cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelFn != nil {
		s.cancelFn()
	}
}

// busyWith reports whether the running generation is about the subject. An
// empty subject is never busy.
func (s *generationSlot) busyWith(subject string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancelFn != nil && subject != "" && s.subject == subject
}
