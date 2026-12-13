package study

import (
	domainllm "github.com/santaniello/athena/internal/domain/llm"
	domainstudy "github.com/santaniello/athena/internal/domain/study"
)

// SummaryWindow reports the context window of the model currently chosen for
// a task (conversation summaries unless built with NewModelWindow), from the
// in-memory model catalog. It never does I/O, so it is safe on the send path;
// an unknown length falls back to domainstudy.SummaryModelWindowTokens
// (spec 2.31, decision 8).
type SummaryWindow struct {
	models   domainllm.ModelResolver
	contexts domainllm.ModelContextResolver
	task     domainllm.TaskType
}

// NewSummaryWindow creates a SummaryWindow that resolves the conversation
// summary model through models and its length through contexts, both on
// every call.
func NewSummaryWindow(models domainllm.ModelResolver, contexts domainllm.ModelContextResolver) *SummaryWindow {
	return NewModelWindow(models, contexts, domainllm.TaskConversationSummary)
}

// NewModelWindow creates a SummaryWindow for the model of task, such as the
// learning summary one (spec 4.7).
func NewModelWindow(models domainllm.ModelResolver, contexts domainllm.ModelContextResolver, task domainllm.TaskType) *SummaryWindow {
	return &SummaryWindow{models: models, contexts: contexts, task: task}
}

// Tokens returns the context length of the task's model, or the default when
// the catalog does not know it yet.
func (w *SummaryWindow) Tokens() int {
	model := w.models.ModelFor(w.task)
	if length, ok := w.contexts.CachedContextLength(model); ok && length > 0 {
		return length
	}
	return domainstudy.SummaryModelWindowTokens
}
