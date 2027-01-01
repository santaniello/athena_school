import { useCallback, useEffect, useRef, useState } from 'react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { BackupConfirmDialog } from '@/components/backup-confirm-dialog'
import { BackupList } from '@/components/backup-list'
import { GoogleDriveSection } from '@/components/google-drive-section'
import {
  backupErrorMessage,
  createBackup,
  deleteBackup,
  listBackups,
  needsDriveReconnect,
  restoreBackup,
  type BackupItem,
} from '@/lib/backup'
import {
  deleteDriveBackup,
  getDriveStatus,
  listDriveBackups,
  restoreDriveBackup,
  uploadBackupToDrive,
  type DriveStatus,
} from '@/lib/drive'

type Action = { kind: 'restore' | 'delete'; place: 'local' | 'drive'; item: BackupItem }

// What is known about the Drive copy. items is null when the list could not be
// loaded, or there is none because Drive is not connected.
type DriveState = {
  status: DriveStatus
  items: BackupItem[] | null
  error: string
  needsReconnect: boolean
}

const RESTORE_DESCRIPTION =
  'This replaces your current study content, usage history and preferences with the ones in this backup. Athena first makes a safety backup of what you have now, and keeps your profile and OpenRouter key. The app reloads when it is done.'
const DELETE_DESCRIPTIONS = {
  local:
    'This permanently deletes the backup file. Your current study content is not affected, nor is a copy in Google Drive.',
  drive:
    'This moves the backup to the trash of your Google Drive. Your current study content is not affected, nor is a copy on this computer.',
}
const RUN_ACTION = {
  local: { restore: restoreBackup, delete: deleteBackup },
  drive: { restore: restoreDriveBackup, delete: deleteDriveBackup },
}

async function loadDrive(): Promise<DriveState> {
  const status = await getDriveStatus()
  if (!status.connected) return { status, items: null, error: '', needsReconnect: false }
  try {
    return { status, items: await listDriveBackups(), error: '', needsReconnect: false }
  } catch (err) {
    return {
      status,
      items: null,
      error: backupErrorMessage(err),
      needsReconnect: needsDriveReconnect(err),
    }
  }
}

// Creates, lists, restores and deletes backups of the study content, the
// usage history and the preferences, on this computer and in Google Drive. The
// profile and the OpenRouter key are never part of a backup. See
// specs/phases/phase-01-desktop-mvp/17-backup.md and 18-google-drive-backup.md.
function BackupScreen() {
  const [items, setItems] = useState<BackupItem[] | null>(null)
  const [drive, setDrive] = useState<DriveState | null>(null)
  // The actions on a Drive backup carry only its name, so they wait while the
  // folder may be changing: the same name can exist in both.
  const [driveBusy, setDriveBusy] = useState(false)
  const [error, setError] = useState('')
  const [isCreating, setIsCreating] = useState(false)
  const [uploading, setUploading] = useState('')
  const [action, setAction] = useState<Action | null>(null)
  const [isActing, setIsActing] = useState(false)
  const [actionError, setActionError] = useState('')

  // Every listing takes a number; only the answer to the latest one is shown,
  // so a slow earlier listing cannot overwrite a newer one. The two places load
  // on their own, so the local list works without a network.
  const latestListing = useRef(0)
  const latestDrive = useRef(0)

  const refresh = useCallback((): Promise<void> => {
    const listing = ++latestListing.current
    // setState only runs inside the promise callbacks, after an effect returns.
    return listBackups().then(
      (listed) => {
        if (listing === latestListing.current) setItems(listed)
      },
      (err: unknown) => {
        if (listing === latestListing.current) setError(backupErrorMessage(err))
      },
    )
  }, [])

  const refreshDrive = useCallback((): Promise<void> => {
    const loading = ++latestDrive.current
    return loadDrive().then(
      (loaded) => {
        if (loading === latestDrive.current) setDrive(loaded)
      },
      (err: unknown) => {
        if (loading === latestDrive.current) setError(backupErrorMessage(err))
      },
    )
  }, [])

  useEffect(() => {
    void refresh()
    void refreshDrive()
  }, [refresh, refreshDrive])

  async function handleCreate() {
    setError('')
    setIsCreating(true)
    try {
      await createBackup()
    } catch (err) {
      setError(backupErrorMessage(err))
    }
    // Also after a failure: the backup may be stored here and only miss in Drive.
    await refresh()
    setIsCreating(false)
    if (drive?.status.connected) await refreshDrive()
  }

  async function handleUpload(item: BackupItem) {
    setError('')
    setUploading(item.name)
    try {
      await uploadBackupToDrive(item.name)
    } catch (err) {
      setError(backupErrorMessage(err))
    }
    await refreshDrive()
    setUploading('')
  }

  function closeAction() {
    setAction(null)
    setActionError('')
  }

  async function handleConfirm() {
    if (!action) return
    setActionError('')
    setIsActing(true)
    try {
      await RUN_ACTION[action.place][action.kind](action.item.name)
      // After a restore the app reloads, so there is nothing to update here
      // — this component is about to be torn down.
      if (action.kind === 'restore') return
      closeAction()
      await (action.place === 'drive' ? refreshDrive() : refresh())
    } catch (err) {
      setActionError(backupErrorMessage(err))
    }
    setIsActing(false)
  }

  const driveItems = drive?.items ?? null

  return (
    <div className="thin-scroll mx-auto flex w-full max-w-2xl flex-col gap-6 overflow-y-auto pr-2">
      <div className="flex flex-col gap-2">
        <h2 className="font-heading text-lg font-semibold text-foreground">Backup</h2>
        <p className="text-sm text-muted-foreground">
          A backup keeps your study content, usage history and preferences in a file inside Athena's
          folder on this computer. Your profile and OpenRouter key are never included, and a restore
          never changes them.
        </p>
        <Button
          type="button"
          className="self-start"
          onClick={() => void handleCreate()}
          disabled={isCreating}
        >
          {isCreating ? 'Creating...' : 'Create backup'}
        </Button>
      </div>

      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <section aria-label="On this computer" className="flex flex-col gap-2">
        <h3 className="font-heading text-base font-semibold text-foreground">On this computer</h3>
        {items !== null && items.length === 0 && (
          <p className="text-sm text-muted-foreground">No backups yet.</p>
        )}
        {items !== null && items.length > 0 && (
          <BackupList
            label="Backups on this computer"
            items={items}
            onRestore={(item) => setAction({ kind: 'restore', place: 'local', item })}
            onDelete={(item) => setAction({ kind: 'delete', place: 'local', item })}
            extraAction={(item) =>
              driveItems !== null &&
              !driveItems.some((stored) => stored.name === item.name) && (
                <Button
                  type="button"
                  variant="outline"
                  aria-label={`Send backup ${item.name} to Google Drive`}
                  disabled={uploading !== '' || driveBusy}
                  onClick={() => void handleUpload(item)}
                >
                  {uploading === item.name ? 'Sending...' : 'Send to Drive'}
                </Button>
              )
            }
          />
        )}
      </section>

      {drive && (
        <GoogleDriveSection
          status={drive.status}
          needsReconnect={drive.needsReconnect}
          onChanged={refreshDrive}
          onBusyChange={setDriveBusy}
        />
      )}
      {drive?.error && (
        <div className="flex flex-col gap-2">
          <Alert variant="destructive">
            <AlertDescription>{drive.error}</AlertDescription>
          </Alert>
          <Button
            type="button"
            variant="outline"
            className="self-start"
            disabled={driveBusy}
            onClick={() => void refreshDrive()}
          >
            Try again
          </Button>
        </div>
      )}
      {driveItems !== null && driveItems.length === 0 && (
        <p className="text-sm text-muted-foreground">No backups in Google Drive yet.</p>
      )}
      {driveItems !== null && driveItems.length > 0 && (
        <BackupList
          label="Backups in Google Drive"
          items={driveItems}
          place=" from Google Drive"
          disabled={driveBusy}
          onRestore={(item) => setAction({ kind: 'restore', place: 'drive', item })}
          onDelete={(item) => setAction({ kind: 'delete', place: 'drive', item })}
        />
      )}

      <BackupConfirmDialog
        open={action !== null}
        title={action?.kind === 'delete' ? 'Delete this backup?' : 'Restore this backup?'}
        description={
          action?.kind === 'delete' ? DELETE_DESCRIPTIONS[action.place] : RESTORE_DESCRIPTION
        }
        confirmLabel={
          action?.kind === 'delete' ? 'Yes, delete this backup' : 'Yes, restore this backup'
        }
        pendingLabel={action?.kind === 'delete' ? 'Deleting...' : 'Restoring...'}
        pending={isActing}
        error={actionError}
        onCancel={closeAction}
        onConfirm={() => void handleConfirm()}
      />
    </div>
  )
}

export default BackupScreen
