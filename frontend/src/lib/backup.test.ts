import { describe, expect, it } from 'vitest'
import {
  backupErrorMessage,
  formatBackupDate,
  formatBackupSize,
  isCancelled,
  needsDriveReconnect,
} from './backup'

describe('formatBackupSize', () => {
  it.each([
    [0, '0 B'],
    [1, '1 B'],
    [1023, '1023 B'],
    [1024, '1.0 KB'],
    [1536, '1.5 KB'],
    [1024 * 1024 - 1, '1024.0 KB'],
    [1024 * 1024, '1.0 MB'],
    [5 * 1024 * 1024 + 512 * 1024, '5.5 MB'],
    [1024 * 1024 * 1024, '1.0 GB'],
    [3 * 1024 * 1024 * 1024, '3.0 GB'],
  ])('writes %i bytes as %s', (bytes, expected) => {
    expect(formatBackupSize(bytes)).toBe(expected)
  })
})

describe('formatBackupDate', () => {
  it('writes the day and time of the backup in English', () => {
    const text = formatBackupDate('2026-12-15T10:20:30Z')
    expect(text).toContain('2026')
    expect(text).toContain('Dec')
    expect(text).toContain('15')
  })

  it('falls back to the raw text when the date is not valid', () => {
    expect(formatBackupDate('not a date')).toBe('not a date')
  })
})

describe('backupErrorMessage', () => {
  it.each([
    [
      'backup: opening the backup: backup was made by a newer version of Athena',
      'This backup was made by a newer version of Athena. Update Athena to restore it.',
    ],
    ['backup: opening the backup: backup not found', 'That backup no longer exists.'],
    ['backup file is invalid: athena.db is missing', 'That file is not a valid Athena backup.'],
    [
      'backup: waiting for a running import to finish: context deadline exceeded',
      'Athena is busy with an import or an AI call. Wait for it to finish and try again.',
    ],
    [
      'backup: stopping the running AI calls: context deadline exceeded',
      'Athena is busy with an import or an AI call. Wait for it to finish and try again.',
    ],
    [
      'backup: creating the backup: a backup with this name already exists',
      'A backup was already made a moment ago. Wait a second and try again.',
    ],
    ['disk is full', 'Something went wrong. Please try again.'],
  ])('maps "%s"', (raw, expected) => {
    expect(backupErrorMessage(new Error(raw))).toBe(expected)
    expect(backupErrorMessage(raw)).toBe(expected)
  })

  it('uses the generic message for anything that is not text', () => {
    expect(backupErrorMessage(undefined)).toBe('Something went wrong. Please try again.')
    expect(backupErrorMessage(42)).toBe('Something went wrong. Please try again.')
  })
})

describe('the Google Drive errors', () => {
  // The texts of internal/domain/backup/remote.go, internal/domain/secret and
  // internal/interfaces/desktop/backup_drive.go.
  it.each([
    ['google drive is not connected', 'is not connected'],
    ['google drive access expired or was revoked', 'Reconnect'],
    ['google client id is invalid', '.apps.googleusercontent.com'],
    ['google rejected the client id or client secret', 'Check both'],
    ['google drive access was not granted', 'Allow it'],
    ['google login timed out', 'took too long'],
    ['a google login is already running', 'already open'],
    [
      'google drive was disconnected but the access could not be revoked',
      'myaccount.google.com/permissions',
    ],
    ['google drive folder name is invalid', 'up to 100 characters'],
    ['google drive folder was not found', 'Save the folder again'],
    ['google drive api is not enabled', 'Enable the Google Drive API'],
    ['google drive has another file with this name', 'Delete that copy'],
    ['google drive is full', 'is full'],
    ['google drive copy does not match the original', 'does not match'],
    ['google drive could not be reached: status 503', 'Check your connection'],
    ['the system keychain is not available: no dbus', 'Unlock it'],
  ])('explains "%s"', (raw, expected) => {
    expect(backupErrorMessage(raw)).toContain(expected)
  })

  it('says that the local backup exists when only the upload failed', () => {
    expect(
      backupErrorMessage('backup: stored on this computer but not uploaded: google drive is full'),
    ).toBe(
      'The backup was saved on this computer, but not in Google Drive. Your Google Drive is full.',
    )
  })

  it('recognizes an expired access and a cancelled login', () => {
    expect(needsDriveReconnect(new Error('google drive access expired or was revoked'))).toBe(true)
    expect(needsDriveReconnect('google drive is full')).toBe(false)
    expect(isCancelled('context canceled')).toBe(true)
    expect(isCancelled(undefined)).toBe(false)
  })
})
