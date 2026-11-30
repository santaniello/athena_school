import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { canonicalProblemDeletionImpact, deleteCanonicalProblem } from '@/lib/exercise'
import { DeleteCanonicalProblemDialog } from './delete-canonical-problem-dialog'

vi.mock('@/lib/exercise', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/exercise')>()
  return {
    ...original,
    canonicalProblemDeletionImpact: vi.fn(),
    deleteCanonicalProblem: vi.fn(),
  }
})

const problem = { id: 'p1', name: 'URL shortener' }

function renderDialog(target: typeof problem | null = problem) {
  const props = { problem: target, onClose: vi.fn(), onDeleted: vi.fn() }
  render(<DeleteCanonicalProblemDialog {...props} />)
  return props
}

describe('DeleteCanonicalProblemDialog', () => {
  beforeEach(() => vi.clearAllMocks())

  it('renders nothing with no problem', () => {
    renderDialog(null)

    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(canonicalProblemDeletionImpact).not.toHaveBeenCalled()
  })

  it('states what goes with the problem before deleting it', async () => {
    vi.mocked(canonicalProblemDeletionImpact).mockResolvedValueOnce({ challenges: 2, attempts: 4 })

    renderDialog()

    expect(await screen.findByText(/2 challenges, 4 attempts/)).toBeInTheDocument()
    expect(screen.getByText('Delete URL shortener?')).toBeInTheDocument()
    expect(canonicalProblemDeletionImpact).toHaveBeenCalledWith('p1')
  })

  it('uses the singular for one challenge and one attempt', async () => {
    vi.mocked(canonicalProblemDeletionImpact).mockResolvedValueOnce({ challenges: 1, attempts: 1 })

    renderDialog()

    expect(await screen.findByText(/1 challenge, 1 attempt\b/)).toBeInTheDocument()
  })

  it('cannot be confirmed before the counts are known', async () => {
    vi.mocked(canonicalProblemDeletionImpact).mockReturnValueOnce(new Promise(() => {}))

    renderDialog()

    expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled()
  })

  it('deletes the problem on confirm and tells the screen', async () => {
    const user = userEvent.setup()
    vi.mocked(canonicalProblemDeletionImpact).mockResolvedValueOnce({ challenges: 0, attempts: 0 })
    vi.mocked(deleteCanonicalProblem).mockResolvedValueOnce()
    const props = renderDialog()
    await screen.findByText(/0 challenges, 0 attempts/)

    await user.click(screen.getByRole('button', { name: 'Delete' }))

    await waitFor(() => expect(props.onDeleted).toHaveBeenCalledWith('p1'))
    expect(deleteCanonicalProblem).toHaveBeenCalledWith('p1')
  })

  it('shows the refusal while a generation runs and keeps the problem', async () => {
    const user = userEvent.setup()
    vi.mocked(canonicalProblemDeletionImpact).mockResolvedValueOnce({ challenges: 1, attempts: 0 })
    vi.mocked(deleteCanonicalProblem).mockRejectedValueOnce(
      new Error('{"code":"canonical_problem_generating","message":"m"}'),
    )
    const props = renderDialog()
    await screen.findByText(/1 challenge/)

    await user.click(screen.getByRole('button', { name: 'Delete' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('is being generated')
    expect(props.onDeleted).not.toHaveBeenCalled()
    expect(props.onClose).not.toHaveBeenCalled()
  })

  it('shows a failure to read the counts and offers no deletion', async () => {
    vi.mocked(canonicalProblemDeletionImpact).mockRejectedValueOnce(new Error('boom'))

    renderDialog()

    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong')
    expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled()
  })

  it('closes on cancel without deleting', async () => {
    const user = userEvent.setup()
    vi.mocked(canonicalProblemDeletionImpact).mockResolvedValueOnce({ challenges: 0, attempts: 0 })
    const props = renderDialog()
    await screen.findByText(/0 challenges/)

    await user.click(screen.getByRole('button', { name: 'Cancel' }))

    expect(props.onClose).toHaveBeenCalled()
    expect(deleteCanonicalProblem).not.toHaveBeenCalled()
  })
})
