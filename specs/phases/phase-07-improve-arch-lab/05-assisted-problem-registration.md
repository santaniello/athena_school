# Phase 7.5 — Assisted Problem Registration

> **Status: draft, not designed.** Only the direction below was discussed. Every open question must
> be settled in a design session before this is implemented.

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

## Open questions

- Is the fetched reference text stored with the problem (`reference_url`, `reference_md`)? If so,
  does it feed the generation of challenges, the evaluation, or neither?
- What happens when the link fails to fetch: fall back to the name alone, or stop and tell the user?
- Cost and progress: one model call per fill; cancel behavior while it runs.
- Does the model's output go through the 7.4 validation as-is, or is it repaired first?
