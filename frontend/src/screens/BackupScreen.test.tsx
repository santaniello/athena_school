import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  CreateBackup,
  DeleteBackup,
  DeleteDriveBackup,
  GetDriveStatus,
  ListBackups,
  ListDriveBackups,
  RestoreBackup,
  RestoreDriveBackup,
  SetDriveFolder,
  UploadBackupToDrive,
} from '../../wailsjs/go/desktop/App'
import BackupScreen from './BackupScreen'

vi.mock('../../wailsjs/go/desktop/App', () => ({
  ListBackups: vi.fn(),
  CreateBackup: vi.fn(),
  RestoreBackup: vi.fn(),
  DeleteBackup: vi.fn(),
  GetDriveStatus: vi.fn(),
  ListDriveBackups: vi.fn(),
  UploadBackupToDrive: vi.fn(),
  RestoreDriveBackup: vi.fn(),
  DeleteDriveBackup: vi.fn(),
  ConnectDrive: vi.fn(),
  ReconnectDrive: vi.fn(),
  CancelDriveLogin: vi.fn(),
  DisconnectDrive: vi.fn(),
  SetDriveEnabled: vi.fn(),
  SetDriveFolder: vi.fn(),
}))

const NEWER = {
  name: 'athena-backup-20261210-080000.zip',
  createdAt: '2026-12-10T08:00:00Z',
  sizeBytes: 2048,
  appVersion: '1.2.3',
}
const OLDER = {
  name: 'athena-backup-20261201-080000.zip',
  createdAt: '2026-12-01T08:00:00Z',
  sizeBytes: 5 * 1024 * 1024,
  appVersion: '1.0.0',
}

const DISCONNECTED = { connected: false, enabled: false, folderName: '' }
const CONNECTED = { connected: true, enabled: true, folderName: 'Mine' }

describe('BackupScreen', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.mocked(ListBackups).mockResolvedValue([NEWER, OLDER] as never)
    vi.mocked(CreateBackup).mockResolvedValue()
    vi.mocked(RestoreBackup).mockResolvedValue()
    vi.mocked(DeleteBackup).mockResolvedValue()
    vi.mocked(GetDriveStatus).mockResolvedValue(DISCONNECTED)
    vi.mocked(ListDriveBackups).mockResolvedValue([] as never)
    vi.mocked(UploadBackupToDrive).mockResolvedValue()
    vi.mocked(RestoreDriveBackup).mockResolvedValue()
    vi.mocked(DeleteDriveBackup).mockResolvedValue()
  })

  it('says what a backup holds and that the profile and the key are never included', async () => {
    render(<BackupScreen />)

    expect(
      await screen.findByText(/Your profile and OpenRouter key are never included/),
    ).toBeInTheDocument()
    expect(screen.getByText(/study content, usage history and preferences/)).toBeInTheDocument()
  })

  it('lists the stored backups with their size and app version', async () => {
    render(<BackupScreen />)

    const rows = await screen.findAllByRole('listitem')
    expect(rows).toHaveLength(2)
    expect(within(rows[0]).getByText('2.0 KB')).toBeInTheDocument()
    expect(within(rows[0]).getByText('Athena 1.2.3')).toBeInTheDocument()
    expect(within(rows[1]).getByText('5.0 MB')).toBeInTheDocument()
    expect(within(rows[1]).getByText('Athena 1.0.0')).toBeInTheDocument()
  })

  it('shows an empty state when there is no backup yet', async () => {
    vi.mocked(ListBackups).mockResolvedValue([] as never)
    render(<BackupScreen />)

    expect(await screen.findByText('No backups yet.')).toBeInTheDocument()
    expect(screen.queryByRole('listitem')).not.toBeInTheDocument()
  })

  it('shows an error when the list cannot be loaded', async () => {
    vi.mocked(ListBackups).mockRejectedValue(new Error('disk is full'))
    render(<BackupScreen />)

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Something went wrong. Please try again.',
    )
  })

  it('creates a backup and refreshes the list', async () => {
    const user = userEvent.setup()
    vi.mocked(ListBackups)
      .mockResolvedValueOnce([] as never)
      .mockResolvedValue([NEWER] as never)
    render(<BackupScreen />)
    await screen.findByText('No backups yet.')

    await user.click(screen.getByRole('button', { name: 'Create backup' }))

    expect(CreateBackup).toHaveBeenCalledTimes(1)
    expect(await screen.findAllByRole('listitem')).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'Create backup' })).toBeEnabled()
  })

  it('keeps a backup just created when the first listing answers late', async () => {
    const user = userEvent.setup()
    let answerFirstListing: (items: never) => void = () => {}
    vi.mocked(ListBackups)
      .mockReturnValueOnce(
        new Promise((resolve) => {
          answerFirstListing = resolve as (items: never) => void
        }) as never,
      )
      .mockResolvedValue([NEWER] as never)
    render(<BackupScreen />)

    await user.click(screen.getByRole('button', { name: 'Create backup' }))
    expect(await screen.findAllByRole('listitem')).toHaveLength(1)
    await act(async () => {
      answerFirstListing([] as never)
    })

    expect(screen.getAllByRole('listitem')).toHaveLength(1)
    expect(screen.queryByText('No backups yet.')).not.toBeInTheDocument()
  })

  it('disables the button and says so while a backup is being created', async () => {
    const user = userEvent.setup()
    let finish: () => void = () => {}
    vi.mocked(CreateBackup).mockReturnValue(new Promise<void>((resolve) => (finish = resolve)))
    render(<BackupScreen />)
    await screen.findAllByRole('listitem')

    await user.click(screen.getByRole('button', { name: 'Create backup' }))

    expect(screen.getByRole('button', { name: 'Creating...' })).toBeDisabled()
    finish()
    expect(await screen.findByRole('button', { name: 'Create backup' })).toBeEnabled()
  })

  it('shows the error when creating a backup fails', async () => {
    const user = userEvent.setup()
    vi.mocked(CreateBackup).mockRejectedValue(new Error('disk is full'))
    render(<BackupScreen />)
    await screen.findAllByRole('listitem')

    await user.click(screen.getByRole('button', { name: 'Create backup' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Something went wrong. Please try again.',
    )
    expect(screen.getByRole('button', { name: 'Create backup' })).toBeEnabled()
  })

  it('asks for confirmation before restoring and runs nothing until it is given', async () => {
    const user = userEvent.setup()
    render(<BackupScreen />)
    await screen.findAllByRole('listitem')

    await user.click(screen.getByRole('button', { name: `Restore backup ${NEWER.name}` }))

    const dialog = await screen.findByRole('alertdialog')
    expect(dialog).toHaveTextContent('replaces your current study content')
    expect(dialog).toHaveTextContent('safety backup')
    expect(dialog).toHaveTextContent('keeps your profile and OpenRouter key')
    expect(RestoreBackup).not.toHaveBeenCalled()

    await user.click(within(dialog).getByRole('button', { name: 'Yes, restore this backup' }))

    expect(RestoreBackup).toHaveBeenCalledWith(NEWER.name)
  })

  it('does not restore when the confirmation is cancelled', async () => {
    const user = userEvent.setup()
    render(<BackupScreen />)
    await screen.findAllByRole('listitem')
    await user.click(screen.getByRole('button', { name: `Restore backup ${OLDER.name}` }))

    await user.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Cancel' }),
    )

    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(RestoreBackup).not.toHaveBeenCalled()
  })

  it('keeps the dialog open with the error when a restore fails', async () => {
    const user = userEvent.setup()
    vi.mocked(RestoreBackup).mockRejectedValue(
      new Error('backup: opening the backup: backup was made by a newer version of Athena'),
    )
    render(<BackupScreen />)
    await screen.findAllByRole('listitem')
    await user.click(screen.getByRole('button', { name: `Restore backup ${NEWER.name}` }))

    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Yes, restore this backup' }))

    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'This backup was made by a newer version of Athena. Update Athena to restore it.',
    )
    expect(within(dialog).getByRole('button', { name: 'Yes, restore this backup' })).toBeEnabled()
  })

  it('deletes a backup after confirmation and refreshes the list', async () => {
    const user = userEvent.setup()
    vi.mocked(ListBackups)
      .mockResolvedValueOnce([NEWER, OLDER] as never)
      .mockResolvedValue([OLDER] as never)
    render(<BackupScreen />)
    await screen.findAllByRole('listitem')

    await user.click(screen.getByRole('button', { name: `Delete backup ${NEWER.name}` }))
    const dialog = await screen.findByRole('alertdialog')
    expect(DeleteBackup).not.toHaveBeenCalled()
    await user.click(within(dialog).getByRole('button', { name: 'Yes, delete this backup' }))

    expect(DeleteBackup).toHaveBeenCalledWith(NEWER.name)
    expect(await screen.findAllByRole('listitem')).toHaveLength(1)
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })

  it('keeps the dialog open with the error when a delete fails', async () => {
    const user = userEvent.setup()
    vi.mocked(DeleteBackup).mockRejectedValue(
      new Error('backup: opening the backup: backup not found'),
    )
    render(<BackupScreen />)
    await screen.findAllByRole('listitem')
    await user.click(screen.getByRole('button', { name: `Delete backup ${NEWER.name}` }))

    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Yes, delete this backup' }))

    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'That backup no longer exists.',
    )
  })

  it('forgets the error of a failed action when the dialog is closed and reopened', async () => {
    const user = userEvent.setup()
    vi.mocked(DeleteBackup).mockRejectedValue(new Error('disk is full'))
    render(<BackupScreen />)
    await screen.findAllByRole('listitem')
    await user.click(screen.getByRole('button', { name: `Delete backup ${NEWER.name}` }))
    const first = await screen.findByRole('alertdialog')
    await user.click(within(first).getByRole('button', { name: 'Yes, delete this backup' }))
    await within(first).findByRole('alert')
    await user.click(within(first).getByRole('button', { name: 'Cancel' }))

    await user.click(screen.getByRole('button', { name: `Delete backup ${OLDER.name}` }))

    expect(
      within(await screen.findByRole('alertdialog')).queryByRole('alert'),
    ).not.toBeInTheDocument()
  })

  describe('Google Drive', () => {
    const local = () => screen.findByRole('list', { name: 'Backups on this computer' })
    const remote = () => screen.findByRole('list', { name: 'Backups in Google Drive' })

    it('offers to connect and never lists Drive while it is not connected', async () => {
      render(<BackupScreen />)

      expect(await screen.findByRole('button', { name: 'Connect Google Drive' })).toBeEnabled()
      await local()
      expect(ListDriveBackups).not.toHaveBeenCalled()
      expect(screen.queryByRole('button', { name: /to Google Drive$/ })).not.toBeInTheDocument()
    })

    it('lists the backups of both places and sends only what Drive misses', async () => {
      const user = userEvent.setup()
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(ListDriveBackups)
        .mockResolvedValueOnce([OLDER] as never)
        .mockResolvedValue([NEWER, OLDER] as never)
      render(<BackupScreen />)

      expect(within(await remote()).getAllByRole('listitem')).toHaveLength(1)
      expect(
        screen.queryByRole('button', { name: `Send backup ${OLDER.name} to Google Drive` }),
      ).not.toBeInTheDocument()
      await user.click(
        screen.getByRole('button', { name: `Send backup ${NEWER.name} to Google Drive` }),
      )

      expect(UploadBackupToDrive).toHaveBeenCalledWith(NEWER.name)
      expect(within(await remote()).getAllByRole('listitem')).toHaveLength(2)
      expect(screen.queryByRole('button', { name: /^Send backup/ })).not.toBeInTheDocument()
    })

    it('says why a backup could not be sent', async () => {
      const user = userEvent.setup()
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(UploadBackupToDrive).mockRejectedValue('google drive is full')
      render(<BackupScreen />)

      await user.click(
        await screen.findByRole('button', { name: `Send backup ${NEWER.name} to Google Drive` }),
      )

      expect(await screen.findByRole('alert')).toHaveTextContent('Your Google Drive is full.')
      expect(
        screen.getByRole('button', { name: `Send backup ${NEWER.name} to Google Drive` }),
      ).toBeEnabled()
    })

    it('keeps the local list working when Drive cannot be reached', async () => {
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(ListDriveBackups).mockRejectedValue('google drive could not be reached: no route')
      render(<BackupScreen />)

      expect(await screen.findByRole('alert')).toHaveTextContent(
        'Google Drive could not be reached. Check your connection and try again.',
      )
      expect(within(await local()).getAllByRole('listitem')).toHaveLength(2)
      expect(screen.queryByText('No backups in Google Drive yet.')).not.toBeInTheDocument()
      expect(screen.queryByRole('button', { name: 'Reconnect' })).not.toBeInTheDocument()
    })

    it('can load Drive again after a network failure, and then send a backup', async () => {
      const user = userEvent.setup()
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(ListDriveBackups)
        .mockRejectedValueOnce('google drive could not be reached: no route')
        .mockResolvedValue([] as never)
      render(<BackupScreen />)

      await user.click(await screen.findByRole('button', { name: 'Try again' }))

      expect(
        await screen.findByRole('button', { name: `Send backup ${NEWER.name} to Google Drive` }),
      ).toBeEnabled()
      expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument()
    })

    it('blocks the Drive list while the folder changes, since a name may exist in both', async () => {
      const user = userEvent.setup()
      let finish: () => void = () => {}
      vi.mocked(SetDriveFolder).mockReturnValue(new Promise<void>((resolve) => (finish = resolve)))
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(ListDriveBackups).mockResolvedValue([NEWER] as never)
      render(<BackupScreen />)
      const name = `Delete backup ${NEWER.name} from Google Drive`
      await screen.findByRole('button', { name })

      await user.click(screen.getByRole('button', { name: 'Save folder' }))

      expect(screen.getByRole('button', { name })).toBeDisabled()
      expect(screen.getByRole('button', { name: `Delete backup ${NEWER.name}` })).toBeEnabled()
      finish()
      await waitFor(() => expect(screen.getByRole('button', { name })).toBeEnabled())
    })

    it('asks to reconnect when the access expired', async () => {
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(ListDriveBackups).mockRejectedValue('google drive access expired or was revoked')
      render(<BackupScreen />)

      expect(await screen.findByRole('button', { name: 'Reconnect' })).toBeEnabled()
    })

    it('shows a backup that was stored here although its upload failed', async () => {
      const user = userEvent.setup()
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(ListBackups)
        .mockResolvedValueOnce([] as never)
        .mockResolvedValue([NEWER] as never)
      vi.mocked(CreateBackup).mockRejectedValue(
        'backup: stored on this computer but not uploaded: google drive could not be reached',
      )
      render(<BackupScreen />)
      await screen.findByText('No backups yet.')
      await screen.findByText('No backups in Google Drive yet.')

      await user.click(screen.getByRole('button', { name: 'Create backup' }))

      expect(await screen.findByRole('alert')).toHaveTextContent(
        'The backup was saved on this computer, but not in Google Drive. Google Drive could not be reached.',
      )
      expect(within(await local()).getAllByRole('listitem')).toHaveLength(1)
    })

    it('restores from Drive after confirmation, not from this computer', async () => {
      const user = userEvent.setup()
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(ListDriveBackups).mockResolvedValue([NEWER] as never)
      render(<BackupScreen />)

      await user.click(
        await screen.findByRole('button', {
          name: `Restore backup ${NEWER.name} from Google Drive`,
        }),
      )
      const dialog = await screen.findByRole('alertdialog')
      expect(RestoreDriveBackup).not.toHaveBeenCalled()
      await user.click(within(dialog).getByRole('button', { name: 'Yes, restore this backup' }))

      expect(RestoreDriveBackup).toHaveBeenCalledWith(NEWER.name)
      expect(RestoreBackup).not.toHaveBeenCalled()
    })

    it('moves a Drive backup to the trash and refreshes only that list', async () => {
      const user = userEvent.setup()
      vi.mocked(GetDriveStatus).mockResolvedValue(CONNECTED)
      vi.mocked(ListDriveBackups)
        .mockResolvedValueOnce([NEWER] as never)
        .mockResolvedValue([] as never)
      render(<BackupScreen />)

      await user.click(
        await screen.findByRole('button', {
          name: `Delete backup ${NEWER.name} from Google Drive`,
        }),
      )
      const dialog = await screen.findByRole('alertdialog')
      expect(dialog).toHaveTextContent('moves the backup to the trash of your Google Drive')
      await user.click(within(dialog).getByRole('button', { name: 'Yes, delete this backup' }))

      expect(DeleteDriveBackup).toHaveBeenCalledWith(NEWER.name)
      expect(DeleteBackup).not.toHaveBeenCalled()
      expect(await screen.findByText('No backups in Google Drive yet.')).toBeInTheDocument()
      expect(ListBackups).toHaveBeenCalledTimes(1)
    })
  })
})
