# Phase 7.6 — Generate on Registration

> **Status: draft, not designed.** Only the direction below was discussed. Every open question must
> be settled in a design session before this is implemented.

## Goal

When a problem is saved ([7.4](04-registered-canonical-problems.md)), its challenge at the
problem's own level is generated and stored right away, with its rubric, instead of on the first
**Start** ([7.3](03-canonical-interviews.md) decision 4).

## Direction agreed so far

- Only the problem's own level (its `Level`) is generated on save: one model call per problem.
- The other difficulties stay lazy: they are generated on demand from the Start dialog, exactly as
  7.3 does today (`GenerateCanonical`).

## Open questions

- If the generation fails, is the problem still saved (with its level "Not generated") or is the
  registration rolled back?
- Is the generation synchronous to the save (a progress dialog) or in the background with a status
  on the row?
- How it shares the one-generation-at-a-time slot and **Cancel** of the catalog.
- Interaction with 7.4 decision 8 (no delete while generating).
