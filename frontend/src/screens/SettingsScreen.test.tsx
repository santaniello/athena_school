import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  FactoryReset,
  GetModelSettings,
  HasOpenRouterKey,
  GetPassScore,
  ListSelectableModels,
  ResetLocalData,
} from '../../wailsjs/go/desktop/App'
import SettingsScreen from './SettingsScreen'

vi.mock('../../wailsjs/go/desktop/App', () => ({
  SaveOpenRouterKey: vi.fn(),
  HasOpenRouterKey: vi.fn(),
  ResetLocalData: vi.fn(),
  FactoryReset: vi.fn(),
  GetModelSettings: vi.fn(),
  SaveModelSettings: vi.fn(),
  ListSelectableModels: vi.fn(),
  GetPassScore: vi.fn(),
  SetPassScore: vi.fn(),
}))

describe('SettingsScreen', () => {
  beforeEach(() => {
    vi.mocked(HasOpenRouterKey).mockResolvedValue(false)
    vi.mocked(GetModelSettings).mockResolvedValue({
      current: {
        study: '',
        conversationSummary: '',
        queryEnrichment: '',
        noteFormatting: '',
        architectureLab: '',
        quiz: '',
        mindMap: '',
        embedding: '',
      },
      defaults: {
        study: 'anthropic/claude-sonnet-4.5',
        conversationSummary: 'openai/gpt-4o-mini',
        queryEnrichment: 'openai/gpt-4o-mini',
        noteFormatting: 'anthropic/claude-sonnet-4.5',
        architectureLab: 'anthropic/claude-sonnet-4.5',
        quiz: 'anthropic/claude-sonnet-4.5',
        mindMap: 'anthropic/claude-sonnet-4.5',
        embedding: 'openai/text-embedding-3-small',
      },
    } as never)
    vi.mocked(ListSelectableModels).mockResolvedValue({ chat: [], embedding: [] } as never)
    vi.mocked(GetPassScore).mockResolvedValue(80)
  })

  it('shows the stored minimum passing score', async () => {
    vi.mocked(GetPassScore).mockResolvedValue(72)
    render(<SettingsScreen />)

    expect(await screen.findByLabelText('Minimum passing score')).toHaveValue(72)
  })

  it('shows that a key is already configured, without ever showing it', async () => {
    // Given a key is already saved
    vi.mocked(HasOpenRouterKey).mockResolvedValue(true)
    render(<SettingsScreen />)

    // Then a status message says so, and the masked field itself stays blank
    expect(await screen.findByText(/key is already configured/i)).toBeInTheDocument()
    expect(screen.getByLabelText('OpenRouter key')).toHaveValue('')
  })

  it('shows that no key is configured yet', async () => {
    // Given no key is saved
    vi.mocked(HasOpenRouterKey).mockResolvedValue(false)
    render(<SettingsScreen />)

    // Then a status message says so
    expect(await screen.findByText(/no key configured yet/i)).toBeInTheDocument()
  })

  it('renders the Models section before the OpenRouter key section', async () => {
    // Given the settings screen
    render(<SettingsScreen />)

    // Then the model selectors are present and come first in the page
    const models = await screen.findByRole('heading', { name: 'Models' })
    const key = screen.getByRole('heading', { name: 'OpenRouter key' })
    expect(await screen.findByRole('combobox', { name: 'Study chat model' })).toBeInTheDocument()
    expect(models.compareDocumentPosition(key) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('renders the OpenRouter key form', () => {
    // Given the settings screen
    render(<SettingsScreen />)

    // Then the shared OpenRouter key form is present
    expect(screen.getByLabelText('OpenRouter key')).toBeInTheDocument()
  })

  it('offers no profile form, which lives in the Profile tab', () => {
    // Given the settings screen
    render(<SettingsScreen />)

    // Then no profile field is present
    expect(screen.queryByLabelText('Assistant name')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
  })

  it('offers no knowledge extraction setting, since extraction no longer exists', () => {
    // Given the settings screen
    render(<SettingsScreen />)

    // Then there is no extraction section or control
    expect(screen.queryByText('Knowledge extraction')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Maximum items per extraction')).not.toBeInTheDocument()
  })

  it('opens the reset dialog from the Danger zone button', async () => {
    // Given the settings screen
    const user = userEvent.setup()
    render(<SettingsScreen />)

    // When clicking "Reset data…"
    await user.click(screen.getByRole('button', { name: 'Reset data…' }))

    // Then the dialog with both choices appears
    expect(await screen.findByText('Choose a reset')).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: 'Factory reset' })).toBeInTheDocument()
  })

  async function openAndChoose(user: ReturnType<typeof userEvent.setup>, choice: string) {
    await user.click(screen.getByRole('button', { name: 'Reset data…' }))
    await screen.findByText('Choose a reset')
    await user.click(screen.getByRole('radio', { name: choice }))
  }

  it('calls the reset local data binding when that choice is confirmed', async () => {
    // Given the dialog is open, and the binding never resolves during this assertion
    vi.mocked(ResetLocalData).mockReturnValueOnce(new Promise(() => {}))
    const user = userEvent.setup()
    render(<SettingsScreen />)
    await openAndChoose(user, 'Reset local data')

    // When confirming inside the dialog
    await user.click(screen.getByRole('button', { name: 'Yes, reset local data' }))

    // Then only that binding is called and the dialog reports progress
    expect(ResetLocalData).toHaveBeenCalledOnce()
    expect(FactoryReset).not.toHaveBeenCalled()
    expect(await screen.findByRole('button', { name: 'Resetting...' })).toBeDisabled()
  })

  it('calls the factory reset binding when that choice is confirmed', async () => {
    // Given the dialog is open, and the binding never resolves during this assertion
    vi.mocked(FactoryReset).mockReturnValueOnce(new Promise(() => {}))
    const user = userEvent.setup()
    render(<SettingsScreen />)
    await openAndChoose(user, 'Factory reset')

    // When confirming inside the dialog
    await user.click(screen.getByRole('button', { name: 'Yes, factory reset' }))

    // Then only the factory binding is called
    expect(FactoryReset).toHaveBeenCalledOnce()
    expect(ResetLocalData).not.toHaveBeenCalled()
    expect(await screen.findByRole('button', { name: 'Resetting...' })).toBeDisabled()
  })

  it('shows an inline error and re-enables the dialog when the reset binding rejects', async () => {
    // Given a rejected reset
    vi.mocked(ResetLocalData).mockRejectedValueOnce(new Error('sqlite: resetting local data: boom'))
    const user = userEvent.setup()
    render(<SettingsScreen />)
    await openAndChoose(user, 'Reset local data')

    // When confirming
    await user.click(screen.getByRole('button', { name: 'Yes, reset local data' }))

    // Then the error is shown inside the dialog and its action is usable again
    expect(
      await within(screen.getByRole('alertdialog')).findByText(
        'sqlite: resetting local data: boom',
      ),
    ).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Yes, reset local data' })).toBeEnabled()
  })

  it('shows an inline error when the factory reset binding rejects', async () => {
    // Given a rejected factory reset
    vi.mocked(FactoryReset).mockRejectedValueOnce(new Error('reset: deleting the profile: boom'))
    const user = userEvent.setup()
    render(<SettingsScreen />)
    await openAndChoose(user, 'Factory reset')

    // When confirming
    await user.click(screen.getByRole('button', { name: 'Yes, factory reset' }))

    // Then the error is shown inside the dialog and the choice can be confirmed again
    expect(
      await within(screen.getByRole('alertdialog')).findByText('reset: deleting the profile: boom'),
    ).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Yes, factory reset' })).toBeEnabled()
  })

  it('closes the reset dialog when Cancel is clicked', async () => {
    // Given the dialog is open
    const user = userEvent.setup()
    render(<SettingsScreen />)
    await user.click(screen.getByRole('button', { name: 'Reset data…' }))
    await screen.findByText('Choose a reset')

    // When cancelling
    await user.click(screen.getByRole('button', { name: 'Cancel' }))

    // Then the dialog closes without calling any binding
    expect(screen.queryByText('Choose a reset')).not.toBeInTheDocument()
    expect(ResetLocalData).not.toHaveBeenCalled()
    expect(FactoryReset).not.toHaveBeenCalled()
  })
})
