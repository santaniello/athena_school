import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { registerCanonicalProblem } from '@/lib/exercise'
import { RegisterCanonicalProblemDialog } from './register-canonical-problem-dialog'

vi.mock('@/lib/exercise', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/exercise')>()
  return { ...original, registerCanonicalProblem: vi.fn() }
})

function renderDialog(open = true) {
  const props = { open, onClose: vi.fn(), onRegistered: vi.fn() }
  render(<RegisterCanonicalProblemDialog {...props} />)
  return props
}

async function fill(user: ReturnType<typeof userEvent.setup>, label: string, value: string) {
  await user.type(screen.getByLabelText(label), value)
}

async function fillValidForm(user: ReturnType<typeof userEvent.setup>) {
  await fill(user, 'Name (English)', ' URL shortener ')
  await fill(user, 'Name (Portuguese)', 'Encurtador de URL')
  await fill(user, 'Summary (English)', 'Short links.')
  await fill(user, 'Summary (Portuguese)', 'Links curtos.')
  await fill(user, 'Core 1', 'Create a short URL')
  await fill(user, 'Core 2', 'Redirect it')
  await fill(user, 'Scale: beginner', 'small')
  await fill(user, 'Scale: intermediate', 'medium')
  await fill(user, 'Scale: advanced', 'large')
}

describe('RegisterCanonicalProblemDialog', () => {
  beforeEach(() => vi.clearAllMocks())

  it('renders nothing while closed', () => {
    renderDialog(false)

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('sends the typed problem without the blank core lines and tells the screen', async () => {
    const user = userEvent.setup()
    vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
    const props = renderDialog()
    await fillValidForm(user)
    await user.selectOptions(screen.getByLabelText('Level'), 'ADVANCED')

    await user.click(screen.getByRole('button', { name: 'Register' }))

    await waitFor(() => expect(props.onRegistered).toHaveBeenCalled())
    expect(registerCanonicalProblem).toHaveBeenCalledWith({
      nameEn: ' URL shortener ',
      namePt: 'Encurtador de URL',
      summaryEn: 'Short links.',
      summaryPt: 'Links curtos.',
      level: 'ADVANCED',
      core: ['Create a short URL', 'Redirect it'],
      scaleBeginner: 'small',
      scaleIntermediate: 'medium',
      scaleAdvanced: 'large',
    })
  })

  it('defaults the level to intermediate', async () => {
    const user = userEvent.setup()
    vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
    renderDialog()
    await fillValidForm(user)

    await user.click(screen.getByRole('button', { name: 'Register' }))

    await waitFor(() =>
      expect(registerCanonicalProblem).toHaveBeenCalledWith(
        expect.objectContaining({ level: 'INTERMEDIATE' }),
      ),
    )
  })

  it('marks the field the backend names and keeps what was typed', async () => {
    const user = userEvent.setup()
    vi.mocked(registerCanonicalProblem).mockRejectedValueOnce(
      new Error(
        '{"code":"invalid_canonical_problem","message":"core must have 2 to 4 lines","field":"core"}',
      ),
    )
    const props = renderDialog()
    await fillValidForm(user)

    await user.click(screen.getByRole('button', { name: 'Register' }))

    expect(await screen.findByText('Write 2 to 4 core lines.')).toBeInTheDocument()
    expect(screen.getByLabelText('Core 1')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('Name (English)')).not.toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('Name (English)')).toHaveValue(' URL shortener ')
    expect(props.onRegistered).not.toHaveBeenCalled()
  })

  it.each([
    ['name', 'Name (English)', 'Name (Portuguese)'],
    ['summary', 'Summary (English)', 'Summary (Portuguese)'],
    ['scale', 'Scale: beginner', 'Scale: advanced'],
  ])('marks every input of the %s field', async (field, first, last) => {
    const user = userEvent.setup()
    vi.mocked(registerCanonicalProblem).mockRejectedValueOnce(
      new Error(`{"code":"invalid_canonical_problem","message":"m","field":"${field}"}`),
    )
    renderDialog()
    await fillValidForm(user)

    await user.click(screen.getByRole('button', { name: 'Register' }))

    await waitFor(() =>
      expect(screen.getByLabelText(first)).toHaveAttribute('aria-invalid', 'true'),
    )
    expect(screen.getByLabelText(last)).toHaveAttribute('aria-invalid', 'true')
  })

  it('marks the level when it is the invalid field', async () => {
    const user = userEvent.setup()
    vi.mocked(registerCanonicalProblem).mockRejectedValueOnce(
      new Error('{"code":"invalid_canonical_problem","message":"m","field":"level"}'),
    )
    renderDialog()
    await fillValidForm(user)

    await user.click(screen.getByRole('button', { name: 'Register' }))

    await waitFor(() =>
      expect(screen.getByLabelText('Level')).toHaveAttribute('aria-invalid', 'true'),
    )
  })

  it('says the name is taken and marks both names', async () => {
    const user = userEvent.setup()
    vi.mocked(registerCanonicalProblem).mockRejectedValueOnce(
      new Error('{"code":"canonical_problem_name_taken","message":"m","field":"name"}'),
    )
    renderDialog()
    await fillValidForm(user)

    await user.click(screen.getByRole('button', { name: 'Register' }))

    expect(await screen.findByText(/already exists/)).toBeInTheDocument()
    expect(screen.getByLabelText('Name (English)')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('Name (Portuguese)')).toHaveAttribute('aria-invalid', 'true')
  })

  it('shows a generic message for an error with no field', async () => {
    const user = userEvent.setup()
    vi.mocked(registerCanonicalProblem).mockRejectedValueOnce(new Error('boom'))
    renderDialog()
    await fillValidForm(user)

    await user.click(screen.getByRole('button', { name: 'Register' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Something went wrong. Please try again.',
    )
  })

  it('clears the error when the user submits again and disables the button while saving', async () => {
    const user = userEvent.setup()
    let resolve: (id: string) => void = () => {}
    vi.mocked(registerCanonicalProblem)
      .mockRejectedValueOnce(new Error('boom'))
      .mockReturnValueOnce(new Promise<string>((done) => (resolve = done)))
    const props = renderDialog()
    await fillValidForm(user)
    await user.click(screen.getByRole('button', { name: 'Register' }))
    await screen.findByRole('alert')

    await user.click(screen.getByRole('button', { name: 'Register' }))

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Register' })).toBeDisabled()
    resolve('p1')
    await waitFor(() => expect(props.onRegistered).toHaveBeenCalled())
  })

  it('closes on cancel', async () => {
    const user = userEvent.setup()
    const props = renderDialog()

    await user.click(screen.getByRole('button', { name: 'Cancel' }))

    expect(props.onClose).toHaveBeenCalled()
    expect(registerCanonicalProblem).not.toHaveBeenCalled()
  })
})
