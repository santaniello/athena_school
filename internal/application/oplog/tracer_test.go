package oplog

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// safeBuffer is a buffer several goroutines can write to and the test can read.
type safeBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func capture() (*slog.Logger, *safeBuffer) {
	var buffer safeBuffer
	return slog.New(slog.NewTextHandler(&buffer, nil)), &buffer
}

func run(tracer *Tracer, fn func() error) (err error) {
	defer tracer.Begin("send_message", "session_id", "s-1")(&err)
	return fn()
}

func TestBegin_whenTheOperationSucceeds_recordsStartAndFinishWithTheDuration(t *testing.T) {
	// Given a tracer
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)

	// When an operation succeeds
	err := run(tracer, func() error { return nil })

	// Then both events carry the operation and the identifier, the end also the duration
	require.NoError(t, err)
	out := logged.String()
	assert.Contains(t, out, "operation started")
	assert.Contains(t, out, "operation finished")
	assert.Equal(t, 2, strings.Count(out, "operation=send_message"))
	assert.Equal(t, 2, strings.Count(out, "session_id=s-1"))
	assert.Equal(t, 1, strings.Count(out, "duration_ms="))
	assert.NotContains(t, out, "level=ERROR")
}

func TestBegin_whenTheOperationFails_recordsAnErrorWithTheCause(t *testing.T) {
	// Given a tracer
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)

	// When an operation fails
	err := run(tracer, func() error { return errors.New("disk full") })

	// Then the end is an ERROR "failed" with the cause and the duration, and the error is untouched
	require.EqualError(t, err, "disk full")
	out := logged.String()
	assert.Contains(t, out, "level=ERROR")
	assert.Contains(t, out, "operation failed")
	assert.Contains(t, out, `error="disk full"`)
	assert.Contains(t, out, "duration_ms=")
	assert.NotContains(t, out, "operation finished")
}

func TestBegin_whenTheErrorIsExpected_recordsAnInfoRejection(t *testing.T) {
	// Given a tracer that expects a validation error
	logger, logged := capture()
	invalid := errors.New("invalid input")
	tracer := NewWatchdog(0, nil).Tracer(logger, ExpectErrors(func(err error) bool { return errors.Is(err, invalid) }))

	// When an operation ends with that error
	err := run(tracer, func() error { return invalid })

	// Then the end is an INFO rejection with the cause, never an ERROR
	require.ErrorIs(t, err, invalid)
	out := logged.String()
	assert.Contains(t, out, "operation rejected")
	assert.Contains(t, out, "error=\"invalid input\"")
	assert.NotContains(t, out, "level=ERROR")
}

func TestBegin_whenTheErrorIsNotExpected_stillRecordsAFailure(t *testing.T) {
	// Given a tracer that expects only a validation error
	logger, logged := capture()
	invalid := errors.New("invalid input")
	tracer := NewWatchdog(0, nil).Tracer(logger, ExpectErrors(func(err error) bool { return errors.Is(err, invalid) }))

	// When an operation ends with another error
	err := run(tracer, func() error { return errors.New("provider down") })

	// Then the end is an ERROR failure
	require.Error(t, err)
	assert.Contains(t, logged.String(), "level=ERROR")
	assert.Contains(t, logged.String(), "operation failed")
}

func TestBegin_whenTheSlowReportIsBeingWritten_endingDoesNotWaitForIt(t *testing.T) {
	// Given a tracer whose slow report blocks while gathering its stats
	logger, _ := capture()
	gathering := make(chan struct{})
	release := make(chan struct{})
	watchdog := NewWatchdog(time.Millisecond, func() []any {
		close(gathering)
		<-release
		return nil
	})
	tracer := watchdog.Tracer(logger)
	defer close(release)

	// When the operation ends while its slow report is being written
	ended := make(chan struct{})
	go func() {
		_ = run(tracer, func() error {
			<-gathering
			return nil
		})
		close(ended)
	}()

	// Then the end returns without waiting for the report
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("ending the operation waited for the slow report")
	}
}

func TestBegin_whenTheContextIsCancelled_recordsAnInfoNotAnError(t *testing.T) {
	// Given a tracer
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)

	// When an operation is cancelled
	_ = run(tracer, func() error { return context.Canceled })

	// Then it is recorded as cancelled at INFO
	out := logged.String()
	assert.Contains(t, out, "operation cancelled")
	assert.NotContains(t, out, "level=ERROR")
}

func TestBegin_whenTheOperationBlocks_onlyTheStartEventExists(t *testing.T) {
	// Given a tracer and an operation that has not returned
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)
	release := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = run(tracer, func() error { <-release; return nil })
	}()

	// When time passes while it blocks
	time.Sleep(50 * time.Millisecond)
	out := logged.String()

	// Then only the start event is in the file, which is how a hang shows up
	assert.Contains(t, out, "operation started")
	assert.NotContains(t, out, "operation finished")
	assert.NotContains(t, out, "operation failed")
	close(release)
	<-finished
}

func TestBegin_whenTheOperationIsSlow_warnsOnceWithTheElapsedTimeAndStats(t *testing.T) {
	// Given a short slow threshold and pool stats
	logger, logged := capture()
	tracer := NewWatchdog(20*time.Millisecond, func() []any { return []any{"in_use", 1} }).Tracer(logger)

	// When an operation runs past the threshold and then ends
	err := run(tracer, func() error { time.Sleep(120 * time.Millisecond); return nil })

	// Then exactly one WARN names the operation, the identifier, the elapsed time and the stats,
	// and the operation was not altered
	require.NoError(t, err)
	out := logged.String()
	assert.Equal(t, 1, strings.Count(out, "operation still running"))
	assert.Contains(t, out, "level=WARN")
	assert.Contains(t, out, "elapsed_ms=")
	assert.Contains(t, out, "in_use=1")
	assert.Contains(t, out, "operation finished")
}

func TestBegin_whenTheOperationIsFast_writesNoWarning(t *testing.T) {
	// Given a threshold much longer than the operation
	logger, logged := capture()
	tracer := NewWatchdog(time.Second, nil).Tracer(logger)

	// When it ends quickly
	_ = run(tracer, func() error { return nil })
	time.Sleep(30 * time.Millisecond)

	// Then nothing slow is recorded
	assert.NotContains(t, logged.String(), "level=WARN")
}

func TestBegin_whenTheThresholdIsZero_neverReportsASlowOperation(t *testing.T) {
	// Given a watchdog whose slow-operation report is off
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)

	// When an operation takes a while
	_ = run(tracer, func() error { time.Sleep(30 * time.Millisecond); return nil })

	// Then nothing slow is recorded
	assert.NotContains(t, logged.String(), "level=WARN")
}

func TestBegin_whenSeveralOperationsAreSlow_theGoroutineDumpIsWrittenOnce(t *testing.T) {
	// Given two tracers of one watchdog
	logger, logged := capture()
	watchdog := NewWatchdog(10*time.Millisecond, nil)
	first, second := watchdog.Tracer(logger), watchdog.Tracer(logger)

	// When two operations run past the threshold
	_ = run(first, func() error { time.Sleep(60 * time.Millisecond); return nil })
	_ = run(second, func() error { time.Sleep(60 * time.Millisecond); return nil })

	// Then both are reported, and the dump, with stacks, is written once and truncated
	out := logged.String()
	assert.Equal(t, 2, strings.Count(out, "operation still running"))
	assert.Equal(t, 1, strings.Count(out, "goroutine dump of the first slow operation"))
	assert.Contains(t, out, "[running]")
	assert.LessOrEqual(t, len(out), 3*maxDumpBytes)
}

func TestBegin_whenTheTracerIsNil_doesNothing(t *testing.T) {
	// Given no tracer
	var tracer *Tracer

	// When tracing an operation
	err := run(tracer, func() error { return nil })

	// Then it just runs
	assert.NoError(t, err)
}

func TestBegin_whenTheOperationPanics_recordsTheStackAndKeepsPanicking(t *testing.T) {
	// Given a tracer
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)

	// When the operation panics
	assert.PanicsWithValue(t, "boom", func() {
		_ = run(tracer, func() error { panic("boom") })
	})

	// Then the panic is an ERROR with its stack
	out := logged.String()
	assert.Contains(t, out, "operation panicked")
	assert.Contains(t, out, "panic=boom")
	assert.Contains(t, out, "stack=")
}

func TestGo_whenTheGoroutinePanics_logsTheStackAndTheProcessSurvives(t *testing.T) {
	// Given a tracer
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)

	// When a goroutine started through it panics
	tracer.Go("stream_reply", func() error { panic("boom") }, "session_id", "s-1")

	// Then the file has the start, an ERROR with the stack and the identifier
	require.Eventually(t, func() bool {
		return strings.Contains(logged.String(), "operation panicked")
	}, 2*time.Second, 5*time.Millisecond)
	out := logged.String()
	assert.Contains(t, out, "operation started")
	assert.Contains(t, out, "level=ERROR")
	assert.Contains(t, out, "session_id=s-1")
	assert.Contains(t, out, "stack=")
	assert.Equal(t, 1, strings.Count(out, "operation panicked"))
}

func TestGo_whenTheGoroutineSucceeds_recordsStartAndFinish(t *testing.T) {
	// Given a tracer
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)

	// When a goroutine runs to the end
	tracer.Go("index", func() error { return nil })

	// Then it is finished in the log
	require.Eventually(t, func() bool {
		return strings.Contains(logged.String(), "operation finished")
	}, 2*time.Second, 5*time.Millisecond)
}

func TestGo_whenTheFunctionReturnsAnError_recordsAFailedOperation(t *testing.T) {
	// Given a tracer
	logger, logged := capture()
	tracer := NewWatchdog(0, nil).Tracer(logger)

	// When a goroutine returns an error
	tracer.Go("index", func() error { return errors.New("disk full") })

	// Then the end is an ERROR "failed", not "finished"
	require.Eventually(t, func() bool { return strings.Contains(logged.String(), "operation failed") }, 2*time.Second, 5*time.Millisecond)
	assert.NotContains(t, logged.String(), "operation finished")
}

func TestGo_whenTheTracerIsNilAndTheFunctionFails_logsTheErrorToTheDefaultLogger(t *testing.T) {
	// Given no tracer and a default logger the test can read
	var tracer *Tracer
	logger, logged := capture()
	previous := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(previous) })
	done := make(chan struct{})

	// When the goroutine returns an error
	tracer.Go("resolve_context_length", func() error {
		defer close(done)
		return errors.New("provider down")
	}, "session_id", "s-1")

	// Then the error is an ERROR in the default logger, with the operation and its attributes
	<-done
	require.Eventually(t, func() bool { return strings.Contains(logged.String(), "operation failed") }, 2*time.Second, 5*time.Millisecond)
	out := logged.String()
	assert.Contains(t, out, "level=ERROR")
	assert.Contains(t, out, "operation=resolve_context_length")
	assert.Contains(t, out, "session_id=s-1")
	assert.Contains(t, out, "error=\"provider down\"")
}

func TestGo_whenTheTracerIsNil_runsTheFunction(t *testing.T) {
	// Given no tracer
	var tracer *Tracer
	done := make(chan struct{})

	// When starting a goroutine through it
	tracer.Go("index", func() error { close(done); return nil })

	// Then the function runs
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the function did not run")
	}
}
