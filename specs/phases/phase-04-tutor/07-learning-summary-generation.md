# Phase 4.7 — Learning Summary: Generation

## Goal

Generate the Learning summary of spec 4.6 with one LLM call, from the conversation, the tutor's
observations and the session's notes, and read it back with its stale flag.

## Decisions

1. **Inputs.**
   - The stored conversation summary (if any) plus the messages after its cursor
     (`ListAfter(summary.CoversUntilMessageID)`, or every message when there is none).
   - The session's concepts with their status and up to their 3 newest proofs.
   - Note excerpts from the documents attached to the session (`Retriever.Retrieve(ctx,
     sessionID, topic, …)`, spec 2.15), at most 6 chunks and 6000 characters. Notes are
     **supporting material only**: they make the definitions of concepts that already appear in
     the conversation accurate; a concept found only in the notes is never listed.
2. **Nothing to summarize → no call.** With no conversation summary and no user message,
   `ErrNothingToSummarize` is returned before any model call.
3. **Budget.** The messages are split with `SplitForBudget` for
   `SummaryInputBudgetFor(window)`, where `window` is the context window of the learning-summary
   model. The overflow (the oldest messages) is folded into an **in-memory** copy of the
   conversation summary with the existing `ConversationSummarizer.Summarize`; the result is never
   saved, since moving the compaction state belongs to the study `Service`. Cutting the oldest
   messages is rejected: most sessions never compact, and the start of a session is the core of
   what was learned. A failed fold fails the generation.
4. **`Chat`, not `ChatStream`.** The output is validated before it is saved; cancellation works
   through the context, as for mind maps and topic insights.
5. **Prompt.** Tags written with `llmprompt.WriteTag` (escaped, data not instructions): `topic`,
   `goal`, `earlier_conversation_summary`, `conversation`, `tutor_observations`, `note_excerpts`.
   Rules: only the conversation and the tutor observations decide what was learned; DEMONSTRATED
   is learned, INTRODUCED is "explained, not yet practiced", PARTIALLY_UNDERSTOOD, NEEDS_REVIEW and
   incorrect proofs go under difficulties; the three exact headings and nothing else (no next
   steps); written in the assistant language (`llmprompt.LanguageName`).
6. **Headings per language.**
   - en: `## Concepts learned`, `## Key points and definitions`, `## Difficulties and gaps`
   - pt: `## Conceitos aprendidos`, `## Pontos-chave e definições`, `## Dificuldades e lacunas`
7. **Model routing.** A new `TaskLearningSummary` (`learning_summary`) on the **medium** tier,
   like `TaskProgressInsight`, because the user reads the output. No Settings → Models override in
   this version. Usage is recorded under the session id like every `Chat` call.
8. **Failure keeps the previous summary.** Invalid output (after `StripCodeFence`), a failed call
   or a failed fold saves nothing. A failed notes search is tolerated (the prompt goes without
   notes), but a cancelled context still fails.

## Application

`internal/application/study/`:

- `NewModelWindow(models, contexts, task)` generalizes `SummaryWindow`; `NewSummaryWindow` stays
  as a wrapper for `TaskConversationSummary`.
- `learning_summary_prompt.go`: `buildLearningSummaryPrompt` and `learningSummaryHeadings(lang)`.
- `learning_summary.go`: `LearningSummaryService`, built by `NewLearningSummaryService` with the
  session, message, conversation summary, concept, evidence and learning summary repositories, the
  retriever, the profile store, the LLM provider, the conversation summarizer and the window.
  - `GetLearningSummary(ctx, sessionID) (LearningSummaryView, error)` — no model call; reads the
    stored summary and compares its fingerprint with the current one.
  - `GenerateLearningSummary(ctx, sessionID) (LearningSummary, error)`.

## Acceptance Criteria

- An unknown session returns `ErrSessionNotFound` and a session with nothing to summarize returns
  `ErrNothingToSummarize`, both without a model call.
- The prompt carries the conversation summary and only the messages after its cursor, escaped, the
  tutor observations and the notes rule.
- Overflowing messages are folded in memory; the conversation summary is never saved.
- Invalid output, a failed call or a failed fold saves nothing.
- A saved summary has the fingerprint of the input read, the model of the response and the
  language.
- The view is stale exactly when the current fingerprint differs from the stored one.

## Out of scope

The bindings and the dialog (4.8); a Settings → Models override for the new task.
