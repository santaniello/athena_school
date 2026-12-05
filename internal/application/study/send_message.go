package study

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
	domainstudy "github.com/santaniello/athena/internal/domain/study"
)

// SendMessage appends the user's message to sessionID (persisted
// immediately, together with a provisional ContextUsage increment), then
// retrieves local knowledge per sourceMode, and streams the LLM's reply via
// onChunk. topic is resent as part of a freshly built system prompt every
// turn, since the system prompt itself is never persisted as a message row.
//
// onSources is invoked exactly once per call, before any onChunk delivery:
// with the post-cap sources for a mode that answers from them (chunks found,
// and — for strict-notes — Sufficient), an empty slice for a local miss
// (including a strict-notes retrieval that found chunks but none reach
// Sufficiency, which is treated as a miss), or not at all if a technical
// error (invalid mode, blank content, or a retrieval failure) stops the turn
// before a response is produced.
//
// Checks run in this order: source mode, then content, then the per-session
// in-flight reservation, then context compaction (when the service is wired
// for it; see compact), then — inside one transaction with the user message
// append — the session's persisted blocked state. A session still at
// domainstudy.ContextStateBlocked after compaction was tried rejects the turn
// with domainstudy.ErrSessionContextLimitReached before anything is
// persisted; a successful compaction lowers it and the turn proceeds. When
// compaction fails on a session that is not blocked, a prompt that exceeds
// the window fails with domainstudy.ErrBudgetImpossible, and a pending
// message that cannot fit by itself with domainstudy.ErrMessageTooLarge, both
// before anything is persisted. A concurrent turn for the same session
// returns ErrStudyTurnInProgress before any repository/retrieval/provider
// work.
func (s *Service) SendMessage(
	ctx context.Context, sessionID, topic, content, sourceMode string,
	onSources func([]domainknowledge.Source) error,
	onChunk func(chunk string) error,
	onContext ContextCallback,
	onContextUnavailable ContextUnavailableCallback,
	options ...SendOption,
) (err error) {
	defer s.Tracer().Begin("send_message", "session_id", sessionID)(&err)
	if !isValidSourceMode(sourceMode) {
		return domainknowledge.ErrInvalidSourceMode
	}

	content = strings.TrimSpace(content)
	if content == "" {
		return ErrMessageRequired
	}

	if err := s.inFlight.begin(sessionID); err != nil {
		return err
	}
	defer s.inFlight.end(sessionID)

	if err := s.rejectWhileOfferPending(ctx, sessionID); err != nil {
		return err
	}

	var config sendConfig
	for _, option := range options {
		option(&config)
	}

	// Read once: the same concepts size the compaction budget and fill the block.
	tutorState := s.loadTutorState(ctx, sessionID)

	var summary *domainstudy.ConversationSummary
	if s.compactionEnabled() {
		outcome, err := s.compact(ctx, sessionID, content, false, tutorState, config.compaction)
		if err != nil {
			return err
		}
		if outcome.cause != nil && outcome.overBudget && outcome.session.Context.State != domainstudy.ContextStateBlocked {
			return domainstudy.ErrBudgetImpossible
		}
		summary = outcome.summary
	}

	userMessage := domainstudy.Message{
		ID:        uuid.NewString(),
		SessionID: sessionID,
		Role:      domainstudy.RoleUser,
		Content:   content,
		CreatedAt: time.Now().UTC(),
	}

	var priorContext, newContext domainstudy.ContextUsage
	var sessionGoal string
	var archLabEnabled bool
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		session, err := s.sessions.GetByID(ctx, sessionID)
		if err != nil {
			return err
		}
		if session.Context.State == domainstudy.ContextStateBlocked {
			return domainstudy.ErrSessionContextLimitReached
		}
		priorContext = session.Context
		sessionGoal = session.Goal
		// Read before the user message is persisted: a failed folder lookup
		// must not leave a user turn (and its context tokens) with no reply.
		archLabEnabled, err = s.archLabEnabledOf(ctx, session.FolderID)
		if err != nil {
			return err
		}

		if err := s.messages.Append(ctx, userMessage); err != nil {
			return err
		}

		increment := domainstudy.EstimateTokens(content)
		newContext = domainstudy.NextContextUsage(
			session.Context, session.Context.Model, session.Context.UsedTokens+increment, session.Context.ContextLength, true,
		)
		return s.sessions.UpdateContext(ctx, sessionID, newContext)
	})
	if err != nil {
		return err
	}
	emitContextTransition(priorContext, newContext, onContext)

	var knowledgeMessage *domainllm.Message
	var sources []domainknowledge.Source
	var queries []string
	if sourceMode == domainknowledge.SourceModeStrictNotes {
		// strict-notes embeds the raw trimmed message alone, without notes
		// mode's "Topic: X" prefix (used in the else branch below) — that
		// prefix inflates every query's score by roughly the same amount
		// whether or not the question is actually about the note's content
		// (a note's own heading repeating its topic word is what the score
		// picks up on, not the question's relevance), which narrows the
		// margin strict-notes needs to tell a well-supported question apart
		// from an off-topic one down to almost nothing. notes mode keeps
		// the prefix: its own score never gates an answer, and a genuinely
		// ambiguous follow-up ("o que é isso?") depends on it to find
		// anything at all. See
		// specs/phases/phase-02-knowledge-engine/05-02-strict-notes-query-scope-and-sufficiency.md.
		queries = []string{content}

		// HyDE: a short question structurally scores lower against long-form
		// chunk content than a passage of similar shape does, regardless of
		// relevance — see
		// specs/phases/phase-02-knowledge-engine/05-01-hyde-query-enrichment.md.
		// Combined with, never instead of, the raw query above: Retrieve
		// keeps whichever score is higher per chunk, so a hypothetical that
		// drifts can only match or improve on today's result, never regress
		// it. topic still flows in here unchanged — only the raw query
		// above drops it. notes mode never calls this — it already
		// degrades gracefully below Sufficiency, so the extra call isn't
		// worth paying for there.
		hypothetical, err := s.enricher.Enrich(ctx, sessionID, topic, content)
		if err != nil {
			return fmt.Errorf("study: enriching retrieval query: %w", err)
		}
		queries = append(queries, hypothetical)
	} else {
		queries = []string{buildRetrievalQuery(topic, content)}
	}
	result, err := s.retriever.Retrieve(ctx, sessionID, queries)
	if err != nil {
		return fmt.Errorf("study: retrieving local knowledge: %w", err)
	}
	if sourceMode == domainknowledge.SourceModeStrictNotes && !result.Sufficient {
		// Chunks may still exist here (e.g. an off-topic note that
		// cleared MinSimilarity but not Sufficiency) — strict-notes
		// treats that exactly like no chunks at all: it must never
		// answer from, or cite, material that doesn't really support
		// the question.
		if err := emitSources(onSources, nil); err != nil {
			return err
		}
		profile, err := s.profiles.Load()
		if err != nil {
			return fmt.Errorf("study: loading profile: %w", err)
		}
		return s.persistFixedStrictMissResponse(ctx, sessionID, newContext, onChunk, onContext, profile.AssistantLanguage)
	}
	if err := emitSources(onSources, result.Sources); err != nil {
		return err
	}
	if len(result.Chunks) > 0 {
		message := buildKnowledgeContext(result, sourceMode)
		knowledgeMessage = &message
		sources = result.Sources
	}

	var history []domainstudy.Message
	if summary != nil {
		history, err = s.messages.ListAfter(ctx, sessionID, summary.CoversUntilMessageID)
	} else {
		history, err = s.messages.ListBySession(ctx, sessionID)
	}
	if err != nil {
		return fmt.Errorf("study: loading history: %w", err)
	}

	profile, err := s.profiles.Load()
	if err != nil {
		return fmt.Errorf("study: loading profile: %w", err)
	}

	llmMessages := make([]domainllm.Message, 0, len(history)+4)
	llmMessages = append(llmMessages, domainllm.Message{Role: "system", Content: buildSystemPrompt(profile, topic, sessionGoal, archLabEnabled)})
	if knowledgeMessage != nil {
		llmMessages = append(llmMessages, *knowledgeMessage)
	}
	if summary != nil {
		llmMessages = append(llmMessages, buildSummaryContext(summary.Content, sourceMode))
	}
	if stateMessage, ok := buildTutorStateContext(tutorState, sourceMode); ok {
		llmMessages = append(llmMessages, stateMessage)
	}
	if feedbackMessage, ok := s.exerciseFeedbackContext(ctx, sessionID, sourceMode); ok {
		llmMessages = append(llmMessages, feedbackMessage)
	}
	for _, message := range history {
		content := message.Content
		if message.Role == domainstudy.RoleAssistant {
			content = stripCitationMarkers(content)
		}
		llmMessages = append(llmMessages, domainllm.Message{Role: message.Role, Content: content})
	}

	if _, err := s.streamAndPersist(ctx, sessionID, newContext, llmMessages, sources, userMessage.ID, archLabEnabled, onChunk, onContext, onContextUnavailable); err != nil {
		return fmt.Errorf("study: sending message: %w", err)
	}
	return nil
}

// rejectWhileOfferPending returns ErrOfferPending when the session has an
// offer (exercise or quiz) waiting for Accept or Decline, before anything is
// stored or sent to the model.
func (s *Service) rejectWhileOfferPending(ctx context.Context, sessionID string) error {
	if s.offers == nil {
		return nil
	}
	pending, err := s.offers.HasPending(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("study: checking pending offer: %w", err)
	}
	if pending {
		return ErrOfferPending
	}
	return nil
}

// isValidSourceMode reports whether mode is one of the two exported
// SourceMode constants.
func isValidSourceMode(mode string) bool {
	switch mode {
	case domainknowledge.SourceModeNotes, domainknowledge.SourceModeStrictNotes:
		return true
	default:
		return false
	}
}

// buildRetrievalQuery builds the one deterministic query RAG embeds: the
// normalized session topic plus the current trimmed message, excluding
// history — no LLM call rewrites it.
func buildRetrievalQuery(topic, content string) string {
	return fmt.Sprintf("Topic: %s\n\nMessage: %s", topic, content)
}

// emitSources calls onSources with sources, normalizing a nil slice to an
// empty one so a miss/web turn always clears pending UI state with a
// concrete empty list, never nil.
func emitSources(onSources func([]domainknowledge.Source) error, sources []domainknowledge.Source) error {
	if sources == nil {
		sources = []domainknowledge.Source{}
	}
	return onSources(sources)
}

// persistFixedStrictMissResponse is strict-notes' only no-chat-call
// branch: a successful retrieval where no chunk reaches Sufficiency, be it
// because none survived MinSimilarity or because the survivors just aren't
// good enough. It persists the fixed miss message — in assistantLanguage,
// since bypassing the LLM means no system-prompt instruction can localize it
// — as the assistant reply — atomically with its own estimated ContextUsage
// increment on top of priorContext — and delivers it through the normal
// chunk callback as one complete chunk, so the user question and this fixed
// response reappear together on resume.
func (s *Service) persistFixedStrictMissResponse(
	ctx context.Context, sessionID string, priorContext domainstudy.ContextUsage,
	onChunk func(chunk string) error, onContext ContextCallback, assistantLanguage string,
) error {
	assistantMessage := domainstudy.Message{
		ID:        uuid.NewString(),
		SessionID: sessionID,
		Role:      domainstudy.RoleAssistant,
		Content:   noLocalKnowledgeMessageFor(assistantLanguage),
		CreatedAt: time.Now().UTC(),
	}

	increment := domainstudy.EstimateTokens(assistantMessage.Content)
	newUsage := domainstudy.NextContextUsage(
		priorContext, priorContext.Model, priorContext.UsedTokens+increment, priorContext.ContextLength, true,
	)
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.messages.Append(ctx, assistantMessage); err != nil {
			return err
		}
		return s.sessions.UpdateContext(ctx, sessionID, newUsage)
	})
	if err != nil {
		return fmt.Errorf("study: persisting fixed strict-notes response: %w", err)
	}
	emitContextTransition(priorContext, newUsage, onContext)
	return onChunk(assistantMessage.Content)
}
