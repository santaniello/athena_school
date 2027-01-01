# Phase 4.6 — Learning Summary: Domain and Persistence

## Goal

Lay the ground for a **Learning summary**: an LLM-written account of what the user learned in a
study session so far (concepts learned, key points and definitions, difficulties and gaps),
generated on demand, stored one per session and flagged as stale when the session moves on.

This spec only adds the domain rules and the storage. Generation is spec 4.7 and the dialog is
spec 4.8; nothing is visible to the user yet.

It is called **Learning summary** in code and UI, never bare "Summary", so it is never confused
with the conversation summary of compaction (spec 2.24) or with the derived Session progress view
(spec 4.4, which lists "a summary written by the model" as out of scope).

## Decisions

1. **Owned by `study`.** Every input (messages, conversation summary, concepts, evidence) is study
   data, and the learning summary goes with its session. No new bounded context and no `*source`
   adapter.
2. **One per session, replaced when generated again,** like `topic_insights` (spec 5.4). There is
   no history: the latest one is what the user wants to read.
3. **Stale detection without the LLM.** The stored summary keeps a fingerprint of its input:
   SHA-256 of the assistant language, the id of the session's latest message and, for each
   concept sorted by name, its name, status, `UpdatedAt` and the time of its newest proof.
   - Messages are append-only, so the latest id moves exactly when a message arrives; a count
     would mean reading every message.
   - The concept part covers a race: evidence is written in its own transaction after the reply
     (4.4 decision 7), so a summary generated in between would otherwise never look stale.
   - Compaction is left out (it changes no content) and so are notes (supporting material, they
     do not change what was learned).
   - The fingerprint is computed from the input actually read, before the model call, so a
     message that arrives during generation correctly shows the result as stale.
4. **Format validated in the domain.** The content is Markdown with three required level-2
   headings, which the application chooses per language. `ValidateLearningSummary(content,
   headings)` requires each heading as a line of its own, exactly once and in order, each followed
   by a non-blank body before the next heading (a line such as `- none` counts), non-blank content
   and at most `MaxLearningSummaryRunes` (16000) runes. Lines inside fenced code blocks (``` or
   ~~~, closed by the same marker at least as long) are body, never headings, so a heading inside
   a code block does not count as a section.
5. **Splitting the conversation for a budget.** `SplitForBudget(messages, budget)` keeps the
   newest messages whose summed `EstimateTokens(content)` fits the budget and returns the older
   ones as overflow, both in conversation order. The newest message is always kept, even when it
   alone exceeds the budget (the prompt renderer truncates it). Spec 4.7 folds the overflow
   instead of dropping it.

## Domain

`internal/domain/study/learning_summary.go`:

- `LearningSummary{SessionID, Content, Model, Language, Fingerprint, CreatedAt}`.
- `LearningSummaryView{Current *LearningSummary; Stale bool}`.
- `ErrLearningSummaryNotFound`, `ErrInvalidLearningSummary`, `ErrNothingToSummarize` (the
  session has no conversation summary and no user message).
- `MaxLearningSummaryRunes = 16000`.
- `LearningSummaryRepository{Get(ctx, sessionID); Save(ctx, summary)}`.
- `LearningSummaryFingerprint(language, lastMessageID string, concepts []ConceptState, evidence
  []Evidence) string`.
- `ValidateLearningSummary(content string, headings []string) error`.
- `SplitForBudget(messages []Message, budget int) (overflow, kept []Message)`.

## SQLite

```sql
CREATE TABLE IF NOT EXISTS learning_summaries (
  session_id  TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
  content     TEXT NOT NULL,
  model       TEXT NOT NULL,
  language    TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  created_at  TEXT NOT NULL
);
```

`LearningSummaryRepository` (`Get` returns `ErrLearningSummaryNotFound`; `Save` upserts with
`ON CONFLICT(session_id) DO UPDATE`). The reset clears the table.

## Acceptance Criteria

- The fingerprint changes when the language, the latest message id, a concept's status or
  `UpdatedAt`, or a concept's newest proof time changes; it does not depend on the order of the
  concepts or the proofs.
- Validation rejects blank content, content over the cap, a missing, duplicated or out-of-order
  heading, a heading with an empty body, and headings that only appear inside a code block; it
  accepts the three sections in order, with code blocks in their bodies.
- The split keeps everything when it fits, moves the oldest messages to the overflow when it does
  not, and always keeps the newest message.
- The repository round-trips a summary, replaces it on a second save, loses it with its session
  and with the reset.

## Out of scope

Generation, the prompt and the model task (4.7); the bindings and the dialog (4.8).
