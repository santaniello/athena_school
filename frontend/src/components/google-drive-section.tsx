import { useEffect, useRef, useState } from 'react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { backupErrorMessage, isCancelled } from '@/lib/backup'
import {
  cancelDriveLogin,
  connectDrive,
  DEFAULT_DRIVE_FOLDER,
  disconnectDrive,
  reconnectDrive,
  setDriveEnabled,
  setDriveFolder,
  type DriveStatus,
} from '@/lib/drive'

interface GoogleDriveSectionProps {
  status: DriveStatus
  needsReconnect: boolean
  // onChanged reloads the status and the Drive list; it runs after every
  // action, a failed one included, since a failure can be partial.
  onChanged: () => Promise<void>
  // onBusyChange tells when an action runs, until the list is loaded again.
  onBusyChange: (busy: boolean) => void
}

type Pending = 'login' | 'other' | null

// Connects Google Drive and holds the settings of the copy. See
// specs/phases/phase-01-desktop-mvp/18-google-drive-backup.md.
function GoogleDriveSection({
  status,
  needsReconnect,
  onChanged,
  onBusyChange,
}: GoogleDriveSectionProps) {
  const [clientId, setClientId] = useState('')
  const [clientSecret, setClientSecret] = useState('')
  // null shows the stored name until the user types.
  const [typedFolder, setTypedFolder] = useState<string | null>(null)
  const [pending, setPending] = useState<Pending>(null)
  const [error, setError] = useState('')

  // Leaving the screen ends a login that waits for the browser: coming back
  // would show no way to cancel it, and refuse a new one until it times out.
  const loginRunning = useRef(false)
  useEffect(
    () => () => {
      if (loginRunning.current) void cancelDriveLogin()
    },
    [],
  )

  const folderName = typedFolder ?? (status.folderName || DEFAULT_DRIVE_FOLDER)

  async function run(kind: Pending, action: () => Promise<void>): Promise<boolean> {
    setError('')
    setPending(kind)
    onBusyChange(true)
    loginRunning.current = kind === 'login'
    let succeeded = false
    try {
      await action()
      succeeded = true
    } catch (err) {
      if (!isCancelled(err)) setError(backupErrorMessage(err))
    }
    loginRunning.current = false
    await onChanged()
    setPending(null)
    onBusyChange(false)
    return succeeded
  }

  async function handleConnect(event: React.FormEvent) {
    event.preventDefault()
    const connected = await run('login', () => connectDrive(clientId, clientSecret, folderName))
    // The credentials are in the keychain now; do not keep them in the page.
    if (connected) {
      setClientId('')
      setTypedFolder(null)
    }
    setClientSecret('')
  }

  async function handleSaveFolder(event: React.FormEvent) {
    event.preventDefault()
    if (await run('other', () => setDriveFolder(folderName))) setTypedFolder(null)
  }

  const loginProgress = pending === 'login' && (
    <div className="flex items-center gap-3">
      <p className="text-sm text-muted-foreground">Finish the login in your browser...</p>
      <Button type="button" variant="outline" onClick={() => void cancelDriveLogin()}>
        Cancel login
      </Button>
    </div>
  )

  return (
    <section aria-label="Google Drive" className="flex flex-col gap-3">
      <h3 className="font-heading text-base font-semibold text-foreground">Google Drive</h3>
      {!status.connected && (
        <form className="flex flex-col gap-3" onSubmit={(event) => void handleConnect(event)}>
          <p className="text-sm text-muted-foreground">
            Keep a copy of every backup in a folder of your Google Drive. You need your own Google
            Cloud OAuth client of type Desktop app; the README explains how to create one. Athena
            keeps it in your system keychain and can only see the files it creates.
          </p>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="drive-client-id">Client ID</Label>
            <Input
              id="drive-client-id"
              value={clientId}
              onChange={(event) => setClientId(event.target.value)}
              autoComplete="off"
              required
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="drive-client-secret">Client secret</Label>
            <Input
              id="drive-client-secret"
              type="password"
              value={clientSecret}
              onChange={(event) => setClientSecret(event.target.value)}
              autoComplete="off"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="drive-folder">Folder name</Label>
            <Input
              id="drive-folder"
              value={folderName}
              onChange={(event) => setTypedFolder(event.target.value)}
              required
            />
          </div>
          <Button type="submit" className="self-start" disabled={pending !== null}>
            {pending === 'login' ? 'Connecting...' : 'Connect Google Drive'}
          </Button>
        </form>
      )}

      {status.connected && (
        <>
          {needsReconnect && (
            <Button
              type="button"
              className="self-start"
              disabled={pending !== null}
              onClick={() => void run('login', reconnectDrive)}
            >
              Reconnect
            </Button>
          )}
          <label className="flex items-center gap-2 text-sm text-foreground">
            <input
              type="checkbox"
              checked={status.enabled}
              disabled={pending !== null}
              onChange={(event) => {
                const enabled = event.target.checked
                void run('other', () => setDriveEnabled(enabled))
              }}
            />
            Copy every new backup to Google Drive
          </label>
          <form className="flex items-end gap-2" onSubmit={(event) => void handleSaveFolder(event)}>
            <div className="flex w-full max-w-xs flex-col gap-1.5">
              <Label htmlFor="drive-folder">Folder name</Label>
              <Input
                id="drive-folder"
                value={folderName}
                onChange={(event) => setTypedFolder(event.target.value)}
                required
              />
            </div>
            <Button type="submit" variant="outline" disabled={pending !== null}>
              Save folder
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={pending !== null}
              onClick={() => void run('other', disconnectDrive)}
            >
              Disconnect
            </Button>
          </form>
          <p className="text-xs text-muted-foreground">
            Changing the folder does not move the backups you already have in Google Drive.
          </p>
        </>
      )}

      {loginProgress}
      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
    </section>
  )
}

export { GoogleDriveSection }
