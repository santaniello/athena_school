package study

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/santaniello/athena/internal/application/llmprompt"
	"github.com/santaniello/athena/internal/application/oplog"
	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
	domainprofile "github.com/santaniello/athena/internal/domain/profile"
	domainstudy "github.com/santaniello/athena/internal/domain/study"
)

// LearningSummaryDeps are the ports a LearningSummaryService works through.
type LearningSummaryDeps struct {
	Sessions              domainstudy.SessionRepository
	Messages              domainstudy.MessageRepository
	ConversationSummaries domainstudy.ConversationSummaryRepository
	Concepts              domainstudy.ConceptStateRepository
	Evidence              domainstudy.EvidenceRepository
	LearningSummaries     domainstudy.LearningSummaryRepository
	Notes                 domainknowledge.Retriever
	Profiles              domainprofile.Store
	LLM                   domainllm.Provider
	// Summarizer folds the messages that do not fit the budget into an
	// in-memory copy of the conversation summary; the result is never saved.
	Summarizer ConversationSummarizer
	// Window reports the context window of the learning summary model; nil
	// means domainstudy.SummaryModelWindowTokens.
	Window SummaryWindowSource
}

// LearningSummaryService generates and reads the Learning summary of a study
// session: what the user learned so far, written by the model on demand and
// stored one per session. See
// specs/phases/phase-04-tutor/07-learning-summary-generation.md.
type LearningSummaryService struct {
	oplog.Traced
	deps LearningSummaryDeps
	now  func() time.Time
}

// NewLearningSummaryService creates a LearningSummaryService over deps.
func NewLearningSummaryService(deps LearningSummaryDeps) *LearningSummaryService {
	return &LearningSummaryService{deps: deps, now: func() time.Time { return time.Now().UTC() }}
}

// GetLearningSummary returns the stored learning summary of the session (none
// when it was never generated) and whether the session moved on since. It
// never calls the model.
func (s *LearningSummaryService) GetLearningSummary(ctx context.Context, sessionID string) (domainstudy.LearningSummaryView, error) {
	stored, err := s.deps.LearningSummaries.Get(ctx, sessionID)
	if errors.Is(err, domainstudy.ErrLearningSummaryNotFound) {
		return domainstudy.LearningSummaryView{}, nil
	}
	if err != nil {
		return domainstudy.LearningSummaryView{}, fmt.Errorf("study: reading learning summary: %w", err)
	}
	current, err := s.currentFingerprint(ctx, sessionID)
	if err != nil {
		return domainstudy.LearningSummaryView{}, err
	}
	return domainstudy.LearningSummaryView{Current: &stored, Stale: current != stored.Fingerprint}, nil
}

// currentFingerprint is the fingerprint a learning summary generated now
// would get.
func (s *LearningSummaryService) currentFingerprint(ctx context.Context, sessionID string) (string, error) {
	profile, err := s.deps.Profiles.Load()
	if err != nil {
		return "", fmt.Errorf("study: loading profile: %w", err)
	}
	latest, err := s.deps.Messages.ListPage(ctx, sessionID, nil, 1)
	if err != nil {
		return "", fmt.Errorf("study: reading latest message: %w", err)
	}
	lastID := ""
	if len(latest) > 0 {
		lastID = latest[0].ID
	}
	concepts, evidence, err := s.readObservations(ctx, sessionID)
	if err != nil {
		return "", err
	}
	return domainstudy.LearningSummaryFingerprint(profile.AssistantLanguage, lastID, concepts, evidence), nil
}

// GenerateLearningSummary writes the learning summary of the session with one
// model call and stores it, replacing the previous one. Nothing is stored when
// any step fails. It returns ErrSessionNotFound for an unknown session and
// ErrNothingToSummarize, before any model call, for a session with neither a
// conversation summary nor a user message.
func (s *LearningSummaryService) GenerateLearningSummary(ctx context.Context, sessionID string) (summary domainstudy.LearningSummary, err error) {
	defer s.Tracer().Begin("generate_learning_summary", "session_id", sessionID)(&err)

	session, err := s.deps.Sessions.GetByID(ctx, sessionID)
	if err != nil {
		return domainstudy.LearningSummary{}, fmt.Errorf("study: reading session: %w", err)
	}
	profile, err := s.deps.Profiles.Load()
	if err != nil {
		return domainstudy.LearningSummary{}, fmt.Errorf("study: loading profile: %w", err)
	}
	language := profile.AssistantLanguage
	earlier, messages, err := s.readConversation(ctx, sessionID)
	if err != nil {
		return domainstudy.LearningSummary{}, err
	}
	if earlier == nil && !hasUserMessage(messages) {
		return domainstudy.LearningSummary{}, domainstudy.ErrNothingToSummarize
	}
	concepts, evidence, err := s.readObservations(ctx, sessionID)
	if err != nil {
		return domainstudy.LearningSummary{}, err
	}
	fingerprint := domainstudy.LearningSummaryFingerprint(language, lastMessageID(earlier, messages), concepts, evidence)

	budget := domainstudy.SummaryInputBudgetFor(s.windowTokens())
	overflow, kept := domainstudy.SplitForBudget(messages, budget)
	if len(overflow) > 0 {
		folded, err := s.deps.Summarizer.Summarize(ctx, sessionID, earlier, overflow)
		if err != nil {
			return domainstudy.LearningSummary{}, fmt.Errorf("study: folding older messages: %w", err)
		}
		earlier = &folded
	}
	notes, err := s.searchNotes(ctx, sessionID, session.Topic)
	if err != nil {
		return domainstudy.LearningSummary{}, err
	}

	input := learningSummaryInput{
		Language: language, Topic: session.Topic, Goal: session.Goal, Messages: kept, MessageBudget: budget,
		Concepts: concepts, Evidence: evidence, Notes: notes,
	}
	if earlier != nil {
		input.EarlierSummary = earlier.Content
	}
	response, err := s.deps.LLM.Chat(ctx, domainllm.ChatRequest{
		SessionID: sessionID,
		Task:      domainllm.TaskLearningSummary,
		Messages:  buildLearningSummaryPrompt(input),
	})
	if err != nil {
		return domainstudy.LearningSummary{}, fmt.Errorf("study: generating learning summary: %w", err)
	}
	content := llmprompt.StripCodeFence(response.Content)
	if err := domainstudy.ValidateLearningSummary(content, learningSummaryHeadings(language)); err != nil {
		return domainstudy.LearningSummary{}, err
	}

	summary = domainstudy.LearningSummary{
		SessionID: sessionID, Content: content, Model: response.Model, Language: language,
		Fingerprint: fingerprint, CreatedAt: s.now(),
	}
	if err := s.deps.LearningSummaries.Save(ctx, summary); err != nil {
		return domainstudy.LearningSummary{}, fmt.Errorf("study: saving learning summary: %w", err)
	}
	return summary, nil
}

// readConversation returns the conversation summary (nil when the session was
// never compacted) and the messages after it.
func (s *LearningSummaryService) readConversation(ctx context.Context, sessionID string) (*domainstudy.ConversationSummary, []domainstudy.Message, error) {
	var earlier *domainstudy.ConversationSummary
	cursor := ""
	stored, err := s.deps.ConversationSummaries.Get(ctx, sessionID)
	switch {
	case err == nil:
		earlier, cursor = &stored, stored.CoversUntilMessageID
	case !errors.Is(err, domainstudy.ErrConversationSummaryNotFound):
		return nil, nil, fmt.Errorf("study: reading conversation summary: %w", err)
	}
	messages, err := s.deps.Messages.ListAfter(ctx, sessionID, cursor)
	if err != nil {
		return nil, nil, fmt.Errorf("study: reading messages: %w", err)
	}
	return earlier, messages, nil
}

func (s *LearningSummaryService) readObservations(ctx context.Context, sessionID string) ([]domainstudy.ConceptState, []domainstudy.Evidence, error) {
	concepts, err := s.deps.Concepts.ListBySession(ctx, sessionID)
	if err != nil {
		return nil, nil, fmt.Errorf("study: reading concepts: %w", err)
	}
	evidence, err := s.deps.Evidence.ListBySession(ctx, sessionID)
	if err != nil {
		return nil, nil, fmt.Errorf("study: reading evidence: %w", err)
	}
	return concepts, evidence, nil
}

func (s *LearningSummaryService) windowTokens() int {
	if s.deps.Window == nil {
		return domainstudy.SummaryModelWindowTokens
	}
	return s.deps.Window.Tokens()
}

// searchNotes returns the bounded note excerpts of the session for its topic.
// A failed search (for instance, an index that is not ready) yields none; a
// cancelled or expired ctx fails, so the caller sees the cancellation instead
// of a model call made without notes.
func (s *LearningSummaryService) searchNotes(ctx context.Context, sessionID, topic string) ([]domainknowledge.ScoredChunk, error) {
	result, err := s.deps.Notes.Retrieve(ctx, sessionID, []string{topic})
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("study: searching notes: %w", ctxErr)
	}
	if err != nil {
		return nil, nil
	}
	return boundLearningNotes(result.Chunks), nil
}

func hasUserMessage(messages []domainstudy.Message) bool {
	for _, m := range messages {
		if m.Role == domainstudy.RoleUser {
			return true
		}
	}
	return false
}

// lastMessageID is the id of the session's latest message: the last one after
// the conversation summary, or the summary's cursor when none came after it.
func lastMessageID(earlier *domainstudy.ConversationSummary, messages []domainstudy.Message) string {
	if len(messages) > 0 {
		return messages[len(messages)-1].ID
	}
	if earlier != nil {
		return earlier.CoversUntilMessageID
	}
	return ""
}
