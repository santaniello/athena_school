package oplog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"runtime/pprof"
	"slices"
	"sync/atomic"
	"time"
)

// maxDumpBytes bounds the goroutine dump recorded by the first slow operation of a run.
const maxDumpBytes = 64 << 10

// Watchdog holds what the tracers of one run share: how long an operation may run before it is
// reported as slow, extra attributes (such as the database pool statistics) for that event, and
// the flag that keeps the goroutine dump to once per run.
type Watchdog struct {
	slowAfter time.Duration
	stats     func() []any
	dumped    atomic.Bool
}

// NewWatchdog creates the watchdog. A slowAfter of zero or less turns the slow-operation report
// off. stats, when not nil, supplies extra attributes for every slow-operation event.
func NewWatchdog(slowAfter time.Duration, stats func() []any) *Watchdog {
	return &Watchdog{slowAfter: slowAfter, stats: stats}
}

// TracerOption customizes a Tracer.
type TracerOption func(*Tracer)

// ExpectErrors makes the tracer record an operation that ends with an error expected reports as an
// INFO "rejected" instead of an ERROR "failed": a validation or state error is an answer to the
// user, not a failure of the application. A nil expected treats every error as a failure.
func ExpectErrors(expected func(error) bool) TracerOption {
	return func(t *Tracer) { t.expected = expected }
}

// Tracer returns a tracer that records the operations of one module in logger.
func (w *Watchdog) Tracer(logger *slog.Logger, options ...TracerOption) *Tracer {
	tracer := &Tracer{logger: Safe(logger), watchdog: w}
	for _, option := range options {
		option(tracer)
	}
	return tracer
}

// Tracer records the start and the end of operations, reports the ones that run too long and
// keeps goroutines from dying silently. It never cancels or alters an operation. A nil Tracer
// records nothing, so a service built without one still works.
type Tracer struct {
	logger   *slog.Logger
	watchdog *Watchdog
	expected func(error) bool
}

// Traced is embedded by services that trace their operations. The zero value traces nothing.
type Traced struct{ tracer *Tracer }

// SetTracer makes the service record its operations through tracer.
func (t *Traced) SetTracer(tracer *Tracer) { t.tracer = tracer }

// Tracer returns the service tracer, nil when none was set.
func (t *Traced) Tracer() *Tracer { return t.tracer }

// Begin records the INFO "started" event of an operation and returns the function that ends it,
// meant to be deferred with the address of the named error result:
//
//	defer s.Tracer().Begin("send_message", "session_id", id)(&err)
//
// The end is an INFO "finished", an INFO "cancelled" for a cancelled context, an INFO "rejected"
// for an expected error (see ExpectErrors) or an ERROR "failed", always with duration_ms. An operation that never ends leaves only its start event in
// the log, which is how a hang shows up. A panic is recorded as an ERROR with its stack and then
// continues unwinding.
func (t *Tracer) Begin(operation string, attrs ...any) func(err *error) {
	if t == nil {
		return func(*error) {}
	}
	attrs = append([]any{"operation", operation}, attrs...)
	started := time.Now()
	t.logger.Info("operation started", attrs...)
	stopSlow := t.watchSlow(started, attrs)
	return func(err *error) {
		stopSlow()
		if recovered := recover(); recovered != nil {
			t.logPanic(started, attrs, recovered)
			panic(recovered)
		}
		t.logEnd(started, attrs, err)
	}
}

func (t *Tracer) logEnd(started time.Time, attrs []any, err *error) {
	attrs = slices.Concat(attrs, []any{"duration_ms", time.Since(started).Milliseconds()})
	switch {
	case err == nil || *err == nil:
		t.logger.Info("operation finished", attrs...)
	case errors.Is(*err, context.Canceled):
		t.logger.Info("operation cancelled", attrs...)
	case t.expected != nil && t.expected(*err):
		t.logger.Info("operation rejected", slices.Concat(attrs, []any{"error", *err})...)
	default:
		t.logger.Error("operation failed", slices.Concat(attrs, []any{"error", *err})...)
	}
}

func (t *Tracer) logPanic(started time.Time, attrs []any, recovered any) {
	t.logger.Error("operation panicked", slices.Concat(attrs, []any{
		"duration_ms", time.Since(started).Milliseconds(),
		"panic", fmt.Sprint(recovered), "stack", string(debug.Stack())})...)
}

// Go runs fn in a new goroutine as an operation: it is traced like Begin, an error it returns is
// recorded as an ERROR "failed", and a panic is recorded as an ERROR with its stack instead of
// taking the application down without a word in the file. Without a tracer fn runs without a
// recover, so a panic is never hidden, and an error it returns goes to the default slog logger.
func (t *Tracer) Go(operation string, fn func() error, attrs ...any) {
	if t == nil {
		go func() {
			if err := fn(); err != nil {
				slog.Default().Error("operation failed", slices.Concat([]any{"operation", operation}, attrs, []any{"error", err})...)
			}
		}()
		return
	}
	go func() {
		var err error
		// Begin's end function records the panic and keeps it unwinding; this stops it here.
		defer func() { _ = recover() }()
		defer t.Begin(operation, attrs...)(&err)
		err = fn()
	}()
}

// watchSlow reports the operation once if it is still running after the slow threshold, and the
// goroutine dump the first time it happens in the run. The returned function stops the report:
// after it returns no report starts, and it never waits for one being written.
func (t *Tracer) watchSlow(started time.Time, attrs []any) func() {
	watchdog := t.watchdog
	if watchdog == nil || watchdog.slowAfter <= 0 {
		return func() {}
	}
	var settled atomic.Bool
	timer := time.AfterFunc(watchdog.slowAfter, func() {
		if !settled.CompareAndSwap(false, true) {
			return
		}
		slow := slices.Concat(attrs, []any{"elapsed_ms", time.Since(started).Milliseconds()})
		if watchdog.stats != nil {
			slow = append(slow, watchdog.stats()...)
		}
		t.logger.Warn("operation still running", slow...)
		if watchdog.dumped.CompareAndSwap(false, true) {
			t.logger.Warn("goroutine dump of the first slow operation", "dump", goroutineDump())
		}
	})
	return func() {
		settled.Store(true)
		timer.Stop()
	}
}

// goroutineDump returns the stacks of all goroutines, cut to maxDumpBytes.
func goroutineDump() string {
	var buffer bytes.Buffer
	profile := pprof.Lookup("goroutine")
	if profile == nil {
		return ""
	}
	if err := profile.WriteTo(&buffer, 2); err != nil {
		return "goroutine dump unavailable: " + err.Error()
	}
	if buffer.Len() > maxDumpBytes {
		return buffer.String()[:maxDumpBytes] + "\n…truncated"
	}
	return buffer.String()
}
