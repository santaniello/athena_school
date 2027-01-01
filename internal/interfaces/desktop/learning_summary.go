package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	domainstudy "github.com/santaniello/athena/internal/domain/study"
)

// learningSummaryUseCases is the use case behind the Learning summary bindings
// (spec 4.8).
type learningSummaryUseCases interface {
	GetLearningSummary(ctx context.Context, sessionID string) (domainstudy.LearningSummaryView, error)
	GenerateLearningSummary(ctx context.Context, sessionID string) (domainstudy.LearningSummary, error)
}

// WithLearningSummaryService wires the Learning summary of the study chat.
func WithLearningSummaryService(useCases learningSummaryUseCases) Option {
	return func(a *App) { a.learningSummaries = useCases }
}

// Stable LearningSummaryError.Code values the frontend switches on.
const (
	learningSummaryCodeInvalidInput         = "invalid_input"
	learningSummaryCodeSessionNotFound      = "session_not_found"
	learningSummaryCodeNothingToSummarize   = "nothing_to_summarize"
	learningSummaryCodeInvalidGeneration    = "invalid_generation"
	learningSummaryCodeGenerationInProgress = "generation_in_progress"
	learningSummaryCodeCancelled            = "cancelled"
	learningSummaryCodeTimeout              = "timeout"
	learningSummaryCodeUnavailable          = "unavailable"
	learningSummaryCodeInternal             = "internal"
)

// eventLearningSummaryFinished is emitted when a generation ends, with or
// without success, so an open dialog reads the state again.
const eventLearningSummaryFinished = "learning-summary:finished"

// LearningSummaryFinishedEvent is the payload of eventLearningSummaryFinished.
type LearningSummaryFinishedEvent struct {
	SessionID string `json:"sessionId"`
}

// LearningSummaryError is the error the Learning summary bindings return. Wails
// hands the frontend only the error's text, so Error() is this struct as
// JSON: {"code": "...", "message": "..."}.
type LearningSummaryError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *LearningSummaryError) Error() string {
	encoded, err := json.Marshal(e)
	if err != nil {
		return e.Code
	}
	return string(encoded)
}

// toLearningSummaryError maps a use case error to its coded form.
func toLearningSummaryError(err error) *LearningSummaryError {
	switch {
	case errors.Is(err, domainstudy.ErrSessionNotFound):
		return &LearningSummaryError{Code: learningSummaryCodeSessionNotFound, Message: "study session not found"}
	case errors.Is(err, domainstudy.ErrNothingToSummarize):
		return &LearningSummaryError{Code: learningSummaryCodeNothingToSummarize, Message: "there is nothing to summarize yet"}
	case errors.Is(err, domainstudy.ErrInvalidLearningSummary):
		return &LearningSummaryError{Code: learningSummaryCodeInvalidGeneration, Message: "the generated summary was not valid, try again"}
	case errors.Is(err, context.Canceled):
		return &LearningSummaryError{Code: learningSummaryCodeCancelled, Message: "cancelled"}
	case errors.Is(err, context.DeadlineExceeded):
		return &LearningSummaryError{Code: learningSummaryCodeTimeout, Message: "the request took too long, try again"}
	}
	return &LearningSummaryError{Code: learningSummaryCodeInternal, Message: "something went wrong"}
}

// learningSummaryError maps err and logs an unexpected one with its detail.
func (a *App) learningSummaryError(err error) *LearningSummaryError {
	coded := toLearningSummaryError(err)
	if coded.Code == learningSummaryCodeInternal {
		a.events().Error("learning summary binding failed", "error", err)
	}
	return coded
}

// LearningSummaryDTO is a stored Learning summary. CreatedAt is RFC 3339.
type LearningSummaryDTO struct {
	Content   string `json:"content"`
	Model     string `json:"model"`
	Language  string `json:"language"`
	CreatedAt string `json:"createdAt"`
}

// LearningSummaryStateDTO is what the Learning summary dialog shows: the
// stored summary (nil when none was generated), whether the session moved on
// since, and whether a generation for the session is running.
type LearningSummaryStateDTO struct {
	Summary    *LearningSummaryDTO `json:"summary"`
	Stale      bool                `json:"stale"`
	Generating bool                `json:"generating"`
}

func toLearningSummaryDTO(summary domainstudy.LearningSummary) *LearningSummaryDTO {
	return &LearningSummaryDTO{
		Content: summary.Content, Model: summary.Model, Language: summary.Language,
		CreatedAt: summary.CreatedAt.Format(time.RFC3339),
	}
}

// requireLearningSummarySession checks the service is wired and trims the
// session id, refusing an empty one.
func (a *App) requireLearningSummarySession(sessionID string) (string, *LearningSummaryError) {
	if a.learningSummaries == nil {
		return "", &LearningSummaryError{Code: learningSummaryCodeUnavailable, Message: "the learning summary is not available"}
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "", &LearningSummaryError{Code: learningSummaryCodeInvalidInput, Message: "session id is required"}
	}
	return sessionID, nil
}

// GetLearningSummary returns the stored Learning summary of the session, its
// stale flag and whether one is being generated. It never calls the model.
func (a *App) GetLearningSummary(sessionID string) (LearningSummaryStateDTO, error) {
	sessionID, invalid := a.requireLearningSummarySession(sessionID)
	if invalid != nil {
		return LearningSummaryStateDTO{}, invalid
	}
	view, err := a.learningSummaries.GetLearningSummary(a.ctx, sessionID)
	if err != nil {
		return LearningSummaryStateDTO{}, a.learningSummaryError(err)
	}
	state := LearningSummaryStateDTO{Stale: view.Stale, Generating: a.learningSummaryGeneration.busyWith(sessionID)}
	if view.Current != nil {
		state.Summary = toLearningSummaryDTO(*view.Current)
	}
	return state, nil
}

// GenerateLearningSummary writes the Learning summary of the session, replacing
// the stored one. Only one generation runs at a time; when it ends, with or
// without success, eventLearningSummaryFinished is emitted.
func (a *App) GenerateLearningSummary(sessionID string) (LearningSummaryStateDTO, error) {
	ctx, done := a.beginOperation()
	defer done()
	sessionID, invalid := a.requireLearningSummarySession(sessionID)
	if invalid != nil {
		return LearningSummaryStateDTO{}, invalid
	}
	ctx, release, ok := a.learningSummaryGeneration.beginFor(ctx, sessionID)
	if !ok {
		return LearningSummaryStateDTO{}, &LearningSummaryError{
			Code: learningSummaryCodeGenerationInProgress, Message: "a learning summary is already being generated",
		}
	}
	summary, err := func() (domainstudy.LearningSummary, error) {
		defer release()
		return a.learningSummaries.GenerateLearningSummary(ctx, sessionID)
	}()
	a.emit(a.ctx, eventLearningSummaryFinished, LearningSummaryFinishedEvent{SessionID: sessionID})
	if err != nil {
		return LearningSummaryStateDTO{}, a.learningSummaryError(err)
	}
	return LearningSummaryStateDTO{Summary: toLearningSummaryDTO(summary)}, nil
}

// CancelLearningSummaryGeneration cancels the generation in flight, which then
// fails with the cancelled code and stores nothing. With none running it does
// nothing.
func (a *App) CancelLearningSummaryGeneration() error {
	a.learningSummaryGeneration.cancel()
	return nil
}
