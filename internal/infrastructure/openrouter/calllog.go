package openrouter

import (
	"context"
	"errors"
	"log/slog"
	"time"

	domainllm "github.com/santaniello/athena/internal/domain/llm"
)

const providerName = "openrouter"

// callLog records the events of one provider call: its start, a credits fallback, and its end.
// It carries identifiers, the model, durations and token counts only — never a prompt, a
// response or the key.
type callLog struct {
	logger    *slog.Logger
	operation string
	sessionID string
	started   time.Time
}

// startCall records the INFO start event of a provider call.
func (c *Client) startCall(operation, sessionID, model string) *callLog {
	call := &callLog{logger: c.logger, operation: operation, sessionID: sessionID, started: time.Now()}
	call.logger.Info("provider request started", call.attrs("model", model)...)
	return call
}

// fallback records the switch to the free model after the account ran out of credits and returns
// the model the retry uses.
func (l *callLog) fallback(from string) string {
	l.logger.Warn("insufficient credits, retrying with the free fallback model",
		l.attrs("model", from, "fallback_model", domainllm.FreeFallbackModel)...)
	return domainllm.FreeFallbackModel
}

// finish records the INFO end event; status is always 200, the only one that ends a call well.
func (l *callLog) finish(model string, usage openRouterUsage) {
	l.logger.Info("provider request finished", l.attrs(
		"model", model, "status", 200, "duration_ms", l.elapsedMS(),
		"input_tokens", usage.PromptTokens, "output_tokens", usage.CompletionTokens,
	)...)
}

// fail records the ERROR end event, marking a timeout apart from other failures.
func (l *callLog) fail(err error) {
	l.logger.Error("provider request failed", l.attrs(
		"duration_ms", l.elapsedMS(), "timeout", errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errStreamStalled), "error", err,
	)...)
}

func (l *callLog) attrs(extra ...any) []any {
	attrs := []any{"provider", providerName, "operation", l.operation}
	if l.sessionID != "" {
		attrs = append(attrs, "session_id", l.sessionID)
	}
	return append(attrs, extra...)
}

func (l *callLog) elapsedMS() int64 { return time.Since(l.started).Milliseconds() }
