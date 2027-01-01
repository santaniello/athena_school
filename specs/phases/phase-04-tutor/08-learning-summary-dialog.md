# Phase 4.8 — Learning Summary: Dialog

## Goal

A **Learning summary** button in the study chat opens a dialog that shows the stored Learning
summary of spec 4.7, generates it, flags it when stale and regenerates it.

## Decisions

1. **One generation at a time,** with a dedicated generation slot (like mind maps): a second
   request while one runs returns `generation_in_progress`, and `CancelLearningSummaryGeneration`
   cancels the running one. The state carries a `generating` flag so a dialog reopened during a
   generation shows it. When a generation ends (with or without success), the binding emits
   `learning-summary:finished` with `{sessionId}` so an open dialog reads the state again.
2. **Stable error codes** in a JSON `LearningSummaryError{code, message}`: `invalid_input`,
   `session_not_found`, `nothing_to_summarize`, `invalid_generation`, `generation_in_progress`,
   `cancelled`, `timeout`, `unavailable`, `internal`.
3. **Dialog states:** loading, empty (Generate), generating (Cancel), ready (date, model,
   Regenerate), stale (a notice plus Regenerate) and error (a message per code plus Try again,
   keeping a previous summary visible).
4. **Safe Markdown.** The content is untrusted LLM output: links become plain text and images
   become their alt text, as in the conversation summary dialog. Those components move into a
   shared `SafeMarkdown`.
5. **During a tutor reply** Generate and Regenerate are disabled, and the dialog reads the state
   again when the stream ends (like Session progress).
6. **Language.** The dialog has its own i18next namespace (`learningSummary`, `en` and `pt`) that
   follows the profile's assistant language. The **Learning summary** button is outside the
   dialog and stays English, like the other chat controls; it sits between **View summary** and
   **Session progress** and is always enabled.

## Interface

`internal/interfaces/desktop/learning_summary.go`: `GetLearningSummary(sessionID)`,
`GenerateLearningSummary(sessionID)` → `LearningSummaryStateDTO{summary *LearningSummaryDTO,
stale, generating}` with `LearningSummaryDTO{content, model, language, createdAt}` (RFC 3339),
and `CancelLearningSummaryGeneration()`. Wiring with `WithLearningSummaryService`.

Frontend: `lib/learning-summary.ts`, `components/learning-summary-dialog.tsx`,
`components/safe-markdown.tsx`, `i18n/locales/learning-summary-{en,pt}.ts`, and the button in
`StudyChatScreen`.

## Acceptance Criteria

- Each domain/application error maps to its code; a busy slot returns `generation_in_progress`
  and the state reports `generating`.
- The dialog shows each state above; Cancel cancels; links and images are not rendered as such.
- `en` and `pt` have the same keys.
