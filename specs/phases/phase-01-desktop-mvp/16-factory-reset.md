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
  `FactoryReset`. Order: suspend the LLM calls, then SQLite, then the vector
  index (a failure is only logged, as today), then the profile, then the key
  (on disk and in the live client), then resume the calls. If a later step
  fails, what is left is still a working install (for example the profile is
  gone but the key is still there), never a half-erased database. The key is
  cleared by loading the config, emptying `OpenRouterKey` and saving it back,
  so the other settings survive.
- Suspending the calls goes through the `llm.CallSuspender` port, which the
  OpenRouter client implements: new calls fail with `ErrCallsSuspended`, the
  running ones are cancelled, and the reset waits (up to 30 s) until they
  have returned, usage recording included. Without it, a stream or a
  generation still running would record its usage after the
  `DELETE FROM usage`, and with the old key. If the calls do not return in
  time, the reset gives up before erasing anything. On success the calls stay
  suspended until the live key is empty, so none starts with the old key in
  between; on a registration failure they resume with the key that is still
  on disk (see below).
- Both resets clear SQLite and the vector index holding the knowledge
  index's mutation reservation (`IndexLoader.AwaitMutation`, waiting up to
  30 s), the same one an import holds from its commit to its `store.Add`.
  Otherwise an import could publish its chunks right after the
  `ReplaceAll(nil)` and leave the index non-empty. If an import keeps it
  past the wait, the reset gives up before erasing anything. In a factory
  reset the import's LLM calls are already cancelled, so it lets go quickly.
- A failure after the content is erased (profile or key) is wrapped in
  `reset.ErrRegistrationNotErased`. The LLM calls then resume with the old
  key on purpose: it is still on disk, and the live client must match what
  Settings and the key gate read from there.
- `config.Store.Save` writes to a temporary file and renames it over
  `config.yaml`, so a failed write cannot truncate the file and lose the
  settings the factory reset promises to keep.
- The Wails binding `FactoryReset` calls the use case and reloads the app,
  like `ResetLocalData`. It also reloads on `ErrRegistrationNotErased`,
  logging the error, so the UI never keeps showing study data that is
  already gone; only a failure before anything was erased returns without
  reloading.
- No new port was needed for the key on disk: `config.Store` already loads and saves.

## UI

The Danger zone offers one **Reset…** button. The dialog lists both options
as selectable cards, each with a "Deletes" and a "Keeps" list in plain
words. Nothing is preselected and the confirm button stays disabled until the
user chooses; its label names the choice ("Yes, reset local data" / "Yes,
factory reset"). Both are irreversible and the copy says so; the factory
option also warns that a new OpenRouter key and a new onboarding will be
required. A reset that fails shows its error inside the dialog, next to the
actions, keeping the choice so it can be confirmed again.

## Known risks

- A factory reset during an in-flight study stream or generation cancels it,
  and that operation reports an error (accepted, same as spec 13).
- The profile and key files are removed after the database commit, so a
  failure between the steps leaves content erased but registration intact.
  The app reloads anyway (the error goes to the log). What the user can do
  next depends on the step that failed:
  - **Deleting the profile failed**: profile and key are both still there,
    so the app reloads into its normal screens, empty. The user opens
    Settings and runs the factory reset again.
  - **Clearing the key failed** (`config.yaml` could not be read or
    written): the profile is already gone but the key is still saved, so the
    app skips the key gate and reloads on onboarding, not Settings. The user
    first fixes what blocks `config.yaml` (its permissions, a full disk, or
    YAML edited by hand that no longer parses; the log names the error),
    then completes onboarding to reach Settings again, and runs the factory
    reset again there.
- A reset waits for a running import to leave the knowledge index. Reset
  local data does not cancel the import's LLM calls, so during a long import
  it can give up after 30 s; the user retries once the import is done.

## Acceptance Criteria

- The dialog shows both resets with what each deletes and keeps, and nothing
  runs until one is chosen and confirmed
- Reset local data behaves exactly as in spec 13
- Factory reset deletes everything of spec 13 plus `usage`, `profile.json`
  and the OpenRouter key, and keeps the other `config.yaml` settings
- After a factory reset the app reloads on the key gate / onboarding
- A reset that fails before erasing anything shows an inline error and does
  not reload the app
- A factory reset that erased the content but failed on the profile or key
  still reloads the app
- No LLM call running during a factory reset records usage after the usage
  history is deleted
