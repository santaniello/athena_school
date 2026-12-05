package oplog

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSafeGivenNilLoggerWhenLoggingThenDoesNotPanic(t *testing.T) {
	// Given no logger
	var missing *slog.Logger

	// When it is made safe and an event is logged through it
	logEvent := func() { Safe(missing).Error("event", "error", "x") }

	// Then logging does not panic
	assert.NotPanics(t, logEvent)
}

func TestSafeGivenLoggerWhenCalledThenReturnsSameLogger(t *testing.T) {
	// Given a logger
	logger := slog.New(slog.DiscardHandler)

	// When it is made safe
	safe := Safe(logger)

	// Then the same logger comes back
	assert.Same(t, logger, safe)
}
