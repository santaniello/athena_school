package oplog

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSafeGivenNilLoggerWhenLoggingThenDoesNotPanic(t *testing.T) {
	logger := Safe(nil)

	assert.NotPanics(t, func() { logger.Error("event", "error", "x") })
}

func TestSafeGivenLoggerWhenCalledThenReturnsSameLogger(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	assert.Same(t, logger, Safe(logger))
}
