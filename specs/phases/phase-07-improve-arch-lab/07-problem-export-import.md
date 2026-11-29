# Phase 7.7 — Problem Export and Import

> **Status: draft, not designed.** Only the direction below was discussed. Every open question must
> be settled in a design session before this is implemented.

## Goal

Make re-entering the registered problems after a reset, or on another machine, a single step. The
reset still wipes everything; nothing comes back unless the user imports a file.

## Direction agreed so far

- **Export** writes the registered problems' definitions (names, summaries, level, `Core`, `Scale`,
  and the reference link if 7.5 stores one) to a file the user chooses.
- **Import** reads such a file and registers each problem through the same validation as 7.4.
- Only definitions travel. Challenges, rubrics, attempts and History do not: an imported problem is
  a new problem with a new id ([7.4](04-registered-canonical-problems.md) decisions 5 and 6), and its
  challenges are generated again.
- It is not a hidden seed: the app never imports on its own.

## Open questions

- File format and versioning.
- A name that already exists (7.4 decision 4): skip, fail the whole import, or report per problem?
- Does import trigger the generation of 7.6 for every problem (one call each)?
