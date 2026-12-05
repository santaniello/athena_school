package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainllm "github.com/santaniello/athena/internal/domain/llm"
	"github.com/santaniello/athena/internal/domain/llm/mocks"
)

func capturedLogger() (*slog.Logger, *bytes.Buffer) {
	var buffer bytes.Buffer
	return slog.New(slog.NewTextHandler(&buffer, nil)), &buffer
}

func TestClient_Chat_logsStartAndFinishWithoutPromptOrResponse(t *testing.T) {
	// Given a fake OpenRouter that answers a chat request and a logging client
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": "secret answer"}}},
			"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 15, "cost": 0.0012},
		})
	}))
	defer server.Close()
	recorder := mocks.NewMockUsageRecorder(t)
	recorder.EXPECT().Record(context.Background(), usageEntryMatcher("sess-1", "anthropic/claude-sonnet-4.5", 10, 15, 0.0012)).Return(nil).Once()
	logger, logged := capturedLogger()
	client := NewClient(server.URL, "sk-or-secret-key", recorder, WithLogger(logger))

	// When sending the request
	_, err := client.Chat(context.Background(), domainllm.ChatRequest{
		SessionID: "sess-1", Task: domainllm.TaskStudy,
		Messages: []domainllm.Message{{Role: "user", Content: "secret prompt"}},
	})

	// Then the file shows the start and the finish with provider, model, status, duration and tokens, and nothing sensitive
	require.NoError(t, err)
	out := logged.String()
	assert.Contains(t, out, "provider request started")
	assert.Contains(t, out, "provider request finished")
	assert.Contains(t, out, "provider=openrouter")
	assert.Contains(t, out, "model=anthropic/claude-sonnet-4.5")
	assert.Contains(t, out, "session_id=sess-1")
	assert.Contains(t, out, "status=200")
	assert.Contains(t, out, "duration_ms=")
	assert.Contains(t, out, "input_tokens=10")
	assert.Contains(t, out, "output_tokens=15")
	assert.NotContains(t, out, "secret prompt")
	assert.NotContains(t, out, "secret answer")
	assert.NotContains(t, out, "sk-or-secret-key")
}

func TestClient_Chat_logsTheFallbackWhenCreditsRunOut(t *testing.T) {
	// Given a provider that refuses the tier model for lack of credits
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if decodeRequestBody(t, r)["model"] != domainllm.FreeFallbackModel {
			w.WriteHeader(http.StatusPaymentRequired)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": "ok"}}}})
	}))
	defer server.Close()
	recorder := mocks.NewMockUsageRecorder(t)
	recorder.EXPECT().Record(context.Background(), usageEntryMatcher("sess-1", domainllm.FreeFallbackModel, 0, 0, 0)).Return(nil).Once()
	logger, logged := capturedLogger()
	client := NewClient(server.URL, "sk-or-valid", recorder, WithLogger(logger))

	// When sending a premium request
	_, err := client.Chat(context.Background(), domainllm.ChatRequest{SessionID: "sess-1", Task: domainllm.TaskInterviewEvaluation})

	// Then the fallback is a WARN naming both models, and the call finishes with the fallback model
	require.NoError(t, err)
	out := logged.String()
	assert.Contains(t, out, "level=WARN")
	assert.Contains(t, out, "fallback_model="+domainllm.FreeFallbackModel)
	assert.Contains(t, out, "model=anthropic/claude-opus-4.5")
}

func TestClient_Chat_logsAnErrorWithTheDurationWhenTheProviderFails(t *testing.T) {
	// Given a provider that fails
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	logger, logged := capturedLogger()
	client := NewClient(server.URL, "sk-or-valid", mocks.NewMockUsageRecorder(t), WithLogger(logger))

	// When sending a request
	_, err := client.Chat(context.Background(), domainllm.ChatRequest{SessionID: "sess-1", Task: domainllm.TaskStudy})

	// Then the end event is an ERROR with the cause and the duration, and there is no finish event
	require.Error(t, err)
	out := logged.String()
	assert.Contains(t, out, "level=ERROR")
	assert.Contains(t, out, "provider request failed")
	assert.Contains(t, out, "status 500")
	assert.Contains(t, out, "duration_ms=")
	assert.Contains(t, out, "timeout=false")
	assert.NotContains(t, out, "provider request finished")
}

func TestClient_Chat_marksATimeoutInTheFailedEvent(t *testing.T) {
	// Given a provider slower than the context deadline
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	logger, logged := capturedLogger()
	client := NewClient(server.URL, "sk-or-valid", mocks.NewMockUsageRecorder(t), WithLogger(logger))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	// When sending a request
	_, err := client.Chat(ctx, domainllm.ChatRequest{Task: domainllm.TaskStudy})

	// Then the failure is flagged as a timeout
	require.Error(t, err)
	assert.Contains(t, logged.String(), "timeout=true")
}

func TestClient_EmbeddingsBatch_whenTheResultCountIsWrong_logsOnlyTheFailure(t *testing.T) {
	// Given a provider answering fewer embeddings than inputs
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"embedding": []float64{1}}}})
	}))
	defer server.Close()
	recorder := mocks.NewMockUsageRecorder(t)
	recorder.EXPECT().Record(context.Background(), usageEntryMatcher("sess-1", domainllm.EmbeddingModel, 0, 0, 0)).Return(nil).Once()
	logger, logged := capturedLogger()
	client := NewClient(server.URL, "sk-or-valid", recorder, WithLogger(logger))

	// When requesting two embeddings
	_, err := client.EmbeddingsBatch(context.Background(), domainllm.EmbeddingBatchRequest{SessionID: "sess-1", Inputs: []string{"a", "b"}})

	// Then the call failed, and the file has a failure and no finish
	require.Error(t, err)
	assert.Contains(t, logged.String(), "provider request failed")
	assert.NotContains(t, logged.String(), "provider request finished")
}

func TestClient_ChatStream_whenTheStreamStalls_marksATimeout(t *testing.T) {
	// Given a provider that sends the headers and then goes quiet
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-release
	}))
	defer server.Close()
	defer close(release)
	logger, logged := capturedLogger()
	client := NewClient(server.URL, "sk-or-valid", mocks.NewMockUsageRecorder(t), WithLogger(logger))
	client.streamIdleTimeout = 30 * time.Millisecond

	// When streaming
	_, err := client.ChatStream(context.Background(), domainllm.ChatRequest{Task: domainllm.TaskStudy}, func(string) error { return nil })

	// Then the failure is a timeout, not a manual cancellation
	require.Error(t, err)
	assert.Contains(t, logged.String(), "timeout=true")
}

func TestClient_Chat_whenTheLoggerIsNil_doesNotPanic(t *testing.T) {
	// Given a fake OpenRouter and a client given a nil logger
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": "ok"}}},
			"usage":   map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "cost": 0.0},
		})
	}))
	defer server.Close()
	recorder := mocks.NewMockUsageRecorder(t)
	recorder.EXPECT().Record(context.Background(), usageEntryMatcher("sess-1", "anthropic/claude-sonnet-4.5", 1, 1, 0.0)).Return(nil).Once()
	client := NewClient(server.URL, "key", recorder, WithLogger(nil))

	// When sending a request
	send := func() {
		_, err := client.Chat(context.Background(), domainllm.ChatRequest{
			SessionID: "sess-1", Task: domainllm.TaskStudy,
			Messages: []domainllm.Message{{Role: "user", Content: "hi"}},
		})
		require.NoError(t, err)
	}

	// Then the client keeps its discarding logger instead of panicking
	assert.NotPanics(t, send)
}
