package study

import (
	"bytes"
	"context"
	"log/slog"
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
	out := logged.String()
	assert.Contains(t, out, "operation started")
	assert.Contains(t, out, "operation failed")
	assert.Contains(t, out, "operation=send_message")
	assert.Contains(t, out, "session_id=session-1")
	assert.Contains(t, out, "duration_ms=")
}
