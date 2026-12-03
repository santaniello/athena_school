package study

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/application/oplog"
)

func TestSendMessage_recordsTheStartAndTheFailureWithTheSessionID(t *testing.T) {
	// Given a service with a tracer
	var logged bytes.Buffer
	service := &Service{}
	service.SetTracer(oplog.NewWatchdog(0, nil).Tracer(slog.New(slog.NewTextHandler(&logged, nil))))

	// When a message with an invalid source mode is sent
	err := service.SendMessage(context.Background(), "session-1", "Go", "hello", "bogus", nil, nil, nil, nil)

	// Then the file has the start and the failure, both naming the operation and the session
	require.Error(t, err)
	lines := strings.Split(strings.TrimSpace(logged.String()), "\n")
	require.Len(t, lines, 2)
	for _, line := range lines {
		assert.Contains(t, line, "operation=send_message")
		assert.Contains(t, line, "session_id=session-1")
	}
	assert.Contains(t, lines[0], "operation started")
	assert.Contains(t, lines[1], "operation failed")
	assert.Contains(t, lines[1], "duration_ms=")
}
