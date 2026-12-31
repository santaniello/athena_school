import {
  CreateBackup,
  DeleteBackup,
  ListBackups,
  RestoreBackup,
} from '../../wailsjs/go/desktop/App'
import type { desktop } from '../../wailsjs/go/models'

// Backups of the study content, usage history and preferences, kept in
// ~/.athena/backups. Never the profile or the OpenRouter key. The rules live
// in the backend; see specs/phases/phase-01-desktop-mvp/17-backup.md.
export type BackupItem = desktop.BackupItem

export function listBackups(): Promise<BackupItem[]> {
  return ListBackups()
}

export function createBackup(): Promise<void> {
  return CreateBackup()
}

// A successful restore reloads the app, so the promise only matters when it fails.
export function restoreBackup(name: string): Promise<void> {
  return RestoreBackup(name)
}

export function deleteBackup(name: string): Promise<void> {
  return DeleteBackup(name)
}

const UNITS = ['KB', 'MB', 'GB']

// The size of a backup file in the largest unit that keeps it above 1.
export function formatBackupSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  let value = bytes / 1024
  let unit = 0
  while (value >= 1024 && unit < UNITS.length - 1) {
    value /= 1024
    unit++
  }
  return `${value.toFixed(1)} ${UNITS[unit]}`
}

// The day and time a backup was made, in English like the rest of this screen.
export function formatBackupDate(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return date.toLocaleString('en-US', { dateStyle: 'medium', timeStyle: 'short' })
}

// Whether the backup is the one Athena makes by itself right before a restore.
export function isSafetyBackup(name: string): boolean {
  return name.endsWith('-pre-restore.zip')
}

const FALLBACK_MESSAGE = 'Something went wrong. Please try again.'

const KNOWN_ERRORS: Array<[string, string]> = [
  [
    'newer version of Athena',
    'This backup was made by a newer version of Athena. Update Athena to restore it.',
  ],
  [
    'a backup with this name already exists',
    'A backup was already made a moment ago. Wait a second and try again.',
  ],
  ['backup not found', 'That backup no longer exists.'],
  ['backup file is invalid', 'That file is not a valid Athena backup.'],
  [
    'running import',
    'Athena is busy with an import or an AI call. Wait for it to finish and try again.',
  ],
  [
    'running AI calls',
    'Athena is busy with an import or an AI call. Wait for it to finish and try again.',
  ],
]

// Wails rejects with the Go error's text, as a string or wrapped in an Error.
// The texts match the errors of internal/domain/backup and
// internal/application/backup.
export function backupErrorMessage(err: unknown): string {
  const raw = err instanceof Error ? err.message : typeof err === 'string' ? err : ''
  const known = KNOWN_ERRORS.find(([fragment]) => raw.includes(fragment))
  return known ? known[1] : FALLBACK_MESSAGE
}
