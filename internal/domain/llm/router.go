package llm

// TaskType identifies the kind of work a Chat/ChatStream call is for. It
// drives model routing via TierFor.
type TaskType string

// Task types recognized by TierFor. Future specs (challenge, interview) add
// their own use of these as they are built.
const (
	TaskOnboarding          TaskType = "onboarding"
	TaskStudy               TaskType = "study"
	TaskChallengeFeedback   TaskType = "challenge_feedback"
	TaskInterviewEvaluation TaskType = "interview_evaluation"
	TaskComplexReasoning    TaskType = "complex_reasoning"
	// TaskQueryEnrichment is a short, non-streamed generation used to
	// enrich a retrieval query (see domainknowledge.QueryEnricher) — never
	// shown to the user, so it is routed cheap like onboarding.
	TaskQueryEnrichment TaskType = "query_enrichment"
	// TaskNoteFormatting rewrites an imported note into clean Markdown
	// before chunking (see specs/phases/phase-02-knowledge-engine/
	// 20-import-review-and-formatting.md). Unlike TaskQueryEnrichment, its
	// output is persisted and read by the user, so it is routed medium like
	// a user-facing reply, not cheap like a hidden retrieval helper.
	TaskNoteFormatting TaskType = "note_formatting"
	// TaskConversationSummary folds old study messages into the persisted
	// conversation summary (see specs/phases/phase-02-knowledge-engine/
	// 24-conversation-summary.md). It is a background, non-streamed call whose
	// output is never shown as a reply, so it is routed cheap.
	TaskConversationSummary TaskType = "conversation_summary"
	// TaskArchitectureLab serves every AI call of the Architecture Lab:
	// challenge generation, hints, and diagram and defense evaluation (see
	// specs/phases/phase-03-architecture-lab/06-01-challenge-generation.md).
	// Its output is read by the user, so it is routed medium.
	TaskArchitectureLab TaskType = "architecture_lab"
	// TaskQuiz generates an Interactive Quiz from a study session (see
	// specs/phases/phase-03-architecture-lab/21-interactive-quiz-core.md). Its
	// output is read by the user, so it is routed medium.
	TaskQuiz TaskType = "quiz"
	// TaskMindMap generates a mind map from a study session (see
	// specs/phases/phase-03-architecture-lab/24-mind-map.md). Its output is
	// read by the user, so it is routed medium.
	TaskMindMap TaskType = "mind_map"
	// TaskProgressInsight writes the Athena Insights of a Progress topic (see
	// specs/phases/phase-05-progress/04-topic-insights.md). Its output is read
	// by the user, so it is routed medium.
	TaskProgressInsight TaskType = "progress_insight"
	// TaskLearningSummary writes the Learning summary of a study session (see
	// specs/phases/phase-04-tutor/07-learning-summary-generation.md). Its
	// output is read by the user, so it is routed medium.
	TaskLearningSummary TaskType = "learning_summary"
)

// Tier is a cost/capability class of model.
type Tier string

// Tiers recognized by ModelFor, from cheapest to most capable.
const (
	TierCheap   Tier = "cheap"
	TierMedium  Tier = "medium"
	TierPremium Tier = "premium"
)

// EmbeddingModel is the fixed model used for Provider.Embeddings.
// Embeddings do not go through the tier system.
const EmbeddingModel = "openai/text-embedding-3-small"

// FreeFallbackModel is OpenRouter's own auto-router between currently
// available free models. Chat/ChatStream retry against it once when the
// account has run out of credits, regardless of the task's tier.
const FreeFallbackModel = "openrouter/free"

var tierModels = map[Tier]string{
	TierCheap:   "openai/gpt-4o-mini",
	TierMedium:  "anthropic/claude-sonnet-4.5",
	TierPremium: "anthropic/claude-opus-4.5",
}

// TierFor maps a task type to its model tier. An unrecognized task type
// defaults to TierMedium rather than leaving it unrouted.
func TierFor(task TaskType) Tier {
	switch task {
	case TaskOnboarding, TaskQueryEnrichment, TaskConversationSummary:
		return TierCheap
	case TaskStudy, TaskChallengeFeedback, TaskNoteFormatting, TaskArchitectureLab, TaskQuiz, TaskMindMap, TaskProgressInsight, TaskLearningSummary:
		return TierMedium
	case TaskInterviewEvaluation, TaskComplexReasoning:
		return TierPremium
	default:
		return TierMedium
	}
}

// ModelFor returns the OpenRouter model ID to use for the given task.
func ModelFor(task TaskType) string {
	return tierModels[TierFor(task)]
}
