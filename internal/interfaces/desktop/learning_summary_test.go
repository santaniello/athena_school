package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstudy "github.com/santaniello/athena/internal/domain/study"
)

var learningSummaryTime = time.Date(2026, 12, 13, 9, 30, 0, 0, time.UTC)

func storedLearningSummary() domainstudy.LearningSummary {
	return domainstudy.LearningSummary{
		SessionID: "session-1", Content: "## Concepts learned\n- LRU", Model: "anthropic/x", Language: "en",
		Fingerprint: "f", CreatedAt: learningSummaryTime,
	}
}

func storedLearningSummaryDTO() *LearningSummaryDTO {
	return &LearningSummaryDTO{
		Content: "## Concepts learned\n- LRU", Model: "anthropic/x", Language: "en", CreatedAt: "2026-12-13T09:30:00Z",
	}
}

type fakeLearningSummaries struct {
	view      domainstudy.LearningSummaryView
	summary   domainstudy.LearningSummary
	err       error
	sessionID string
	started   chan struct{} // when set, Generate blocks until cancelled
}

func (f *fakeLearningSummaries) GetLearningSummary(_ context.Context, sessionID string) (domainstudy.LearningSummaryView, error) {
	f.sessionID = sessionID
	return f.view, f.err
}

func (f *fakeLearningSummaries) GenerateLearningSummary(ctx context.Context, sessionID string) (domainstudy.LearningSummary, error) {
	f.sessionID = sessionID
	if f.started != nil {
		close(f.started)
		<-ctx.Done()
		return domainstudy.LearningSummary{}, fmt.Errorf("generating: %w", ctx.Err())
	}
	return f.summary, f.err
}

func newLearningSummaryApp(useCases learningSummaryUseCases) (*App, *[]emittedEvent) {
	app := newMindMapTestApp(WithLearningSummaryService(useCases))
	var emitted []emittedEvent
	app.emit = func(_ context.Context, name string, data ...interface{}) {
		emitted = append(emitted, emittedEvent{name: name, data: data})
	}
	return app, &emitted
}

func learningSummaryCodeOf(t *testing.T, err error) LearningSummaryError {
	t.Helper()
	require.Error(t, err)
	var coded LearningSummaryError
	require.NoError(t, json.Unmarshal([]byte(err.Error()), &coded))
	return coded
}

func TestApp_GetLearningSummary_returnsTheStoredSummaryAndItsStaleFlag(t *testing.T) {
	// Given a stored summary that is stale
	stored := storedLearningSummary()
	useCases := &fakeLearningSummaries{view: domainstudy.LearningSummaryView{Current: &stored, Stale: true}}
	app, _ := newLearningSummaryApp(useCases)

	// When the frontend reads it
	got, err := app.GetLearningSummary(" session-1 ")

	// Then
	require.NoError(t, err)
	assert.Equal(t, LearningSummaryStateDTO{Summary: storedLearningSummaryDTO(), Stale: true}, got)
	assert.Equal(t, "session-1", useCases.sessionID)
}

func TestApp_GetLearningSummary_returnsNoSummary_whenNoneWasGenerated(t *testing.T) {
	// Given
	app, _ := newLearningSummaryApp(&fakeLearningSummaries{})

	// When
	got, err := app.GetLearningSummary("session-1")

	// Then
	require.NoError(t, err)
	assert.Equal(t, LearningSummaryStateDTO{}, got)
}

func TestApp_GenerateLearningSummary_returnsTheNewSummaryAndAnnouncesTheEnd(t *testing.T) {
	// Given
	useCases := &fakeLearningSummaries{summary: storedLearningSummary()}
	app, emitted := newLearningSummaryApp(useCases)

	// When
	got, err := app.GenerateLearningSummary(" session-1 ")

	// Then
	require.NoError(t, err)
	assert.Equal(t, LearningSummaryStateDTO{Summary: storedLearningSummaryDTO()}, got)
	assert.Equal(t, "session-1", useCases.sessionID)
	require.Len(t, *emitted, 1)
	assert.Equal(t, eventLearningSummaryFinished, (*emitted)[0].name)
	assert.Equal(t, []interface{}{LearningSummaryFinishedEvent{SessionID: "session-1"}}, (*emitted)[0].data)
}

func TestApp_GenerateLearningSummary_announcesTheEndOfAFailedGenerationToo(t *testing.T) {
	// Given
	app, emitted := newLearningSummaryApp(&fakeLearningSummaries{err: domainstudy.ErrInvalidLearningSummary})

	// When
	_, err := app.GenerateLearningSummary("session-1")

	// Then
	assert.Equal(t, learningSummaryCodeInvalidGeneration, learningSummaryCodeOf(t, err).Code)
	require.Len(t, *emitted, 1)
	assert.Equal(t, eventLearningSummaryFinished, (*emitted)[0].name)
}

func TestApp_learningSummary_refusesABlankSessionID(t *testing.T) {
	app, _ := newLearningSummaryApp(&fakeLearningSummaries{})

	_, getErr := app.GetLearningSummary("  ")
	_, generateErr := app.GenerateLearningSummary("")

	assert.Equal(t, learningSummaryCodeInvalidInput, learningSummaryCodeOf(t, getErr).Code)
	assert.Equal(t, learningSummaryCodeInvalidInput, learningSummaryCodeOf(t, generateErr).Code)
}

func TestApp_learningSummary_isUnavailable_whenNotWired(t *testing.T) {
	app := newMindMapTestApp()

	_, getErr := app.GetLearningSummary("session-1")
	_, generateErr := app.GenerateLearningSummary("session-1")

	assert.Equal(t, learningSummaryCodeUnavailable, learningSummaryCodeOf(t, getErr).Code)
	assert.Equal(t, learningSummaryCodeUnavailable, learningSummaryCodeOf(t, generateErr).Code)
}

func TestToLearningSummaryError_mapsEachError(t *testing.T) {
	tests := []struct {
		err  error
		code string
	}{
		{fmt.Errorf("x: %w", domainstudy.ErrSessionNotFound), learningSummaryCodeSessionNotFound},
		{domainstudy.ErrNothingToSummarize, learningSummaryCodeNothingToSummarize},
		{fmt.Errorf("x: %w", domainstudy.ErrInvalidLearningSummary), learningSummaryCodeInvalidGeneration},
		{fmt.Errorf("x: %w", context.Canceled), learningSummaryCodeCancelled},
		{context.DeadlineExceeded, learningSummaryCodeTimeout},
		{errors.New("boom"), learningSummaryCodeInternal},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			got := toLearningSummaryError(tt.err)

			assert.Equal(t, tt.code, got.Code)
			assert.NotEmpty(t, got.Message)
			assert.Equal(t, tt.code != learningSummaryCodeInternal, ExpectedLearningSummaryError(tt.err))
		})
	}
}

func TestApp_GenerateLearningSummary_reportsTheRunningGeneration(t *testing.T) {
	// Given a generation that is still running for session-1
	useCases := &fakeLearningSummaries{started: make(chan struct{})}
	app, _ := newLearningSummaryApp(useCases)
	result := make(chan error, 1)
	go func() {
		_, err := app.GenerateLearningSummary("session-1")
		result <- err
	}()
	<-useCases.started

	// When the frontend reads the state, and tries a second generation
	running, getErr := app.GetLearningSummary("session-1")
	other, otherErr := app.GetLearningSummary("session-2")
	_, secondErr := app.GenerateLearningSummary("session-2")

	// Then only session-1 is generating and the second one is refused
	require.NoError(t, getErr)
	assert.True(t, running.Generating)
	require.NoError(t, otherErr)
	assert.False(t, other.Generating)
	assert.Equal(t, learningSummaryCodeGenerationInProgress, learningSummaryCodeOf(t, secondErr).Code)

	// And cancelling ends it with the cancelled code
	require.NoError(t, app.CancelLearningSummaryGeneration())
	assert.Equal(t, learningSummaryCodeCancelled, learningSummaryCodeOf(t, <-result).Code)
}

func TestApp_GenerateLearningSummary_canRunAgainAfterOneFinished(t *testing.T) {
	// Given a generation that failed
	useCases := &fakeLearningSummaries{err: errors.New("provider down")}
	app, _ := newLearningSummaryApp(useCases)
	_, err := app.GenerateLearningSummary("session-1")
	require.Error(t, err)

	// When retrying
	useCases.err = nil
	useCases.summary = storedLearningSummary()
	_, retryErr := app.GenerateLearningSummary("session-1")

	// Then the slot was freed
	assert.NoError(t, retryErr)
}

func TestApp_CancelLearningSummaryGeneration_withNothingRunningDoesNothing(t *testing.T) {
	app, _ := newLearningSummaryApp(&fakeLearningSummaries{})

	assert.NoError(t, app.CancelLearningSummaryGeneration())
}
