# Phase 7.6 — Generate on Registration

## Goal

When a problem is saved ([7.4](04-registered-canonical-problems.md)), its challenge at the
problem's own level (`Level`) is generated and stored right away, with its rubric, instead of on the
first **Start** ([7.3](03-canonical-interviews.md) decision 4).

## Findings that shape the design

- The backend already has what this needs: `RegisterCanonicalProblem` stores the problem and
  `GenerateCanonicalChallenge(problemId, difficulty)` generates or reuses the challenge, under the
  one-generation-at-a-time slot, with `CancelChallengeGeneration`. The increment is frontend only.
- Registering is a local insert; generating is a slow model call that can fail or be cancelled. The
  two must not be tied together: a failed generation is the state the problem is in today, and
  **Start** already recovers from it.
- The slot has no queue: a second generation that finds it busy is refused (`generation_in_progress`).

## Decisions

1. **The save always wins.** Registration is never rolled back. If the generation fails, is
   cancelled or finds the slot busy, the problem stays and its level shows "Not generated"; **Start**
   generates it later, as in 7.3.
2. **Synchronous, in the dialog**, like the assisted fill of [7.5](05-assisted-problem-registration.md).
   After the problem is stored the dialog stays open, its form read-only, with a progress message and
   **Cancel generation**. It closes when the generation ends or is cancelled. Nothing new appears on
   the catalog row: no "generating" status, no events, no polling.
3. **Same slot, same Cancel.** The generation goes through `GenerateCanonicalChallenge`, so it takes
   the slot with the problem id as its subject. With the slot busy it is skipped (no queue) and the
   dialog says the challenge will be generated on **Start**. **Cancel generation** calls
   `CancelChallengeGeneration` and stops only the generation, never the registration.
4. **A failure keeps the dialog open** with the error and a note that the problem was saved; the user
   closes it. Closing the dialog, by any way, after the problem is stored leaves it in the list and
   reloads the list; closing it during the generation also cancels the generation.
5. **7.4 decision 8 is unchanged** (no delete while generating). The open dialog already prevents a
   click on **Delete**; the backend guard stays as the backstop.
6. **Only the problem's own level** is generated, one model call per problem. The other difficulties
   stay lazy, from the **Start** dialog.

## Changes to earlier specs

- **7.3 decision 4:** the challenge at the problem's own level is no longer generated "when first
  used" but when the problem is saved; the other difficulties still are.
- **7.4:** the registration dialog continues into the generation of decision 2 above.

## Implementation

`RegisterCanonicalProblemDialog` (frontend only): after `registerCanonicalProblem` returns the id it
calls `generateCanonicalChallenge(id, level)`. `onRegistered` now means "stored and done": the screen
closes the dialog and reloads the list. New text under `canonical.form.generate` in `en.ts` and
`pt.ts`. No backend, binding or migration change.

## Tasks

- [x] Dialog: generate after the save, progress and **Cancel generation**, form read-only
- [x] Dialog: failure and busy slot keep it open with a saved note; closing cancels the generation
- [x] Texts in English and Portuguese
- [x] Docs: CHANGELOG and `lib/documentation.ts`

## Acceptance Criteria

- Saving a valid problem generates and stores the challenge at its level (one model call) and the
  row shows that difficulty as generated.
- A failed generation leaves the problem saved, shows the error and the saved note, and **Start**
  generates it later.
- **Cancel generation** stores no challenge and keeps the problem in the list, with no error shown.
- With the slot busy the problem is saved, the generation is skipped with a note, no error shown.
- A refused registration (invalid field, name taken) starts no generation.
- The other two difficulties stay "Not generated" until **Start**.
- Frontend tests, coverage, lint, typecheck, `npx prettier --check .` and Stryker on the changed
  files pass.

## Out of scope

- Generating the other difficulties at registration.
- Generating on import ([7.7](07-problem-export-import.md) decides that).
- Background generation, a queue or a status on the row.
- Any change to the slot, the backend or 7.4 decision 8.
