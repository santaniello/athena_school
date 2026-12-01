# Phase 7.5 — Assisted Problem Registration

> **Status: designed and implemented.** The open questions were settled in a design session; see
> Decisions.

## Goal

Spare the user from typing a problem by hand ([7.4](04-registered-canonical-problems.md)). The user
gives a name and, optionally, a reference link (an article explaining the problem); the app fills
the registration form and the user reviews it before saving.

## Direction agreed so far

- Input: the name (required) and an optional reference link.
- With a link, the page is fetched with the existing web fetcher (the one behind "import URL",
  spec 2.20) and converted to Markdown.
- The model structures the problem: names and summaries in English and Portuguese, level, `Core`
  and `Scale`, the same fields and rules as 7.4 decision 3.
- **The review step is mandatory and every field is editable.** A problem is immutable once saved
  (7.4 decision 2), so the review is the user's last chance to fix it.
- The model knows the classic problems; the link is optional grounding, not the source of truth.
  Links found in public lists are often paywalled or shortened (`bit.ly`) and may fail to fetch.

## Decisions

1. **The reference is not stored.** The fetched page only grounds the model for one fill and is
   discarded. No new column; a problem stays exactly the 7.4 fields.
2. **A link that fails does not stop the fill.** Any fetch failure (invalid, blocked, paywalled,
   empty) falls back to the name alone and the form shows a notice ("could not read the link").
   A cancelled context still fails. The page text is capped at 20,000 characters.
3. **No repair.** The answer is parsed leniently (code fence stripped): what fits is kept, an invalid
   level or missing field is left empty, and the 7.4 constructor validates only on **Register**, so
   field errors appear as in 7.4. An answer that is not JSON fails with `invalid_generation`.
4. **One model call per fill, in the existing generation slot.** `DraftCanonicalProblem` takes the
   slot of the challenge generation (so it cannot run with one) and `CancelChallengeGeneration`
   cancels it. While it runs the button becomes **Cancel**; a cancelled fill leaves the form as the
   user had it. Nothing is stored by a fill.

## Implementation

`ProblemDraftService` (`internal/application/exercise`) takes `web.Fetcher` and `llm.Provider`,
untrusted text goes in escaped tags like the other prompts. The binding is
`App.DraftCanonicalProblem(name, url)`; the registration dialog gains a "Fill with AI" section
(name, optional link) that fills every field, all editable.
