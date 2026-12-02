import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  cancelChallengeGeneration,
  draftCanonicalProblem,
  generateCanonicalChallenge,
  registerCanonicalProblem,
} from '@/lib/exercise'
import { RegisterCanonicalProblemDialog } from './register-canonical-problem-dialog'

vi.mock('@/lib/exercise', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/exercise')>()
  return {
    ...original,
    registerCanonicalProblem: vi.fn(),
    generateCanonicalChallenge: vi.fn(),
    draftCanonicalProblem: vi.fn(),
    cancelChallengeGeneration: vi.fn(),
  }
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

const generated = {
  id: 'c1',
  kind: 'INTERVIEW',
  title: 'URL shortener',
  topic: 'URL shortener',
  difficulty: 'INTERMEDIATE',
  timeLimitMinutes: 45,
}

describe('RegisterCanonicalProblemDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(generateCanonicalChallenge).mockResolvedValue(generated)
  })

  it('renders nothing while closed', () => {
    renderDialog(false)

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('sends the typed problem without the blank core lines and tells the screen', async () => {
    const user = userEvent.setup()
    vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
    const props = renderDialog()
    await fillValidForm(user)
    await user.click(screen.getByRole('combobox', { name: 'Level' }))
    await user.click(await screen.findByRole('option', { name: 'Advanced' }))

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
      expect(screen.getByRole('combobox', { name: 'Level' })).toHaveAttribute(
        'aria-invalid',
        'true',
      ),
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

  const draft = {
    nameEn: 'Rate limiter',
    namePt: 'Limitador de taxa',
    summaryEn: 'Limits calls.',
    summaryPt: 'Limita chamadas.',
    level: 'ADVANCED' as const,
    core: ['Reject excess calls', 'Per-client limits'],
    scaleBeginner: '1k rps',
    scaleIntermediate: '100k rps',
    scaleAdvanced: '10M rps',
    referenceUnread: false,
  }

  it('fills the form from the draft, keeps every field editable and registers the edit', async () => {
    const user = userEvent.setup()
    vi.mocked(draftCanonicalProblem).mockResolvedValueOnce(draft)
    vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
    renderDialog()
    await user.type(screen.getByLabelText('Problem name'), 'Rate limiter')
    await user.type(screen.getByLabelText('Reference link (optional)'), 'https://x.test')

    await user.click(screen.getByRole('button', { name: 'Fill the form' }))

    await waitFor(() =>
      expect(screen.getByLabelText('Name (Portuguese)')).toHaveValue('Limitador de taxa'),
    )
    expect(draftCanonicalProblem).toHaveBeenCalledWith('Rate limiter', 'https://x.test')
    expect(screen.getByRole('combobox', { name: 'Level' })).toHaveTextContent('Advanced')
    expect(screen.getByLabelText('Core 2')).toHaveValue('Per-client limits')
    await user.clear(screen.getByLabelText('Scale: advanced'))
    await user.type(screen.getByLabelText('Scale: advanced'), 'edited')
    await user.click(screen.getByRole('button', { name: 'Register' }))
    await waitFor(() =>
      expect(registerCanonicalProblem).toHaveBeenCalledWith(
        expect.objectContaining({ scaleAdvanced: 'edited', level: 'ADVANCED' }),
      ),
    )
  })

  it('needs a name to fill and warns when the link was not read', async () => {
    const user = userEvent.setup()
    vi.mocked(draftCanonicalProblem).mockResolvedValueOnce({ ...draft, referenceUnread: true })
    renderDialog()
    expect(screen.getByRole('button', { name: 'Fill the form' })).toBeDisabled()

    await user.type(screen.getByLabelText('Problem name'), 'Rate limiter')
    await user.click(screen.getByRole('button', { name: 'Fill the form' }))

    expect(await screen.findByRole('status')).toHaveTextContent('Could not read the link')
  })

  it('cancels a fill in flight and keeps what was typed', async () => {
    const user = userEvent.setup()
    vi.mocked(draftCanonicalProblem).mockRejectedValueOnce(
      new Error(JSON.stringify({ code: 'cancelled', message: 'cancelled' })),
    )
    renderDialog()
    await user.type(screen.getByLabelText('Name (English)'), 'Mine')
    await user.type(screen.getByLabelText('Problem name'), 'Rate limiter')

    await user.click(screen.getByRole('button', { name: 'Fill the form' }))

    await waitFor(() => expect(screen.getByRole('button', { name: 'Fill the form' })).toBeEnabled())
    expect(screen.getByLabelText('Name (English)')).toHaveValue('Mine')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(cancelChallengeGeneration).not.toHaveBeenCalled()
  })

  it('Cancel calls the backend and the answer of that fill never replaces the typed text', async () => {
    const user = userEvent.setup()
    let answer: (value: typeof draft) => void = () => {}
    vi.mocked(draftCanonicalProblem).mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve
      }),
    )
    renderDialog()
    await user.type(screen.getByLabelText('Name (English)'), 'Mine')
    await user.type(screen.getByLabelText('Problem name'), 'Rate limiter')
    await user.click(screen.getByRole('button', { name: 'Fill the form' }))

    // The first Cancel is the one of the fill; the second closes the dialog.
    await user.click(screen.getAllByRole('button', { name: 'Cancel' })[0])
    expect(cancelChallengeGeneration).toHaveBeenCalledOnce()
    answer(draft)

    await waitFor(() => expect(screen.getByRole('button', { name: 'Fill the form' })).toBeEnabled())
    expect(screen.getByLabelText('Name (English)')).toHaveValue('Mine')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('leaves the level empty when the draft has no valid level', async () => {
    const user = userEvent.setup()
    vi.mocked(draftCanonicalProblem).mockResolvedValueOnce({ ...draft, level: '' })
    renderDialog()
    await user.type(screen.getByLabelText('Problem name'), 'Rate limiter')

    await user.click(screen.getByRole('button', { name: 'Fill the form' }))

    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Level' })).toHaveTextContent('Choose a level'),
    )
  })

  describe('generating the challenge on save (spec 7.6)', () => {
    async function submitValid(user: ReturnType<typeof userEvent.setup>) {
      await fillValidForm(user)
      await user.click(screen.getByRole('button', { name: 'Register' }))
    }

    it('generates the challenge at the problem level and closes when it is done', async () => {
      const user = userEvent.setup()
      vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
      const props = renderDialog()
      await fillValidForm(user)
      await user.click(screen.getByRole('combobox', { name: 'Level' }))
      await user.click(await screen.findByRole('option', { name: 'Advanced' }))

      await user.click(screen.getByRole('button', { name: 'Register' }))

      await waitFor(() => expect(props.onRegistered).toHaveBeenCalledOnce())
      expect(generateCanonicalChallenge).toHaveBeenCalledWith('p1', 'ADVANCED')
      expect(props.onClose).not.toHaveBeenCalled()
    })

    it('shows the progress with a cancel while generating and blocks a second register', async () => {
      const user = userEvent.setup()
      vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
      let done: (value: typeof generated) => void = () => {}
      vi.mocked(generateCanonicalChallenge).mockReturnValueOnce(
        new Promise((resolve) => (done = resolve)),
      )
      const props = renderDialog()

      await submitValid(user)

      expect(await screen.findByRole('status')).toHaveTextContent('Problem saved')
      expect(screen.getByRole('button', { name: 'Register' })).toBeDisabled()
      expect(screen.getByLabelText('Name (English)')).toBeDisabled()
      expect(props.onRegistered).not.toHaveBeenCalled()
      done(generated)
      await waitFor(() => expect(props.onRegistered).toHaveBeenCalled())
    })

    it('cancel stops only the generation: the problem stays and the screen is told', async () => {
      const user = userEvent.setup()
      vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
      let stop: (err: Error) => void = () => {}
      vi.mocked(generateCanonicalChallenge).mockReturnValueOnce(
        new Promise((_, reject) => (stop = reject)),
      )
      vi.mocked(cancelChallengeGeneration).mockImplementationOnce(async () =>
        stop(new Error(JSON.stringify({ code: 'cancelled', message: 'cancelled' }))),
      )
      const props = renderDialog()
      await submitValid(user)

      await user.click(await screen.findByRole('button', { name: 'Cancel generation' }))

      expect(cancelChallengeGeneration).toHaveBeenCalledOnce()
      await waitFor(() => expect(props.onRegistered).toHaveBeenCalledOnce())
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    it('keeps the dialog open with the error and the saved note when the generation fails', async () => {
      const user = userEvent.setup()
      vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
      vi.mocked(generateCanonicalChallenge).mockRejectedValueOnce(new Error('boom'))
      const props = renderDialog()

      await submitValid(user)

      const alert = await screen.findByRole('alert')
      expect(alert).toHaveTextContent('Something went wrong. Please try again.')
      expect(screen.getByRole('status')).toHaveTextContent('Problem saved')
      expect(props.onRegistered).not.toHaveBeenCalled()
      expect(screen.getByRole('button', { name: 'Register' })).toBeDisabled()

      await user.click(screen.getAllByRole('button', { name: 'Close' })[0])

      expect(props.onRegistered).toHaveBeenCalledOnce()
      expect(props.onClose).not.toHaveBeenCalled()
      expect(cancelChallengeGeneration).not.toHaveBeenCalled()
    })

    it('skips the generation with a note when another one is running', async () => {
      const user = userEvent.setup()
      vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
      vi.mocked(generateCanonicalChallenge).mockRejectedValueOnce(
        new Error(JSON.stringify({ code: 'generation_in_progress', message: 'm' })),
      )
      const props = renderDialog()

      await submitValid(user)

      expect(await screen.findByRole('status')).toHaveTextContent('Another generation is running')
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
      expect(props.onRegistered).not.toHaveBeenCalled()
    })

    it('does not generate when the registration is refused', async () => {
      const user = userEvent.setup()
      vi.mocked(registerCanonicalProblem).mockRejectedValueOnce(
        new Error('{"code":"canonical_problem_name_taken","message":"m","field":"name"}'),
      )
      renderDialog()

      await submitValid(user)

      await screen.findByRole('alert')
      expect(generateCanonicalChallenge).not.toHaveBeenCalled()
    })

    it('cannot be closed while the problem is being stored, so no generation starts unseen', async () => {
      const user = userEvent.setup()
      let stored: (id: string) => void = () => {}
      vi.mocked(registerCanonicalProblem).mockReturnValueOnce(
        new Promise<string>((resolve) => (stored = resolve)),
      )
      const props = renderDialog()
      await submitValid(user)

      expect(screen.getByRole('button', { name: 'Cancel' })).toBeDisabled()
      await user.keyboard('{Escape}')

      expect(props.onClose).not.toHaveBeenCalled()
      expect(props.onRegistered).not.toHaveBeenCalled()
      stored('p1')
      await waitFor(() =>
        expect(generateCanonicalChallenge).toHaveBeenCalledWith('p1', 'INTERMEDIATE'),
      )
    })

    it('closing while generating cancels the generation and keeps the problem', async () => {
      const user = userEvent.setup()
      vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
      vi.mocked(generateCanonicalChallenge).mockReturnValueOnce(new Promise(() => {}))
      const props = renderDialog()
      await submitValid(user)
      await screen.findByRole('status')

      await user.click(screen.getByRole('button', { name: 'Close' }))

      expect(cancelChallengeGeneration).toHaveBeenCalledOnce()
      expect(props.onRegistered).toHaveBeenCalledOnce()
      expect(props.onClose).not.toHaveBeenCalled()
    })
  })
})
