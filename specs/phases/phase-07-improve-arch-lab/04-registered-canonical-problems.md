# Phase 7.4 — Registered Canonical Problems

## Goal

Move the canonical problems of [7.3](03-canonical-interviews.md) out of the code. A problem becomes
data the user registers, lists and deletes on the **Interview** tab; nothing ships with the app and
the reset of the local data ([1.13](../phase-01-desktop-mvp/13-reset-local-data.md)) wipes the
problems with everything else. Generation, the exam and History keep working as 7.3 defines them.

This is the first of four increments:

| Spec | Increment | Depends on |
|---|---|---|
| **7.4** (this) | Problems in the database, manual registration, list, delete | — |
| [7.5](05-assisted-problem-registration.md) | Fill the registration form from a name and an optional reference link | 7.4 |
| [7.6](06-generate-on-registration.md) | Generate the challenge at the problem's own level when it is saved | 7.4 |
| [7.7](07-problem-export-import.md) | Export and import the registered problems as a file | 7.4 |

## Findings that shape the design

- `internal/domain/exercise/canonical.go` holds the six problems of 7.3 as Go literals. Adding,
  removing or reviewing a problem is a code change and a release, and the reset cannot remove them.
- A problem is not a challenge. The problem (what the system must do, the scale per difficulty) is
  the input; a challenge is the statement and rubric the model generated from it. A problem has zero
  to three challenges, one per difficulty, generated on first use (7.3 decision 4).
- An attempt points to its challenge and to the rubric version it was evaluated against. Its score
  and feedback exist only while those rows exist.
- No Architecture Lab row is deleted today except by the reset: no foreign key of the Phase 3 tables
  cascades. Deleting a problem is the first deletion of a challenge.
- Interviews have no session, so they never appear in Progress (7.3). Deleting a problem changes
  nothing there.

## Decisions

1. **A problem is user data.** `canonical_problems` holds the problems; the code holds none. After
   the migration and after every reset the Interview tab is empty and invites the user to register
   the first problem. No seed, no default, no reset exclusion.
2. **A problem is immutable.** It can be registered, listed and deleted; it cannot be edited, not
   even its name. To fix anything the user deletes it and registers it again, which costs the
   problem's History (decision 6) and a new generation call on the next **Start**. A problem and its
   challenges therefore never disagree.
3. **Required fields**, validated by the domain constructor, the same rules 7.3 asserted in a test:
   - name in English and Portuguese, both non-blank;
   - one-line summary in English and Portuguese, both non-blank;
   - level (`Difficulty`), the tag shown in the catalog;
   - `Core`: 2 to 4 non-blank lines, in English;
   - `Scale`: a non-blank line for beginner, intermediate and advanced, in English.

   `Core` and `Scale` are only fed to the model and stay in English for consistent prompts, so the
   user types them in English in this increment ([7.5](05-assisted-problem-registration.md) fills
   them).
4. **Names are unique.** A registration whose English or Portuguese name matches, ignoring case and
   surrounding spaces, either name of an existing problem is refused.
5. **The id is a UUID** assigned at registration. Registering the "same" problem again yields a new
   id: nothing compares names or content with deleted problems.
6. **Delete cascades.** Deleting a problem deletes, in one transaction, its challenges, their rubric
   versions and criteria, and every attempt of those challenges (finished or in progress) with its
   submissions, evaluations, criterion results, hints and defense turns, then the problem. It cannot
   be undone; there is no archive and no score kept apart from its attempt.
7. **The confirmation states the cost.** Before deleting, the dialog shows what goes with the
   problem: the number of challenges and of attempts ("2 challenges, 4 attempts").
8. **No delete while generating.** While a challenge of that problem is being generated, deleting it
   is refused with a clear message. The one-generation-at-a-time slot of the catalog
   ([3.7](../phase-03-architecture-lab/07-challenge-catalog-ui.md) decision 8) knows which problem it
   is generating for.
9. **The Interview tab** gains a **New problem** button, opening the registration form in a dialog,
   and a **Delete** action on each row. The rows are sorted alphabetically by the name in the
   profile's language. Everything else on a row (summary, level tag, generated difficulties,
   attempts, **Start**, **History**) is unchanged.
10. **The migration drops the old interviews.** The challenges with a non-empty
    `canonical_problem_id` refer to slugs that stop existing. The migration deletes them with their
    rubrics and attempts, children first, the same treatment as 7.3 decision 11 (test data, no
    compatibility to keep). Practice challenges are not touched.
11. **The reset deletes the problems** after the challenges.

## Domain and application

`internal/domain/exercise/`:

```go
type CanonicalProblem struct {
    ID      string
    Name    LocalizedName
    Summary LocalizedName
    Level   Difficulty
    Core    []string
    Scale   map[Difficulty]string
    CreatedAt time.Time
}

func NewCanonicalProblem(id string, name, summary LocalizedName, level Difficulty,
    core []string, scale map[Difficulty]string, now time.Time) (CanonicalProblem, error)

type CanonicalProblemRepository interface {
    Create(ctx, CanonicalProblem) error             // ErrCanonicalProblemNameTaken
    List(ctx) ([]CanonicalProblem, error)
    Find(ctx, id string) (CanonicalProblem, error) // ErrCanonicalProblemNotFound
    DeletionImpact(ctx, id string) (DeletionImpact, error)
    Delete(ctx, id string) error                    // the cascade of decision 6
}
```

`CanonicalProblems()`, `FindCanonicalProblem` and the literals go away. New sentinels:
`ErrInvalidCanonicalProblem` (wrapped with the failing rule), `ErrCanonicalProblemNameTaken`.
`ErrCanonicalProblemNotFound` stays.

`internal/application/exercise`:

- A `CanonicalProblemService` with `Register`, `DeletionImpact` and `Delete`. `Register` assigns the
  UUID and the clock, builds through the constructor and stores.
- `CatalogService.ListCanonicalProblems` reads the repository instead of the code list and sorts by
  the name in the profile's language.
- `GenerationService.GenerateCanonical` finds the problem through the repository.

## SQLite

```sql
CREATE TABLE IF NOT EXISTS canonical_problems (
    id         TEXT PRIMARY KEY,
    name_en    TEXT NOT NULL,
    name_pt    TEXT NOT NULL,
    summary_en TEXT NOT NULL,
    summary_pt TEXT NOT NULL,
    level      TEXT NOT NULL,
    core       TEXT NOT NULL, -- JSON array of strings
    scale      TEXT NOT NULL, -- JSON object keyed by difficulty
    created_at TEXT NOT NULL
);
```

Name uniqueness (decision 4) is checked in the repository's `Create` against both columns, case
folded, inside the insert's transaction. The guarded migration of decision 10 runs once, before the
table is first used. The reset adds `DELETE FROM canonical_problems` after `challenges`.

## Desktop bindings and frontend

- Bindings in `internal/interfaces/desktop/exercise.go`: `RegisterCanonicalProblem(input)`,
  `CanonicalProblemDeletionImpact(id)`, `DeleteCanonicalProblem(id)`, thin, an error code per
  sentinel plus one for decision 8. `wailsjs` regenerated.
- `ArchitectureLabScreen`, Interview tab: the empty state, the **New problem** button, the
  registration dialog (names, summaries, level, 2–4 core lines, three scale lines; field errors from
  the backend codes), the delete confirmation with the counts of decision 7.
- `lib/exercise.ts` wrappers and DTO types. All text in the `lab` namespace, `en.ts` and `pt.ts`.

## Out of scope

Filling the form from a link or with the model (7.5), generating on save (7.6), export and import
(7.7), and any edit of a problem.

## Changes to earlier specs

- **7.3:** decision 2 (the list lives in code) and "The first six problems" no longer hold; the
  problems are registered (this spec). Decision 8's "one row per problem, in the list's order"
  becomes alphabetical order. Decision 11's "an interview with no canonical id is listed in neither
  tab" still holds.
- **1.13:** the reset also deletes `canonical_problems`.
