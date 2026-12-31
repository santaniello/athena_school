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

// Only the Google Drive copy of a new backup failed.
const NOT_UPLOADED = 'stored on this computer but not uploaded'

const FALLBACK_MESSAGE = 'Something went wrong. Please try again.'

const KNOWN_ERRORS: Array<[string, string]> = [
  ['google drive is not connected', 'Google Drive is not connected.'],
  [
    'google drive access expired or was revoked',
    'Google Drive access expired or was revoked. Reconnect to keep using it.',
  ],
  [
    'google client id is invalid',
    'That is not a Google client ID. It ends with .apps.googleusercontent.com.',
  ],
  [
    'google rejected the client id or client secret',
    'Google rejected the client ID or the client secret. Check both and try again.',
  ],
  [
    'google drive access was not granted',
    'Access was not granted. Allow it on the Google page to connect.',
  ],
  ['google login timed out', 'The Google login took too long. Try again.'],
  ['a google login is already running', 'A Google login is already open in your browser.'],
  [
    'but the access could not be revoked',
    'Google Drive was disconnected and its credentials were removed from this computer, but Google could not be told. Remove the access at myaccount.google.com/permissions.',
  ],
  [
    'google drive folder name is invalid',
    'Choose a folder name with up to 100 characters and no slash.',
  ],
  [
    'google drive folder was not found',
    'The Google Drive folder was deleted. Save the folder again to create it.',
  ],
  [
    'google drive api is not enabled',
    'Enable the Google Drive API in your Google Cloud project, wait a minute and save the folder again.',
  ],
  [
    'google drive has another file with this name',
    'Google Drive has a different file with the name of this backup. Delete that copy from the Google Drive list and send it again.',
  ],
  ['google drive is full', 'Your Google Drive is full.'],
  [
    'google drive copy does not match the original',
    'The copy in Google Drive does not match the original, so it was not used. Try again.',
  ],
  [
    'google drive could not be reached',
    'Google Drive could not be reached. Check your connection and try again.',
  ],
  [
    'the system keychain is not available',
    'The system keychain is not available or is locked. Athena keeps Google credentials only there. Unlock it and try again.',
  ],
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

// Whether the user has to log in to Google again.
export function needsDriveReconnect(err: unknown): boolean {
  return rawMessage(err).includes('google drive access expired or was revoked')
}

// Whether the call ended because it was cancelled, which is not worth an error.
export function isCancelled(err: unknown): boolean {
  return rawMessage(err).includes('context canceled')
}

function rawMessage(err: unknown): string {
  return err instanceof Error ? err.message : typeof err === 'string' ? err : ''
}

// Wails rejects with the Go error's text, as a string or wrapped in an Error.
// The texts match the errors of internal/domain/backup and
// internal/application/backup.
export function backupErrorMessage(err: unknown): string {
  const raw = rawMessage(err)
  const known = KNOWN_ERRORS.find(([fragment]) => raw.includes(fragment))
  const message = known ? known[1] : FALLBACK_MESSAGE
  return raw.includes(NOT_UPLOADED)
    ? `The backup was saved on this computer, but not in Google Drive. ${message}`
    : message
}
