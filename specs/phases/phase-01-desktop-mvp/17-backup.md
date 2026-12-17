# Phase 1.17 — Backup

## Goal

A **Backup** section in the left menu lets the user export the study content
to a file and restore it later. The backup never contains the user's
registration data (the onboarding profile) nor the OpenRouter key, and a
restore never touches them either.

## Scope

| | In the backup |
|---|---|
| Sessions, messages, folders, knowledge, Architecture Lab, quizzes, mind maps, study plans, evidence, canonical problems (the whole `athena.db`) | yes |
| LLM usage history (`usage`) | yes |
| Preferences of `config.yaml` (models, pass score, logging) | yes, **without `openrouter_key`** |
| Onboarding profile (`~/.athena/profile.json`) | **no** |
| OpenRouter key | **no** |
| `session.json`, `logs/`, the in-memory vector index | no (the index is rebuilt from the database) |

## File

`athena-backup-YYYYMMDD-HHMMSS.zip` (mode `0600`) in `~/.athena/backups`
(mode `0700`), holding:

- `manifest.json` — `formatVersion`, `appVersion`, `schemaVersion` (number of
  migrations), `createdAt`.
- `athena.db` — a consistent snapshot made with `VACUUM INTO`.
- `settings.json` — the preferences, serialized without the key field.

## Design

- `internal/domain/backup`: `Manifest`, `Info`, the errors `ErrNotFound`,
  `ErrExists`, `ErrIncompatible` and `ErrInvalid`, and the ports `Snapshotter`,
  `Restorer` and `Archive`.
- `internal/application/backup.Service`: `Create`, `List`, `Delete`,
  `Restore`.
  - `Create` snapshots the database, takes the preferences from the config
    with the key emptied, and writes the archive.
  - `Restore` rejects a backup whose `schemaVersion` is newer than the app's,
    first creates an automatic backup of the current state (a restore is
    destructive), restores the database, reloads the vector index and merges
    the stored preferences into the current config, **keeping the current
    key**. The current profile is never read or written.
- `internal/infrastructure/sqlite`: `Snapshotter` (`VACUUM INTO`) and
  `Restorer`. The snapshot file is made owner-only (0600). The restore first
  checks, read-only and before any migration, that the file holds the core
  Athena tables (`usage`, `sessions`, `messages`, `folders`) and refuses
  anything else with `ErrInvalid`, so an empty or foreign SQLite file cannot
  wipe the live content. It then copies the pages with the driver's restore
  (a single write transaction on the live connection), so a failure leaves
  the data untouched, and no table list is kept by hand.
- `internal/infrastructure/backupfile`: the zip `Archive`. Backup names are
  validated against path traversal, only the known entries are read, and the
  uncompressed database size is capped, on create as well as on open, so a
  stored backup can always be opened. A backup is published with a hard
  link, so creating one whose name is taken (names have a one-second
  resolution) fails with `ErrExists` instead of replacing the earlier file.
- Wails bindings `CreateBackup`, `ListBackups`, `RestoreBackup(name)`,
  `DeleteBackup(name)`; a successful restore reloads the app.

## UI

A **Backup** item in the footer group of the menu (English, no i18next, like
Settings). The screen has a **Create backup** button, a note that the profile
and the OpenRouter key are never included, and the list of backups (date,
size, app version) with **Restore** and **Delete**. Restore asks for
confirmation, saying the current content is replaced and that an automatic
backup is made first. Errors show inline and do not reload the app.

## Known risks

- Backups live on the same disk as the data, so they do not protect against
  losing the disk. Importing a file from elsewhere is out of scope; copying a
  zip into `~/.athena/backups` works as a workaround.
- A restore during an in-flight study stream errors that stream (same as
  specs 13 and 16). The restore waits for the AI provider calls to return, but
  not for what a use case writes to the database after the call, so a very
  narrow window remains where such a write lands on the restored data. Closing
  it needs a barrier around the whole use case (tracked in a GitHub issue).
- If the preferences cannot be saved after the database was restored, the
  content is already replaced: the restore is partial. The app still reloads,
  the failure is logged, and the automatic safety backup allows a manual
  recovery.

## Acceptance Criteria

- The Backup section creates, lists, restores and deletes backups
- A backup file contains no profile and no OpenRouter key
- A restore keeps the current profile and OpenRouter key and replaces the
  study content, usage history and preferences
- A backup from a newer schema is refused with a clear message
- A restore that fails before the database is replaced leaves the data
  untouched and does not reload the app. If only saving the preferences fails
  afterwards, the content is restored, the app reloads and the failure is
  logged
- A file that is not an Athena database is refused and changes nothing
- Creating a backup never replaces an existing one, and a backup whose
  database is over the size cap is not stored
- Backup names cannot escape `~/.athena/backups`
