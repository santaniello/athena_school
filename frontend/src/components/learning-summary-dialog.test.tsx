import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  cancelLearningSummaryGeneration,
  generateLearningSummary,
  getLearningSummary,
  onLearningSummaryFinished,
  type LearningSummaryFinishedEvent,
  type LearningSummaryState,
} from '@/lib/learning-summary'
import { setLabLanguage } from '@/i18n'
import { LearningSummaryDialog } from './learning-summary-dialog'

vi.mock('@/lib/learning-summary', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/learning-summary')>()
  return {
    ...actual,
    cancelLearningSummaryGeneration: vi.fn(),
    generateLearningSummary: vi.fn(),
    getLearningSummary: vi.fn(),
    onLearningSummaryFinished: vi.fn(),
  }
})

const SUMMARY = {
  content:
    '## Concepts learned\n- **LRU**: evicts the least recently used entry.\n\n## Key points and definitions\n- O(1)\n\n## Difficulties and gaps\n- none',
  model: 'anthropic/x',
  language: 'en',
  createdAt: '2026-12-13T09:30:00Z',
}

function state(overrides: Partial<LearningSummaryState> = {}): LearningSummaryState {
  return { summary: null, stale: false, generating: false, ...overrides }
}

let finishedHandler: ((event: LearningSummaryFinishedEvent) => void) | null = null
const unsubscribe = vi.fn()

describe('LearningSummaryDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLabLanguage('en')
    finishedHandler = null
    vi.mocked(onLearningSummaryFinished).mockImplementation((handler) => {
      finishedHandler = handler
      return unsubscribe
    })
  })

  it('renders nothing and reads nothing while closed', () => {
    render(<LearningSummaryDialog open={false} sessionId="session-1" onClose={vi.fn()} />)

    expect(getLearningSummary).not.toHaveBeenCalled()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('offers to generate when there is no summary, then shows the new one', async () => {
    // Given a session without a summary
    vi.mocked(getLearningSummary).mockResolvedValue(state())
    vi.mocked(generateLearningSummary).mockResolvedValueOnce(state({ summary: SUMMARY }))
    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)
    expect(await screen.findByText(/No learning summary yet/)).toBeInTheDocument()

    // When the user generates one
    await userEvent.click(screen.getByRole('button', { name: 'Generate summary' }))

    // Then its sections are shown
    expect(await screen.findByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Difficulties and gaps' })).toBeInTheDocument()
    expect(generateLearningSummary).toHaveBeenCalledWith('session-1')
    expect(screen.getByRole('button', { name: 'Regenerate' })).toBeInTheDocument()
  })

  it('shows a stored summary with its model, without a stale notice', async () => {
    vi.mocked(getLearningSummary).mockResolvedValueOnce(state({ summary: SUMMARY }))

    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)

    expect(await screen.findByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()
    expect(screen.getByText(/with anthropic\/x/)).toBeInTheDocument()
    expect(screen.queryByText(/moved on/)).not.toBeInTheDocument()
    expect(screen.queryByText(/No learning summary yet/)).not.toBeInTheDocument()
    expect(document.querySelector('.text-destructive')).toBeNull()
    expect(getLearningSummary).toHaveBeenCalledWith('session-1')
  })

  it('says when the stored summary is stale', async () => {
    vi.mocked(getLearningSummary).mockResolvedValueOnce(state({ summary: SUMMARY, stale: true }))

    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)

    expect(
      await screen.findByText('The session moved on since this summary was written.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Regenerate' })).toBeEnabled()
  })

  it('shows a running generation and cancels it', async () => {
    // Given a generation the backend reports as running
    vi.mocked(getLearningSummary).mockResolvedValueOnce(state({ generating: true }))
    vi.mocked(cancelLearningSummaryGeneration).mockResolvedValueOnce()
    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)
    expect(await screen.findByText(/Writing the summary/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Generate summary' })).not.toBeInTheDocument()

    // When the user cancels it
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    // Then
    expect(cancelLearningSummaryGeneration).toHaveBeenCalledOnce()
  })

  it('keeps the previous summary visible when a generation fails', async () => {
    // Given a stored summary and a generation that fails
    vi.mocked(getLearningSummary).mockResolvedValue(state({ summary: SUMMARY, stale: true }))
    vi.mocked(generateLearningSummary).mockRejectedValueOnce(
      new Error('{"code":"invalid_generation","message":"x"}'),
    )
    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)
    await screen.findByRole('heading', { name: 'Concepts learned' })

    // When the user regenerates
    await userEvent.click(screen.getByRole('button', { name: 'Regenerate' }))

    // Then the error is shown next to the old summary, with a retry
    expect(
      await screen.findByText('The generated summary was not valid. Try again.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
    expect(screen.queryByText(/moved on/)).not.toBeInTheDocument()
  })

  it('clears the error once a retry succeeds', async () => {
    // Given a failed generation
    vi.mocked(getLearningSummary).mockResolvedValue(state())
    vi.mocked(generateLearningSummary)
      .mockRejectedValueOnce(new Error('{"code":"timeout","message":"x"}'))
      .mockResolvedValueOnce(state({ summary: SUMMARY }))
    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)
    await userEvent.click(await screen.findByRole('button', { name: 'Generate summary' }))
    expect(await screen.findByText('The request took too long. Try again.')).toBeInTheDocument()

    // When the user tries again
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))

    // Then the summary replaces the error
    expect(await screen.findByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()
    expect(screen.queryByText('The request took too long. Try again.')).not.toBeInTheDocument()
  })

  it('shows its own generation as running until it ends', async () => {
    // Given a generation that has not answered yet
    vi.mocked(getLearningSummary).mockResolvedValue(state())
    let finish: (value: LearningSummaryState) => void = () => {}
    vi.mocked(generateLearningSummary).mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve
      }),
    )
    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)

    // When the user starts it
    await userEvent.click(await screen.findByRole('button', { name: 'Generate summary' }))

    // Then it shows as running, without a second Generate
    expect(screen.getByText(/Writing the summary/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Generate summary' })).not.toBeInTheDocument()
    await act(async () => finish(state({ summary: SUMMARY })))
    expect(await screen.findByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()
    expect(screen.queryByText(/Writing the summary/)).not.toBeInTheDocument()
  })

  it('does not generate while the tutor is replying', async () => {
    vi.mocked(getLearningSummary).mockResolvedValueOnce(state())

    render(<LearningSummaryDialog open sessionId="session-1" isStreaming onClose={vi.fn()} />)

    expect(await screen.findByRole('button', { name: 'Generate summary' })).toBeDisabled()
    expect(screen.getByText('Wait for the tutor’s reply to finish.')).toBeInTheDocument()
  })

  it('reads the state again when the reply ends', async () => {
    vi.mocked(getLearningSummary).mockResolvedValue(state())
    const { rerender } = render(
      <LearningSummaryDialog open sessionId="session-1" isStreaming onClose={vi.fn()} />,
    )
    await screen.findByText(/No learning summary yet/)

    rerender(
      <LearningSummaryDialog open sessionId="session-1" isStreaming={false} onClose={vi.fn()} />,
    )

    await waitFor(() => expect(getLearningSummary).toHaveBeenCalledTimes(2))
  })

  it('reads the state again when a generation of its session finishes', async () => {
    // Given an open dialog
    vi.mocked(getLearningSummary)
      .mockResolvedValueOnce(state({ generating: true }))
      .mockResolvedValueOnce(state({ summary: SUMMARY }))
    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)
    await screen.findByText(/Writing the summary/)

    // When another session's generation ends, and then its own
    act(() => finishedHandler?.({ sessionId: 'session-2' }))
    expect(getLearningSummary).toHaveBeenCalledTimes(1)
    act(() => finishedHandler?.({ sessionId: 'session-1' }))

    // Then only its own is read again
    expect(await screen.findByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()
    expect(getLearningSummary).toHaveBeenCalledTimes(2)
  })

  it('reads the state again on every end of a generation, for the session it shows', async () => {
    // Given an open dialog that then shows another session
    vi.mocked(getLearningSummary).mockResolvedValue(state())
    const { rerender } = render(
      <LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />,
    )
    await screen.findByText(/No learning summary yet/)
    rerender(<LearningSummaryDialog open sessionId="session-2" onClose={vi.fn()} />)
    await waitFor(() => expect(getLearningSummary).toHaveBeenLastCalledWith('session-2'))
    vi.mocked(getLearningSummary).mockClear()

    // When two generations of the shown session end
    act(() => finishedHandler?.({ sessionId: 'session-2' }))
    await waitFor(() => expect(getLearningSummary).toHaveBeenCalledTimes(1))
    act(() => finishedHandler?.({ sessionId: 'session-2' }))

    // Then each one is read again
    await waitFor(() => expect(getLearningSummary).toHaveBeenCalledTimes(2))
    expect(getLearningSummary).toHaveBeenCalledWith('session-2')
  })

  it('stops listening once closed', async () => {
    vi.mocked(getLearningSummary).mockResolvedValueOnce(state())
    const { unmount } = render(
      <LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />,
    )
    await screen.findByText(/No learning summary yet/)

    unmount()

    expect(unsubscribe).toHaveBeenCalledOnce()
  })

  it('never renders live links or remote images from the untrusted summary', async () => {
    vi.mocked(getLearningSummary).mockResolvedValueOnce(
      state({
        summary: {
          ...SUMMARY,
          content:
            '## Concepts learned\n- see [docs](https://example.com)\n\n![tracker](https://example.com/x.png)',
        },
      }),
    )

    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)

    await screen.findByRole('heading', { name: 'Concepts learned' })
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(document.querySelector('img')).toBeNull()
    expect(screen.getByText('docs')).toBeInTheDocument()
    expect(screen.getByText('tracker')).toBeInTheDocument()
  })

  it('says it is loading until the state arrives', () => {
    vi.mocked(getLearningSummary).mockReturnValueOnce(new Promise(() => {}))

    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)

    expect(screen.getByText('Loading the learning summary...')).toHaveClass('text-muted-foreground')
  })

  it('says when the state could not be read', async () => {
    vi.mocked(getLearningSummary).mockRejectedValueOnce(new Error('boom'))

    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)

    expect(await screen.findByText('Could not load the learning summary.')).toHaveClass(
      'text-destructive',
    )
  })

  it('reads the state again each time the user retries a failed first read', async () => {
    // Given first reads that fail
    let answer: (value: LearningSummaryState) => void = () => {}
    vi.mocked(getLearningSummary)
      .mockRejectedValueOnce(new Error('boom'))
      .mockRejectedValueOnce(new Error('boom'))
      .mockReturnValueOnce(new Promise((resolve) => (answer = resolve)))
    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)
    await screen.findByText('Could not load the learning summary.')
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))
    await screen.findByText('Could not load the learning summary.')

    // When the user retries again
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))

    // Then it loads again, and shows the state once it arrives
    expect(screen.getByText('Loading the learning summary...')).toBeInTheDocument()
    expect(screen.queryByText('Could not load the learning summary.')).not.toBeInTheDocument()
    act(() => answer(state({ summary: SUMMARY })))
    expect(await screen.findByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()
    expect(getLearningSummary).toHaveBeenCalledTimes(3)
  })

  it('says when a later read fails, keeping the summary and no finished generation', async () => {
    // Given a dialog reopened during a generation, with a previous summary
    vi.mocked(getLearningSummary)
      .mockResolvedValueOnce(state({ summary: SUMMARY, generating: true }))
      .mockRejectedValueOnce(new Error('boom'))
      .mockResolvedValueOnce(state({ summary: SUMMARY }))
    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)
    await screen.findByText(/Writing the summary/)

    // When the generation ends and reading the state again fails
    act(() => finishedHandler?.({ sessionId: 'session-1' }))

    // Then the failure replaces the finished generation, and the summary stays
    expect(await screen.findByText('Could not load the learning summary.')).toHaveClass(
      'text-destructive',
    )
    expect(screen.queryByText(/Writing the summary/)).not.toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()

    // And retrying reads it again and clears the failure
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByRole('button', { name: 'Regenerate' })).toBeInTheDocument()
    expect(screen.queryByText('Could not load the learning summary.')).not.toBeInTheDocument()
    expect(getLearningSummary).toHaveBeenCalledTimes(3)
  })

  it('ignores an answer that arrives after a newer one', async () => {
    // Given a first read that answers late and a second one that answers at once
    let answerLate: (value: LearningSummaryState) => void = () => {}
    vi.mocked(getLearningSummary)
      .mockReturnValueOnce(
        new Promise((resolve) => {
          answerLate = resolve
        }),
      )
      .mockResolvedValueOnce(state({ summary: SUMMARY }))
    const { rerender } = render(
      <LearningSummaryDialog open sessionId="session-1" isStreaming onClose={vi.fn()} />,
    )
    rerender(
      <LearningSummaryDialog open sessionId="session-1" isStreaming={false} onClose={vi.fn()} />,
    )
    await screen.findByRole('heading', { name: 'Concepts learned' })

    // When the first one finally answers
    await act(async () => answerLate(state()))

    // Then the newer state stays
    expect(screen.getByRole('heading', { name: 'Concepts learned' })).toBeInTheDocument()
    expect(screen.queryByText(/No learning summary yet/)).not.toBeInTheDocument()
  })

  it('closes on Escape', async () => {
    vi.mocked(getLearningSummary).mockResolvedValueOnce(state())
    const onClose = vi.fn()
    render(<LearningSummaryDialog open sessionId="session-1" onClose={onClose} />)
    await screen.findByText(/No learning summary yet/)

    await userEvent.keyboard('{Escape}')

    expect(onClose).toHaveBeenCalledOnce()
  })

  it('follows the assistant language', async () => {
    setLabLanguage('pt')
    vi.mocked(getLearningSummary).mockResolvedValueOnce(state())

    render(<LearningSummaryDialog open sessionId="session-1" onClose={vi.fn()} />)

    expect(await screen.findByRole('button', { name: 'Gerar resumo' })).toBeInTheDocument()
    expect(screen.getByText('Resumo do aprendizado')).toBeInTheDocument()
    expect(screen.getByText(/O que você aprendeu nesta sessão/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Fechar' })).toBeInTheDocument()
    setLabLanguage('en')
  })
})
