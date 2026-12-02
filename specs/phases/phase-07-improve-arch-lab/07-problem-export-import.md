# Phase 7.7 — Problem Export and Import

> **Status: implemented.** The open questions are settled in the Decisions below.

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

## Decisions

1. **Format:** a JSON file `{"version": 1, "problems": [...]}`. Each problem carries `name`, `summary`
   (`en`/`pt`), `level`, `core` and `scale`; no id, no time. Import refuses a file that is not JSON of
   this shape (`invalid_export_file`) or whose version is not 1 (`unsupported_export_version`). 7.5
   stores no reference link, so none travels.
2. **A name that already exists is skipped, per problem.** Import registers every valid problem,
   skips a name already taken (7.4 decision 4) and reports an invalid one with its rule. None of
   these stops the others; the result dialog lists each problem. An unexpected storage error stops
   the import (problems stored before it stay).
3. **Import does not generate.** It is a local insert; the challenge of each problem is generated on
   **Start**. This avoids one slow, paid model call per problem under the one-at-a-time slot.
4. **UI:** **Export** (disabled with no problems) and **Import** next to **New problem**. The file
   dialogs are the OS ones; cancelling does nothing.

## Implementation

`CanonicalProblemService.Export` and `Import` (application); bindings `ExportCanonicalProblems`
(writes with `0600`) and `ImportCanonicalProblems`; `ImportProblemsReportDialog` in the Interview
tab.
