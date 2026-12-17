import { useCallback, useEffect, useRef, useState } from 'react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { BackupConfirmDialog } from '@/components/backup-confirm-dialog'
import {
  backupErrorMessage,
  createBackup,
  deleteBackup,
  formatBackupDate,
  formatBackupSize,
  isSafetyBackup,
  listBackups,
  restoreBackup,
  type BackupItem,
} from '@/lib/backup'

type Action = { kind: 'restore' | 'delete'; item: BackupItem }

const RESTORE_DESCRIPTION =
  'This replaces your current study content, usage history and preferences with the ones in this backup. Athena first makes a safety backup of what you have now, and keeps your profile and OpenRouter key. The app reloads when it is done.'
const DELETE_DESCRIPTION =
  'This permanently deletes the backup file. Your current study content is not affected.'

// Creates, lists, restores and deletes backups of the study content, the
// usage history and the preferences. The profile and the OpenRouter key are
// never part of a backup. See specs/phases/phase-01-desktop-mvp/17-backup.md.
function BackupScreen() {
  const [items, setItems] = useState<BackupItem[] | null>(null)
  const [error, setError] = useState('')
  const [isCreating, setIsCreating] = useState(false)
  const [action, setAction] = useState<Action | null>(null)
  const [isActing, setIsActing] = useState(false)
  const [actionError, setActionError] = useState('')

  // Every listing takes a number; only the answer to the latest one is shown,
  // so a slow earlier listing cannot overwrite a newer one.
  const latestListing = useRef(0)

  const refresh = useCallback(async () => {
    const listing = ++latestListing.current
    try {
      const listed = await listBackups()
      if (listing === latestListing.current) setItems(listed)
    } catch (err) {
      if (listing === latestListing.current) setError(backupErrorMessage(err))
    }
  }, [])

  useEffect(() => {
    const listing = ++latestListing.current
    // setState only runs inside the promise callbacks, after the effect returns.
    listBackups().then(
      (listed) => {
        if (listing === latestListing.current) setItems(listed)
      },
      (err: unknown) => {
        if (listing === latestListing.current) setError(backupErrorMessage(err))
      },
    )
  }, [])

  async function handleCreate() {
    setError('')
    setIsCreating(true)
    try {
      await createBackup()
      await refresh()
    } catch (err) {
      setError(backupErrorMessage(err))
    } finally {
      setIsCreating(false)
    }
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
      // After a restore the app reloads, so there is nothing to update here
      // — this component is about to be torn down.
      if (action.kind === 'restore') {
        await restoreBackup(action.item.name)
        return
      }
      await deleteBackup(action.item.name)
      closeAction()
      await refresh()
    } catch (err) {
      setActionError(backupErrorMessage(err))
    }
    setIsActing(false)
  }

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

      {items !== null && items.length === 0 && (
        <p className="text-sm text-muted-foreground">No backups yet.</p>
      )}
      {items !== null && items.length > 0 && (
        <ul className="flex flex-col gap-2">
          {items.map((item) => (
            <li
              key={item.name}
              className="flex items-center justify-between gap-3 rounded-md border border-border p-3"
            >
              <div className="flex flex-col gap-0.5 text-sm">
                <span className="font-medium text-foreground">
                  {formatBackupDate(item.createdAt)}
                  {isSafetyBackup(item.name) && (
                    <span className="ml-2 text-xs font-normal text-muted-foreground">
                      Safety backup before a restore
                    </span>
                  )}
                </span>
                <span className="text-muted-foreground">{formatBackupSize(item.sizeBytes)}</span>
                <span className="text-muted-foreground">Athena {item.appVersion}</span>
              </div>
              <div className="flex gap-2">
                <Button
                  type="button"
                  variant="outline"
                  aria-label={`Restore backup ${item.name}`}
                  onClick={() => setAction({ kind: 'restore', item })}
                >
                  Restore
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  aria-label={`Delete backup ${item.name}`}
                  onClick={() => setAction({ kind: 'delete', item })}
                >
                  Delete
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}

      <BackupConfirmDialog
        open={action !== null}
        title={action?.kind === 'delete' ? 'Delete this backup?' : 'Restore this backup?'}
        description={action?.kind === 'delete' ? DELETE_DESCRIPTION : RESTORE_DESCRIPTION}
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
