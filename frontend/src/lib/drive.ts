import {
  CancelDriveLogin,
  ConnectDrive,
  DeleteDriveBackup,
  DisconnectDrive,
  GetDriveStatus,
  ListDriveBackups,
  ReconnectDrive,
  RestoreDriveBackup,
  SetDriveEnabled,
  SetDriveFolder,
  UploadBackupToDrive,
} from '../../wailsjs/go/desktop/App'
import type { desktop } from '../../wailsjs/go/models'
import type { BackupItem } from './backup'

// The Google Drive copy of the backups. The rules and the credentials live in
// the backend, which never returns a credential; see
// specs/phases/phase-01-desktop-mvp/18-google-drive-backup.md.
export type DriveStatus = desktop.DriveStatus

export const DEFAULT_DRIVE_FOLDER = 'Athena Backups'

export function getDriveStatus(): Promise<DriveStatus> {
  return GetDriveStatus()
}

// Resolves once the user finished the Google login in the browser.
export function connectDrive(
  clientId: string,
  clientSecret: string,
  folderName: string,
): Promise<void> {
  return ConnectDrive({ clientId, clientSecret, folderName })
}

export function reconnectDrive(): Promise<void> {
  return ReconnectDrive()
}

export function cancelDriveLogin(): Promise<void> {
  return CancelDriveLogin()
}

export function disconnectDrive(): Promise<void> {
  return DisconnectDrive()
}

export function setDriveEnabled(enabled: boolean): Promise<void> {
  return SetDriveEnabled(enabled)
}

export function setDriveFolder(name: string): Promise<void> {
  return SetDriveFolder(name)
}

export function listDriveBackups(): Promise<BackupItem[]> {
  return ListDriveBackups()
}

export function uploadBackupToDrive(name: string): Promise<void> {
  return UploadBackupToDrive(name)
}

// A successful restore reloads the app, so the promise only matters when it fails.
export function restoreDriveBackup(name: string): Promise<void> {
  return RestoreDriveBackup(name)
}

export function deleteDriveBackup(name: string): Promise<void> {
  return DeleteDriveBackup(name)
}
