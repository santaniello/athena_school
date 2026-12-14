# Phase 1.16 — Factory reset

## Goal

The Settings screen offers **two kinds of reset**, and the user picks one
after reading what each deletes and what each keeps. The first is the
existing [Reset local data](13-reset-local-data.md); the second also erases
the user's registration (the onboarding profile) and the OpenRouter key, so
the app returns to its first-launch state. This matters for the coming
backup and restore: a restore target must be able to start from a truly
empty installation.

## Scope

| | Reset local data | Factory reset |
|---|---|---|
| Study sessions, messages, folders | deleted | deleted |
| Knowledge base, Architecture Lab, quizzes, mind maps, study plans, canonical problems | deleted | deleted |
| In-memory vector index | emptied | emptied |
| LLM usage history (`usage`) | kept (detached from sessions) | **deleted** |
| Onboarding profile (`~/.athena/profile.json`) | kept | **deleted** |
| OpenRouter key (`openrouter_key` in `~/.athena/config.yaml`) | kept | **deleted** |
| Model choices, pass score, logging (rest of `config.yaml`) | kept | kept (preferences, not registration) |

After a factory reset the app reloads and, because there is no key and no
profile, lands on the key gate and then onboarding.

## Design

- `internal/domain/reset` gains `Scope` (`ScopeContent`, `ScopeFactory`);
  `Resetter.Reset(ctx, scope)`. The SQLite adapter runs the same single
  transaction for both and, for `ScopeFactory`, also `DELETE FROM usage`,
  so the database part is atomic.
- `profile.Store` gains `Delete() error`, idempotent (a missing file is not
  an error).
- `application/reset.Service` keeps `ResetLocalData` and gains
  `FactoryReset`. Order: SQLite first, then the vector index (a failure is
  only logged, as today), then the profile, then the key. If a later step
  fails, what is left is still a working install (for example the profile is
  gone but the key is still there), never a half-erased database. The key is
  cleared by loading the config, emptying `OpenRouterKey` and saving it back,
  so the other settings survive.
- The Wails binding `FactoryReset` calls the use case, empties the live LLM
  client's key (`SetAPIKey("")`) and reloads the app, like `ResetLocalData`.
- No new port was needed for the key: `config.Store` already loads and saves.

## UI

The Danger zone offers one **Reset…** button. The dialog lists both options
as selectable cards, each with a "Deletes" and a "Keeps" list in plain
words. Nothing is preselected and the confirm button stays disabled until the
user chooses; its label names the choice ("Yes, reset local data" / "Yes,
factory reset"). Both are irreversible and the copy says so; the factory
option also warns that a new OpenRouter key and a new onboarding will be
required.

## Known risks

- A factory reset during an in-flight study stream errors that stream
  (accepted, same as spec 13).
- The profile and key files are removed after the database commit, so a
  failure between the steps leaves content erased but registration intact.
  The error is shown inline and the user can run the reset again.

## Acceptance Criteria

- The dialog shows both resets with what each deletes and keeps, and nothing
  runs until one is chosen and confirmed
- Reset local data behaves exactly as in spec 13
- Factory reset deletes everything of spec 13 plus `usage`, `profile.json`
  and the OpenRouter key, and keeps the other `config.yaml` settings
- After a factory reset the app reloads on the key gate / onboarding
- A failed reset shows an inline error and does not reload the app
