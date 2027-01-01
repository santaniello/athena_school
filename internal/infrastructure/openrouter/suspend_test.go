package openrouter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	domainllm "github.com/santaniello/athena/internal/domain/llm"
	"github.com/santaniello/athena/internal/domain/llm/mocks"
)

var studyChat = domainllm.ChatRequest{
	Task:     domainllm.TaskStudy,
	Messages: []domainllm.Message{{Role: "user", Content: "hi"}},
}

// hangingServer answers nothing until the test ends; started receives a value
// once each request has arrived.
func hangingServer(t *testing.T) (server *httptest.Server, started chan struct{}) {
	t.Helper()
	started = make(chan struct{}, 4)
	release := make(chan struct{})
	server = httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	// Cleanups run last-in first-out: release the handlers, then close.
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	return server, started
}

func TestClient_SuspendCalls_cancelsTheRunningCallAndWaitsForIt(t *testing.T) {
	// Given a chat call stuck waiting for the provider
	server, started := hangingServer(t)
	client := NewClient(server.URL, "sk-or-valid", mocks.NewMockUsageRecorder(t))
	returned := make(chan error, 1)
	go func() {
		_, err := client.Chat(context.Background(), studyChat)
		returned <- err
	}()
	<-started

	// When suspending the calls
	resume, err := client.SuspendCalls(context.Background())

	// Then no call is still registered once it returns, and the running call
	// ends cancelled without recording usage (the recorder mock has no
	// expectation)
	require.NoError(t, err)
	defer resume()
	assert.Equal(t, 0, client.runningCalls())
	select {
	case callErr := <-returned:
		assert.ErrorIs(t, callErr, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled call never returned")
	}
}

func TestClient_SuspendCalls_rejectsNewCallsUntilResumed(t *testing.T) {
	// Given a client whose calls are suspended
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": "ok"}}},
		}))
	}))
	defer server.Close()
	recorder := mocks.NewMockUsageRecorder(t)
	client := NewClient(server.URL, "sk-or-valid", recorder)
	resume, err := client.SuspendCalls(context.Background())
	require.NoError(t, err)

	// When calling while suspended
	_, chatErr := client.Chat(context.Background(), studyChat)
	_, streamErr := client.ChatStream(context.Background(), studyChat, func(string) error { return nil })
	_, embedErr := client.Embeddings(context.Background(), domainllm.EmbeddingRequest{Input: "x"})
	_, batchErr := client.EmbeddingsBatch(context.Background(), domainllm.EmbeddingBatchRequest{Inputs: []string{"x"}})

	// Then every call is rejected
	assert.ErrorIs(t, chatErr, domainllm.ErrCallsSuspended)
	assert.ErrorIs(t, streamErr, domainllm.ErrCallsSuspended)
	assert.ErrorIs(t, embedErr, domainllm.ErrCallsSuspended)
	assert.ErrorIs(t, batchErr, domainllm.ErrCallsSuspended)

	// And once resumed, calls run again
	recorder.EXPECT().Record(mock.Anything, usageEntryMatcher("", "anthropic/claude-sonnet-4.5", 0, 0, 0)).Return(nil).Maybe()
	resume()
	_, err = client.Chat(context.Background(), studyChat)
	assert.NoError(t, err)
}

func TestClient_SuspendCalls_isRejectedWhileAlreadySuspended(t *testing.T) {
	// Given a client whose calls are suspended
	client := NewClient("http://unused", "sk-or-valid", mocks.NewMockUsageRecorder(t))
	resume, err := client.SuspendCalls(context.Background())
	require.NoError(t, err)
	defer resume()

	// When suspending again
	_, err = client.SuspendCalls(context.Background())

	// Then it is rejected
	assert.ErrorIs(t, err, domainllm.ErrCallsSuspended)
}

func TestClient_SuspendCalls_givesUpAndResumesWhenTheRunningCallsDoNotReturnInTime(t *testing.T) {
	// Given a running call whose usage recording blocks after the response
	recordStarted := make(chan struct{})
	releaseRecord := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": "ok"}}},
		}))
	}))
	defer server.Close()
	recorder := mocks.NewMockUsageRecorder(t)
	recorder.EXPECT().Record(mock.Anything, usageEntryMatcher("", "anthropic/claude-sonnet-4.5", 0, 0, 0)).
		RunAndReturn(func(context.Context, domainllm.UsageEntry) error {
			close(recordStarted)
			<-releaseRecord
			return nil
		}).Once()
	client := NewClient(server.URL, "sk-or-valid", recorder)
	returned := make(chan error, 1)
	go func() {
		_, chatErr := client.Chat(context.Background(), studyChat)
		returned <- chatErr
	}()
	<-recordStarted

	// When suspending with a deadline that passes first
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := client.SuspendCalls(ctx)

	// Then it reports the deadline and calls are no longer suspended
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	close(releaseRecord)
	assert.NoError(t, <-returned)
	resume, err := client.SuspendCalls(context.Background())
	require.NoError(t, err)
	resume()
}

// runningCalls reports how many calls are registered right now.
func (c *Client) runningCalls() int {
	c.calls.mu.Lock()
	defer c.calls.mu.Unlock()
	return len(c.calls.running)
}
