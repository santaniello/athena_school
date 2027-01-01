import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  CancelDriveLogin,
  ConnectDrive,
  DisconnectDrive,
  ReconnectDrive,
  SetDriveEnabled,
  SetDriveFolder,
} from '../../wailsjs/go/desktop/App'
import { GoogleDriveSection } from './google-drive-section'

vi.mock('../../wailsjs/go/desktop/App', () => ({
  CancelDriveLogin: vi.fn(),
  ConnectDrive: vi.fn(),
  DisconnectDrive: vi.fn(),
  ReconnectDrive: vi.fn(),
  SetDriveEnabled: vi.fn(),
  SetDriveFolder: vi.fn(),
}))

const DISCONNECTED = { connected: false, enabled: false, folderName: '' }
const CONNECTED = { connected: true, enabled: true, folderName: 'Mine' }

function renderSection(status = CONNECTED, needsReconnect = false) {
  const onChanged = vi.fn().mockResolvedValue(undefined)
  render(
    <GoogleDriveSection
      status={status}
      needsReconnect={needsReconnect}
      onChanged={onChanged}
      onBusyChange={vi.fn()}
    />,
  )
  return onChanged
}

describe('GoogleDriveSection', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    for (const call of [
      CancelDriveLogin,
      ConnectDrive,
      DisconnectDrive,
      ReconnectDrive,
      SetDriveEnabled,
      SetDriveFolder,
    ]) {
      vi.mocked(call as () => Promise<void>).mockResolvedValue()
    }
  })

  it('connects with the typed client and the default folder, then forgets the client', async () => {
    const user = userEvent.setup()
    const onChanged = renderSection(DISCONNECTED)
    expect(screen.getByLabelText('Client secret')).toHaveAttribute('type', 'password')

    await user.type(screen.getByLabelText('Client ID'), 'the-id')
    await user.type(screen.getByLabelText('Client secret'), 'shh')
    await user.click(screen.getByRole('button', { name: 'Connect Google Drive' }))

    expect(ConnectDrive).toHaveBeenCalledWith({
      clientId: 'the-id',
      clientSecret: 'shh',
      folderName: 'Athena Backups',
    })
    expect(onChanged).toHaveBeenCalledTimes(1)
    expect(screen.getByLabelText('Client ID')).toHaveValue('')
    expect(screen.getByLabelText('Client secret')).toHaveValue('')
  })

  it('can cancel a login that waits for the browser, without showing an error', async () => {
    const user = userEvent.setup()
    let fail: (reason: string) => void = () => {}
    vi.mocked(ConnectDrive).mockReturnValue(new Promise((_, reject) => (fail = reject)))
    vi.mocked(CancelDriveLogin).mockImplementation(async () => fail('context canceled'))
    renderSection(DISCONNECTED)
    await user.type(screen.getByLabelText('Client ID'), 'the-id')
    await user.click(screen.getByRole('button', { name: 'Connect Google Drive' }))
    expect(screen.getByRole('button', { name: 'Connecting...' })).toBeDisabled()
    expect(screen.getByText('Finish the login in your browser...')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Cancel login' }))

    expect(await screen.findByRole('button', { name: 'Connect Google Drive' })).toBeEnabled()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByLabelText('Client ID')).toHaveValue('the-id')
  })

  it('shows why connecting failed, drops the secret and reloads the status', async () => {
    const user = userEvent.setup()
    vi.mocked(ConnectDrive).mockRejectedValue('google client id is invalid')
    const onChanged = renderSection(DISCONNECTED)
    await user.type(screen.getByLabelText('Client ID'), 'x')
    await user.type(screen.getByLabelText('Client secret'), 'shh')

    await user.click(screen.getByRole('button', { name: 'Connect Google Drive' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('That is not a Google client ID')
    expect(screen.getByLabelText('Client secret')).toHaveValue('')
    expect(onChanged).toHaveBeenCalledTimes(1)
  })

  it('turns the copy off', async () => {
    const user = userEvent.setup()
    const onChanged = renderSection()

    await user.click(screen.getByRole('checkbox', { name: /Copy every new backup/ }))

    expect(SetDriveEnabled).toHaveBeenCalledWith(false)
    expect(onChanged).toHaveBeenCalledTimes(1)
  })

  it('saves another folder', async () => {
    const user = userEvent.setup()
    renderSection()
    const folder = screen.getByLabelText('Folder name')
    expect(folder).toHaveValue('Mine')

    await user.clear(folder)
    await user.type(folder, 'Other')
    await user.click(screen.getByRole('button', { name: 'Save folder' }))

    expect(SetDriveFolder).toHaveBeenCalledWith('Other')
  })

  it('keeps the typed folder when saving it fails', async () => {
    const user = userEvent.setup()
    vi.mocked(SetDriveFolder).mockRejectedValue('google drive folder name is invalid')
    renderSection()
    await user.type(screen.getByLabelText('Folder name'), '/x')

    await user.click(screen.getByRole('button', { name: 'Save folder' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('no slash')
    expect(screen.getByLabelText('Folder name')).toHaveValue('Mine/x')
  })

  it('disconnects', async () => {
    const user = userEvent.setup()
    const onChanged = renderSection()

    await user.click(screen.getByRole('button', { name: 'Disconnect' }))

    expect(DisconnectDrive).toHaveBeenCalledTimes(1)
    expect(onChanged).toHaveBeenCalledTimes(1)
  })

  it('offers to reconnect only when the access expired', async () => {
    const user = userEvent.setup()
    renderSection(CONNECTED, true)

    await user.click(screen.getByRole('button', { name: 'Reconnect' }))

    expect(ReconnectDrive).toHaveBeenCalledTimes(1)
  })

  it('cancels a pending login when the user leaves the screen', async () => {
    const user = userEvent.setup()
    vi.mocked(ConnectDrive).mockReturnValue(new Promise(() => {}))
    const { unmount } = render(
      <GoogleDriveSection
        status={DISCONNECTED}
        needsReconnect={false}
        onChanged={vi.fn()}
        onBusyChange={vi.fn()}
      />,
    )
    await user.type(screen.getByLabelText('Client ID'), 'the-id')
    await user.click(screen.getByRole('button', { name: 'Connect Google Drive' }))
    expect(CancelDriveLogin).not.toHaveBeenCalled()

    unmount()

    expect(CancelDriveLogin).toHaveBeenCalledTimes(1)
  })

  it('cancels nothing when it leaves without a pending login', () => {
    const { unmount } = render(
      <GoogleDriveSection
        status={CONNECTED}
        needsReconnect={false}
        onChanged={vi.fn()}
        onBusyChange={vi.fn()}
      />,
    )

    unmount()

    expect(CancelDriveLogin).not.toHaveBeenCalled()
  })
})
