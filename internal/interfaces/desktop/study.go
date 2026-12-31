package desktop

import (
	"errors"
	"time"

	applicationstudy "github.com/santaniello/athena/internal/application/study"
	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
	domainstudy "github.com/santaniello/athena/internal/domain/study"
)

// Wails events emitted while a study session streams. Every payload is
// session-scoped so the frontend can ignore events for a session other
// than the one currently displayed — see
// specs/phases/phase-02-knowledge-engine/05-rag-integration.md and
// specs/phases/phase-02-knowledge-engine/06-study-context-limits.md.
const (
	eventStudyChunk   = "study:chunk"
	eventStudyDone    = "study:done"
	eventStudyError   = "study:error"
	eventStudySources = "study:sources"

	eventStudyContextNormal           = "study:context-normal"
	eventStudyContextWarning          = "study:context-warning"
	eventStudyContextLimitReached     = "study:context-limit-reached"
	eventStudyContextLimitUnavailable = "study:context-limit-unavailable"

	eventStudyContextCompacting = "study:context-compacting"
	eventStudyContextCompacted  = "study:context-compacted"
	eventStudyCompactionFailed  = "study:compaction-failed"
)

// StudyChunkEvent is study:chunk's payload.
type StudyChunkEvent struct {
	SessionID string `json:"sessionId"`
	Content   string `json:"content"`
}

// StudyDoneEvent is study:done's payload.
type StudyDoneEvent struct {
	SessionID string `json:"sessionId"`
}

// StudyErrorEvent is study:error's payload. Code lets the frontend
// distinguish a failure that occurred before the user message was
// persisted (see errorCode) from one that happened afterward, so it knows
// whether to reconcile an optimistically appended message.
type StudyErrorEvent struct {
	SessionID string `json:"sessionId"`
	Message   string `json:"message"`
	Code      string `json:"code"`
}

// Stable StudyErrorEvent.Code values. Empty means no known code (retrieval/
// provider errors after the user message was already persisted).
const (
	errorCodeContextLimitReached = "context_limit_reached"
	errorCodeTurnInProgress      = "turn_in_progress"
	errorCodeBudgetImpossible    = "budget_impossible"
	errorCodeMessageTooLarge     = "message_too_large"
	errorCodeOfferPending        = "offer_pending"
)

// errorCode maps a study error to its stable wire code, or "" if it isn't
// one of the errors that can occur before user-message persistence.
func errorCode(err error) string {
	switch {
	case errors.Is(err, domainstudy.ErrSessionContextLimitReached):
		return errorCodeContextLimitReached
	case errors.Is(err, applicationstudy.ErrStudyTurnInProgress):
		return errorCodeTurnInProgress
	case errors.Is(err, domainstudy.ErrBudgetImpossible):
		return errorCodeBudgetImpossible
	case errors.Is(err, domainstudy.ErrMessageTooLarge):
		return errorCodeMessageTooLarge
	case errors.Is(err, applicationstudy.ErrOfferPending):
		return errorCodeOfferPending
	default:
		return ""
	}
}

// StudyContextEvent is the payload of study:context-normal/warning/
// limit-reached.
type StudyContextEvent struct {
	SessionID     string `json:"sessionId"`
	UsedTokens    int    `json:"usedTokens"`
	ContextLength int    `json:"contextLength"`
	Estimated     bool   `json:"estimated"`
}

// StudyContextUnavailableEvent is study:context-limit-unavailable's
// payload: transient technical feedback, not persisted context state.
type StudyContextUnavailableEvent struct {
	SessionID string `json:"sessionId"`
	Message   string `json:"message"`
}

// StudyCompactingEvent is study:context-compacting's payload: a compaction
// started.
type StudyCompactingEvent struct {
	SessionID string `json:"sessionId"`
}

// StudyCompactedEvent is study:context-compacted's payload: the context usage
// after the conversation was folded into the summary.
type StudyCompactedEvent struct {
	SessionID     string `json:"sessionId"`
	UsedTokens    int    `json:"usedTokens"`
	ContextLength int    `json:"contextLength"`
}

// StudyCompactionFailedEvent is study:compaction-failed's payload. Reason is a
// short user-facing kind (see compactionFailureReason), never the raw error.
type StudyCompactionFailedEvent struct {
	SessionID string `json:"sessionId"`
	Reason    string `json:"reason"`
}

// compactionFailureReason maps a failed compaction's error to the short
// reason shown to the user. The raw error only goes to the log. Anything that
// is not one of the known summary/budget errors is reported as a provider
// problem, which is what a failed summarizer call almost always is.
func compactionFailureReason(err error) string {
	switch {
	case errors.Is(err, applicationstudy.ErrInvalidSummaryFormat):
		return "invalid format"
	case errors.Is(err, applicationstudy.ErrSummaryTooLarge):
		return "summary too large"
	case errors.Is(err, domainstudy.ErrBudgetImpossible):
		return "conversation too large"
	default:
		return "provider unavailable"
	}
}

// compactionHooks wires a compaction's notifications to the Wails events and
// logs every failure with the session id and the raw error, since
// internal/application stays free of logging.
func (a *App) compactionHooks(sessionID string) applicationstudy.CompactionHooks {
	return applicationstudy.CompactionHooks{
		OnStarted: func() {
			a.emit(a.ctx, eventStudyContextCompacting, StudyCompactingEvent{SessionID: sessionID})
		},
		OnCompacted: func(event applicationstudy.ContextEvent) {
			a.emit(a.ctx, eventStudyContextCompacted, StudyCompactedEvent{
				SessionID: sessionID, UsedTokens: event.UsedTokens, ContextLength: event.ContextLength,
			})
		},
		OnFailed: func(err error) {
			a.events().Warn("study compaction failed", "operation", "compact_context", "session_id", sessionID, "error", err)
			a.emit(a.ctx, eventStudyCompactionFailed, StudyCompactionFailedEvent{
				SessionID: sessionID, Reason: compactionFailureReason(err),
			})
		},
	}
}

// contextEventName maps a ContextState to the event name that reports it.
func contextEventName(state domainstudy.ContextState) string {
	switch state {
	case domainstudy.ContextStateWarning:
		return eventStudyContextWarning
	case domainstudy.ContextStateBlocked:
		return eventStudyContextLimitReached
	default:
		return eventStudyContextNormal
	}
}

func (a *App) emitContextEvent(sessionID string, event applicationstudy.ContextEvent) {
	a.emit(a.ctx, contextEventName(event.State), StudyContextEvent{
		SessionID:     sessionID,
		UsedTokens:    event.UsedTokens,
		ContextLength: event.ContextLength,
		Estimated:     event.Estimated,
	})
}

func (a *App) emitContextUnavailable(sessionID, message string) {
	a.emit(a.ctx, eventStudyContextLimitUnavailable, StudyContextUnavailableEvent{SessionID: sessionID, Message: message})
}

// StudySourceResult is the desktop-facing DTO for one local source the
// model received.
type StudySourceResult struct {
	ChunkID    string  `json:"chunkId"`
	ItemID     string  `json:"itemId"`
	SourceType string  `json:"sourceType"`
	FilePath   string  `json:"filePath"`
	Heading    string  `json:"heading"`
	Concept    string  `json:"concept"`
	Score      float32 `json:"score"`
	Excerpt    string  `json:"excerpt"`
}

// StudySourcesEvent is study:sources' payload.
type StudySourcesEvent struct {
	SessionID string              `json:"sessionId"`
	Sources   []StudySourceResult `json:"sources"`
}

// toStudySourceResults always returns a non-nil slice, so an empty source
// list marshals to "[]", never "null".
func toStudySourceResults(sources []domainknowledge.Source) []StudySourceResult {
	results := make([]StudySourceResult, len(sources))
	for i, s := range sources {
		results[i] = StudySourceResult{
			ChunkID:    s.ChunkID,
			ItemID:     s.ItemID,
			SourceType: s.SourceType,
			FilePath:   s.FilePath,
			Heading:    s.Heading,
			Concept:    s.Concept,
			Score:      s.Score,
			Excerpt:    s.Excerpt,
		}
	}
	return results
}

// StudyContextResult is the desktop-facing DTO for a session's persisted
// ContextUsage.
type StudyContextResult struct {
	State         string `json:"state"`
	Model         string `json:"model"`
	UsedTokens    int    `json:"usedTokens"`
	ContextLength int    `json:"contextLength"`
	Estimated     bool   `json:"estimated"`
}

// StudySessionResult is the desktop-facing DTO for a study session.
type StudySessionResult struct {
	ID        string             `json:"id"`
	Topic     string             `json:"topic"`
	FolderID  string             `json:"folderId"`
	Goal      string             `json:"goal"`
	StartedAt string             `json:"startedAt"`
	Context   StudyContextResult `json:"context"`
}

// StudyMessageResult is the desktop-facing DTO for a single message in a
// study session's history. Sources is only ever non-empty for an assistant
// message that used local knowledge — see
// specs/phases/phase-02-knowledge-engine/09-persistent-provenance.md.
type StudyMessageResult struct {
	ID        string              `json:"id"`
	Role      string              `json:"role"`
	Content   string              `json:"content"`
	CreatedAt string              `json:"createdAt"`
	Sources   []StudySourceResult `json:"sources"`
}

// StudySessionHistoryResult is returned by ResumeStudySession: the session
// itself plus the most recent page of its messages. When HasMore is true,
// pass NextCursor to ListStudyMessagesBefore to read the older ones.
type StudySessionHistoryResult struct {
	Session    StudySessionResult   `json:"session"`
	Messages   []StudyMessageResult `json:"messages"`
	HasMore    bool                 `json:"hasMore"`
	NextCursor string               `json:"nextCursor"`
	// SummaryCoversUntilMessageID is the last message folded into the
	// session's summary, or empty when the session has no summary.
	SummaryCoversUntilMessageID string `json:"summaryCoversUntilMessageId"`
}

// StudySummaryResult is returned by GetStudySessionSummary. Found is false
// when the session has no summary. Content is untrusted LLM output: show it
// as data, never as a source.
type StudySummaryResult struct {
	Found                bool   `json:"found"`
	Content              string `json:"content"`
	CoversUntilMessageID string `json:"coversUntilMessageId"`
	UpdatedAt            string `json:"updatedAt"`
}

// StudyMessagePageResult is returned by ListStudyMessagesBefore: a
// chronological page of older messages and the cursor for the page before it.
type StudyMessagePageResult struct {
	Messages   []StudyMessageResult `json:"messages"`
	HasMore    bool                 `json:"hasMore"`
	NextCursor string               `json:"nextCursor"`
}

func toStudyMessageResults(history []applicationstudy.MessageWithSources) []StudyMessageResult {
	messages := make([]StudyMessageResult, len(history))
	for i, m := range history {
		messages[i] = StudyMessageResult{
			ID:        m.ID,
			Role:      m.Role,
			Content:   m.Content,
			CreatedAt: m.CreatedAt.Format(time.RFC3339),
			Sources:   toStudySourceResults(m.Sources),
		}
	}
	return messages
}

func toStudySessionResult(s domainstudy.Session) StudySessionResult {
	return StudySessionResult{
		ID:        s.ID,
		Topic:     s.Topic,
		FolderID:  s.FolderID,
		Goal:      s.Goal,
		StartedAt: s.StartedAt.Format(time.RFC3339),
		Context: StudyContextResult{
			State:         string(s.Context.State),
			Model:         s.Context.Model,
			UsedTokens:    s.Context.UsedTokens,
			ContextLength: s.Context.ContextLength,
			Estimated:     s.Context.Estimated,
		},
	}
}

// StartStudySession starts a new study session for topic and goal inside
// folderID and returns immediately — it does not call the LLM. folderID is
// required. Call RequestOpeningTurn afterwards to stream the assistant's
// opening turn once the chat view is already showing.
func (a *App) StartStudySession(topic, folderID, goal string) (StudySessionResult, error) {
	ctx, done := a.beginOperation()
	defer done()
	session, err := a.study.Start(ctx, topic, folderID, goal)
	if err != nil {
		return StudySessionResult{}, err
	}
	return toStudySessionResult(session), nil
}

// ResumeStudySession returns sessionID and the most recent page of its
// message history, so the user can keep chatting in it. May emit study:context-limit-unavailable (if the
// session's context limit is unresolved and no cached model matches) or a
// study:context-* transition later, in the background, once a triggered
// catalog refresh completes.
func (a *App) ResumeStudySession(sessionID string) (StudySessionHistoryResult, error) {
	ctx, done := a.beginOperation()
	defer done()
	session, page, err := a.study.Resume(ctx, sessionID,
		func(event applicationstudy.ContextEvent) { a.emitContextEvent(sessionID, event) },
		func(message string) { a.emitContextUnavailable(sessionID, message) },
	)
	if err != nil {
		return StudySessionHistoryResult{}, err
	}
	return StudySessionHistoryResult{
		Session:    toStudySessionResult(session),
		Messages:   toStudyMessageResults(page.Messages),
		HasMore:    page.HasMore,
		NextCursor: page.NextCursor,

		SummaryCoversUntilMessageID: page.SummaryCoversUntilMessageID,
	}, nil
}

// GetStudySessionSummary returns the current conversation summary of
// sessionID, or a result with Found false when it has none.
func (a *App) GetStudySessionSummary(sessionID string) (StudySummaryResult, error) {
	summary, found, err := a.study.GetSummary(a.ctx, sessionID)
	if err != nil || !found {
		return StudySummaryResult{}, err
	}
	return StudySummaryResult{
		Found:                true,
		Content:              summary.Content,
		CoversUntilMessageID: summary.CoversUntilMessageID,
		UpdatedAt:            summary.UpdatedAt.Format(time.RFC3339),
	}, nil
}

// ListStudyMessagesBefore returns up to limit messages of sessionID that
// precede the message cursor, in chronological order (limit defaults to 50
// and is capped at 200). cursor is the NextCursor of a previous page.
func (a *App) ListStudyMessagesBefore(sessionID, cursor string, limit int) (StudyMessagePageResult, error) {
	page, err := a.study.ListMessagesBefore(a.ctx, sessionID, cursor, limit)
	if err != nil {
		return StudyMessagePageResult{}, err
	}
	return StudyMessagePageResult{
		Messages:   toStudyMessageResults(page.Messages),
		HasMore:    page.HasMore,
		NextCursor: page.NextCursor,
	}, nil
}

// StudySessionUsageResult is the desktop-facing DTO for the tokens and cost
// accumulated by every recorded LLM call of a session. Cost is a lower bound
// when UnpricedCalls > 0, and Calls == 0 means nothing was recorded.
type StudySessionUsageResult struct {
	InputTokens   int     `json:"inputTokens"`
	OutputTokens  int     `json:"outputTokens"`
	Cost          float64 `json:"cost"`
	UnpricedCalls int     `json:"unpricedCalls"`
	Calls         int     `json:"calls"`
	// Context is the session's persisted context occupancy, a separate
	// metric from the totals above. Returned here because study:context-*
	// events only fire on state transitions, not on every measurement.
	Context StudyContextResult `json:"context"`
}

// GetStudySessionUsage returns the accumulated consumption of sessionID.
func (a *App) GetStudySessionUsage(sessionID string) (StudySessionUsageResult, error) {
	snapshot, err := a.study.SessionUsage(a.ctx, sessionID)
	if err != nil {
		return StudySessionUsageResult{}, err
	}
	totals := snapshot.Totals
	return StudySessionUsageResult{
		InputTokens: totals.InputTokens, OutputTokens: totals.OutputTokens, Cost: totals.Cost,
		UnpricedCalls: totals.UnpricedCalls, Calls: totals.Calls,
		Context: toStudySessionResult(domainstudy.Session{Context: snapshot.Context}).Context,
	}, nil
}

// MoveStudySession reassigns sessionID to folderID.
func (a *App) MoveStudySession(sessionID, folderID string) error {
	ctx, done := a.beginOperation()
	defer done()
	return a.study.MoveToFolder(ctx, sessionID, folderID)
}

// ListStudySessionsByFolder returns every session in the given folder.
func (a *App) ListStudySessionsByFolder(folderID string) ([]StudySessionResult, error) {
	sessions, err := a.study.ListSessionsByFolder(a.ctx, folderID)
	if err != nil {
		return nil, err
	}
	results := make([]StudySessionResult, len(sessions))
	for i, s := range sessions {
		results[i] = toStudySessionResult(s)
	}
	return results, nil
}

// RequestOpeningTurn streams the assistant's opening turn for sessionID
// (about topic) via the "study:chunk" event as it arrives. It blocks until
// the stream completes, then emits "study:done" (or "study:error" on
// failure). The opening turn performs no retrieval and never emits
// "study:sources".
func (a *App) RequestOpeningTurn(sessionID, topic string) error {
	ctx, done := a.beginOperation()
	defer done()
	err := a.study.RequestOpeningTurn(ctx, sessionID, topic,
		func(chunk string) error {
			a.emit(a.ctx, eventStudyChunk, StudyChunkEvent{SessionID: sessionID, Content: chunk})
			return nil
		},
		func(event applicationstudy.ContextEvent) { a.emitContextEvent(sessionID, event) },
		func(message string) { a.emitContextUnavailable(sessionID, message) },
	)
	if err != nil {
		a.emit(a.ctx, eventStudyError, StudyErrorEvent{SessionID: sessionID, Message: err.Error(), Code: errorCode(err)})
		return err
	}
	a.emit(a.ctx, eventStudyDone, StudyDoneEvent{SessionID: sessionID})
	return nil
}

// SendStudyMessage appends content to the session identified by sessionID
// (about topic), following sourceMode's local-knowledge retrieval policy,
// and streams the LLM's reply via "study:chunk", ending with "study:done"
// (or "study:error" on failure). "study:sources" is emitted exactly once
// per call, before any "study:chunk". May also emit a "study:context-*"
// transition (immediately after the user message is persisted, and again
// after the assistant reply is persisted).
func (a *App) SendStudyMessage(sessionID, topic, content, sourceMode string) error {
	ctx, done := a.beginOperation()
	defer done()
	err := a.study.SendMessage(ctx, sessionID, topic, content, sourceMode,
		func(sources []domainknowledge.Source) error {
			a.emit(a.ctx, eventStudySources, StudySourcesEvent{SessionID: sessionID, Sources: toStudySourceResults(sources)})
			return nil
		},
		func(chunk string) error {
			a.emit(a.ctx, eventStudyChunk, StudyChunkEvent{SessionID: sessionID, Content: chunk})
			return nil
		},
		func(event applicationstudy.ContextEvent) { a.emitContextEvent(sessionID, event) },
		func(message string) { a.emitContextUnavailable(sessionID, message) },
		applicationstudy.WithCompactionHooks(a.compactionHooks(sessionID)),
	)
	if err != nil {
		a.emit(a.ctx, eventStudyError, StudyErrorEvent{SessionID: sessionID, Message: err.Error(), Code: errorCode(err)})
		return err
	}
	a.emit(a.ctx, eventStudyDone, StudyDoneEvent{SessionID: sessionID})
	return nil
}

// CompactStudySession folds the oldest messages of sessionID into its summary
// on request (the retry action of the blocked alert). It emits
// "study:context-compacting" and then "study:context-compacted" or
// "study:compaction-failed", and returns the error when nothing was compacted.
func (a *App) CompactStudySession(sessionID string) error {
	ctx, done := a.beginOperation()
	defer done()
	return a.study.CompactSession(ctx, sessionID, a.compactionHooks(sessionID))
}

// DeleteStudySession permanently deletes sessionID and every message in it.
// This cannot be undone.
func (a *App) DeleteStudySession(sessionID string) error {
	ctx, done := a.beginOperation()
	defer done()
	return a.study.DeleteSession(ctx, sessionID)
}

// StudyProgressEvidenceResult is one proof behind a concept of
// StudyProgressResult. Description is untrusted LLM output: show it as data.
type StudyProgressEvidenceResult struct {
	Assessment  string `json:"assessment"`
	Description string `json:"description"`
	Assisted    bool   `json:"assisted"`
	CreatedAt   string `json:"createdAt"`
}

// StudyProgressConceptResult is one concept of StudyProgressResult. Name is
// untrusted LLM output: show it as data.
type StudyProgressConceptResult struct {
	Name            string                        `json:"name"`
	Status          string                        `json:"status"`
	AssistanceCount int                           `json:"assistanceCount"`
	EvidenceCount   int                           `json:"evidenceCount"`
	UpdatedAt       string                        `json:"updatedAt"`
	Evidence        []StudyProgressEvidenceResult `json:"evidence"`
}

// StudyProgressResult is returned by GetStudySessionProgress: what the tutor
// has observed in the session, grouped for the user. It is the tutor's
// estimate; every group is a list, never null.
type StudyProgressResult struct {
	Demonstrated  []StudyProgressConceptResult `json:"demonstrated"`
	ExplainedOnly []StudyProgressConceptResult `json:"explainedOnly"`
	Difficulties  []StudyProgressConceptResult `json:"difficulties"`
	NeedsReview   []StudyProgressConceptResult `json:"needsReview"`
}

// GetStudySessionProgress returns the session's progress: the concepts the
// tutor observed, grouped, each with the proofs behind its status.
func (a *App) GetStudySessionProgress(sessionID string) (StudyProgressResult, error) {
	progress, err := a.study.GetSessionProgress(a.ctx, sessionID)
	if err != nil {
		return StudyProgressResult{}, err
	}
	return StudyProgressResult{
		Demonstrated:  toStudyProgressConceptResults(progress.Demonstrated),
		ExplainedOnly: toStudyProgressConceptResults(progress.ExplainedOnly),
		Difficulties:  toStudyProgressConceptResults(progress.Difficulties),
		NeedsReview:   toStudyProgressConceptResults(progress.NeedsReview),
	}, nil
}

func toStudyProgressConceptResults(concepts []domainstudy.ProgressConcept) []StudyProgressConceptResult {
	results := make([]StudyProgressConceptResult, len(concepts))
	for i, concept := range concepts {
		proofs := make([]StudyProgressEvidenceResult, len(concept.Evidence))
		for j, proof := range concept.Evidence {
			proofs[j] = StudyProgressEvidenceResult{
				Assessment:  string(proof.Assessment),
				Description: proof.Description,
				Assisted:    proof.Assisted,
				CreatedAt:   proof.CreatedAt.Format(time.RFC3339),
			}
		}
		results[i] = StudyProgressConceptResult{
			Name:            concept.Name,
			Status:          string(concept.Status),
			AssistanceCount: concept.AssistanceCount,
			EvidenceCount:   concept.EvidenceCount,
			UpdatedAt:       concept.UpdatedAt.Format(time.RFC3339),
			Evidence:        proofs,
		}
	}
	return results
}
