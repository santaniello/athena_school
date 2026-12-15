import { describe, expect, it, vi } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { ResetLocalDataDialog } from './reset-local-data-dialog'

function renderOpen(overrides: Partial<Parameters<typeof ResetLocalDataDialog>[0]> = {}) {
  const props = { open: true, pending: false, onCancel: vi.fn(), onConfirm: vi.fn(), ...overrides }
  render(<ResetLocalDataDialog {...props} />)
  return props
}

describe('ResetLocalDataDialog', () => {
  it('is closed when open is false', () => {
    // Given the dialog is closed
    renderOpen({ open: false })

    // Then no dialog content is shown
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })

  it('offers both resets and nothing is chosen at first', () => {
    // Given the dialog is open
    renderOpen()

    // Then both choices are listed, unchecked, and the confirm button waits for a choice
    expect(screen.getByRole('radio', { name: 'Reset local data' })).not.toBeChecked()
    expect(screen.getByRole('radio', { name: 'Factory reset' })).not.toBeChecked()
    expect(screen.getByRole('button', { name: 'Select an option' })).toBeDisabled()
  })

  it('explains what reset local data deletes and keeps', () => {
    // Given the dialog is open
    renderOpen()

    // Then the copy names the content that goes and the registration that stays
    expect(screen.getByText(/every study session/)).toBeInTheDocument()
    expect(
      screen.getByText('Keeps your OpenRouter key, your profile and your usage history.'),
    ).toBeInTheDocument()
  })

  it('explains what the factory reset deletes and warns it starts over', () => {
    // Given the dialog is open
    renderOpen()

    // Then the copy says the registration goes too and the app starts over
    expect(
      screen.getByText(
        'Deletes everything above, plus your OpenRouter key, your profile and your usage history.',
      ),
    ).toBeInTheDocument()
    expect(
      screen.getByText(/enter a new OpenRouter key and go through onboarding again/),
    ).toBeInTheDocument()
    expect(screen.getByText(/models, passing score and logging settings/)).toBeInTheDocument()
  })

  it('styles its title like the regular dialog title', () => {
    // Given the dialog is open
    renderOpen()

    // Then the title follows the shared 18px semibold hierarchy
    const title = screen.getByText('Choose a reset')
    expect(title.className).toContain('text-lg')
    expect(title.className).toContain('font-semibold')
  })

  it('confirms the content reset with its own label and scope', async () => {
    // Given an open dialog
    const props = renderOpen()
    const user = userEvent.setup()

    // When choosing Reset local data and confirming
    await user.click(screen.getByRole('radio', { name: 'Reset local data' }))
    await user.click(screen.getByRole('button', { name: 'Yes, reset local data' }))

    // Then the owner is notified with the content scope
    expect(props.onConfirm).toHaveBeenCalledExactlyOnceWith('content')
  })

  it('confirms the factory reset with its own label and scope', async () => {
    // Given an open dialog
    const props = renderOpen()
    const user = userEvent.setup()

    // When choosing Factory reset and confirming
    await user.click(screen.getByRole('radio', { name: 'Factory reset' }))
    await user.click(screen.getByRole('button', { name: 'Yes, factory reset' }))

    // Then the owner is notified with the factory scope
    expect(props.onConfirm).toHaveBeenCalledExactlyOnceWith('factory')
  })

  it('forgets the choice when it is closed and opened again', async () => {
    // Given a choice made in an open dialog
    const user = userEvent.setup()
    const props = { pending: false, onCancel: vi.fn(), onConfirm: vi.fn() }
    const { rerender } = render(<ResetLocalDataDialog open {...props} />)
    await user.click(screen.getByRole('radio', { name: 'Factory reset' }))

    // When it closes and opens again
    rerender(<ResetLocalDataDialog open={false} {...props} />)
    rerender(<ResetLocalDataDialog open {...props} />)

    // Then nothing is chosen, so a destructive choice never carries over
    expect(screen.getByRole('radio', { name: 'Factory reset' })).not.toBeChecked()
    expect(screen.getByRole('button', { name: 'Select an option' })).toBeDisabled()
  })

  it('calls onCancel when Cancel is clicked', async () => {
    // Given an open dialog
    const props = renderOpen()
    const user = userEvent.setup()

    // When cancelling
    await user.click(screen.getByRole('button', { name: 'Cancel' }))

    // Then the owner is notified without confirming
    expect(props.onCancel).toHaveBeenCalledOnce()
    expect(props.onConfirm).not.toHaveBeenCalled()
  })

  it('disables the choices and both actions and shows progress while pending', async () => {
    // Given a reset in flight after a choice
    const user = userEvent.setup()
    const props = { onCancel: vi.fn(), onConfirm: vi.fn() }
    const { rerender } = render(<ResetLocalDataDialog open pending={false} {...props} />)
    await user.click(screen.getByRole('radio', { name: 'Reset local data' }))
    rerender(<ResetLocalDataDialog open pending {...props} />)

    // Then the confirm button reports progress and everything is disabled
    expect(screen.getByRole('button', { name: 'Resetting...' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeDisabled()
    expect(screen.getByRole('radio', { name: 'Factory reset' })).toBeDisabled()
  })

  it('shows the failed reset error inside the dialog and keeps the choice', async () => {
    // Given a choice was confirmed and the reset failed
    const user = userEvent.setup()
    const props = { onCancel: vi.fn(), onConfirm: vi.fn() }
    const { rerender } = render(<ResetLocalDataDialog open pending={false} {...props} />)
    await user.click(screen.getByRole('radio', { name: 'Factory reset' }))
    rerender(<ResetLocalDataDialog open pending={false} error="reset: boom" {...props} />)

    // Then the error is inside the dialog and the same choice can be confirmed again
    expect(within(screen.getByRole('alertdialog')).getByText('reset: boom')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Yes, factory reset' })).toBeEnabled()
  })
})
