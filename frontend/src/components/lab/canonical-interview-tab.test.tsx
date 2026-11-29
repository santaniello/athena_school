import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  generateCanonicalChallenge,
  listCanonicalProblems,
  type CanonicalProblem,
} from '@/lib/exercise'
import { setLabLanguage } from '@/i18n'
import { CanonicalInterviewTab } from './canonical-interview-tab'

vi.mock('@/lib/exercise', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/exercise')>()
  return {
    ...original,
    listCanonicalProblems: vi.fn(),
    generateCanonicalChallenge: vi.fn(),
  }
})

function problem(id: string, name: string, history = false): CanonicalProblem {
  return {
    id,
    name,
    summary: `${name} summary`,
    level: 'BEGINNER',
    attempts: history ? 1 : 0,
    hasHistory: history,
    difficulties: [
      { difficulty: 'BEGINNER', generated: false, challengeId: '', status: '' },
      { difficulty: 'INTERMEDIATE', generated: false, challengeId: '', status: '' },
      { difficulty: 'ADVANCED', generated: false, challengeId: '', status: '' },
    ],
  }
}

function renderTab(overrides: Partial<Parameters<typeof CanonicalInterviewTab>[0]> = {}) {
  const props = {
    onReady: vi.fn(),
    onHistory: vi.fn(),
    onGeneratedAfterClose: vi.fn(),
    ...overrides,
  }
  render(<CanonicalInterviewTab {...props} />)
  return props
}

describe('CanonicalInterviewTab', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists the problems in the order the backend sends, with no generation', async () => {
    vi.mocked(listCanonicalProblems).mockResolvedValueOnce([
      problem('url-shortener', 'URL shortener'),
      problem('rate-limiter', 'Rate limiter'),
    ])

    renderTab()

    const rows = await screen.findAllByRole('listitem')
    expect(rows).toHaveLength(2)
    expect(rows[0]).toHaveTextContent('URL shortener')
    expect(rows[1]).toHaveTextContent('Rate limiter')
    expect(generateCanonicalChallenge).not.toHaveBeenCalled()
  })

  it('says it is loading until the list arrives', () => {
    vi.mocked(listCanonicalProblems).mockReturnValueOnce(new Promise(() => {}))

    renderTab()

    expect(screen.getByText('Loading interviews…')).toBeInTheDocument()
  })

  it('shows the failure and reads the list again on retry', async () => {
    vi.mocked(listCanonicalProblems)
      .mockRejectedValueOnce(new Error('boom'))
      .mockResolvedValueOnce([problem('url-shortener', 'URL shortener')])

    renderTab()
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load the interviews.')
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))

    expect(await screen.findByText('URL shortener')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('starts a problem: asks the difficulty, then hands the challenge to the screen and refreshes', async () => {
    vi.mocked(listCanonicalProblems)
      .mockResolvedValueOnce([problem('url-shortener', 'URL shortener')])
      .mockResolvedValueOnce([problem('url-shortener', 'URL shortener', true)])
    vi.mocked(generateCanonicalChallenge).mockResolvedValueOnce({
      id: 'c1',
      kind: 'INTERVIEW',
      title: 'URL shortener',
      topic: 'url shortener',
      difficulty: 'BEGINNER',
      timeLimitMinutes: 30,
    })
    const { onReady } = renderTab({ experienceLevel: 'beginner' })

    await userEvent.click(await screen.findByRole('button', { name: 'Start' }))
    await userEvent.click(screen.getByRole('button', { name: 'Start' }))

    await waitFor(() =>
      expect(onReady).toHaveBeenCalledWith({
        id: 'c1',
        title: 'URL shortener',
        difficulty: 'BEGINNER',
        timeLimitMinutes: 30,
      }),
    )
    expect(generateCanonicalChallenge).toHaveBeenCalledWith('url-shortener', 'BEGINNER')
    await waitFor(() => expect(listCanonicalProblems).toHaveBeenCalledTimes(2))
    expect(await screen.findByRole('button', { name: 'History' })).toBeInTheDocument()
  })

  it('opens the history of a problem', async () => {
    const withHistory = problem('url-shortener', 'URL shortener', true)
    vi.mocked(listCanonicalProblems).mockResolvedValueOnce([withHistory])
    const { onHistory } = renderTab()

    await userEvent.click(await screen.findByRole('button', { name: 'History' }))

    expect(onHistory).toHaveBeenCalledWith(withHistory)
  })

  it('counts the interviews, the completed ones and the ones in progress', async () => {
    const done = problem('url-shortener', 'URL shortener')
    done.difficulties[0] = {
      difficulty: 'BEGINNER',
      generated: true,
      challengeId: 'c1',
      status: 'COMPLETED',
    }
    const running = problem('rate-limiter', 'Rate limiter')
    running.difficulties[1] = {
      difficulty: 'INTERMEDIATE',
      generated: true,
      challengeId: 'c2',
      status: 'IN_PROGRESS',
    }
    vi.mocked(listCanonicalProblems).mockResolvedValueOnce([
      done,
      running,
      problem('news-feed', 'News feed'),
    ])

    renderTab()

    expect(await screen.findByText('3 interviews')).toBeInTheDocument()
    expect(screen.getByText('1 completed')).toBeInTheDocument()
    expect(screen.getByText('1 in progress')).toBeInTheDocument()
  })

  it('searches by name or description, and says so when nothing matches', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems).mockResolvedValueOnce([
      problem('url-shortener', 'URL shortener'),
      problem('rate-limiter', 'Rate limiter'),
    ])
    renderTab()
    await screen.findByText('URL shortener')

    await user.type(screen.getByRole('searchbox', { name: 'Search interviews' }), ' RATE ')
    expect(screen.queryByText('URL shortener')).not.toBeInTheDocument()
    expect(screen.getByText('Rate limiter')).toBeInTheDocument()

    await user.type(screen.getByRole('searchbox', { name: 'Search interviews' }), 'zzz')
    expect(screen.getByText('No challenges match your filters.')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Clear filters' }))
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
  })

  it('filters by the status of any of the generated difficulties', async () => {
    const user = userEvent.setup()
    const done = problem('url-shortener', 'URL shortener')
    done.difficulties[0] = {
      difficulty: 'BEGINNER',
      generated: true,
      challengeId: 'c1',
      status: 'COMPLETED',
    }
    vi.mocked(listCanonicalProblems).mockResolvedValueOnce([
      done,
      problem('rate-limiter', 'Rate limiter'),
    ])
    renderTab()
    await screen.findByText('URL shortener')

    await user.click(screen.getByRole('combobox', { name: 'Status' }))
    await user.click(await screen.findByRole('option', { name: 'Completed' }))

    expect(screen.getByText('URL shortener')).toBeInTheDocument()
    expect(screen.queryByText('Rate limiter')).not.toBeInTheDocument()
  })

  it('counts a problem once, as in progress when any difficulty is', async () => {
    const both = problem('url-shortener', 'URL shortener')
    both.difficulties[0] = {
      difficulty: 'BEGINNER',
      generated: true,
      challengeId: 'c1',
      status: 'COMPLETED',
    }
    both.difficulties[2] = {
      difficulty: 'ADVANCED',
      generated: true,
      challengeId: 'c2',
      status: 'IN_PROGRESS',
    }
    vi.mocked(listCanonicalProblems).mockResolvedValueOnce([both])

    renderTab()

    expect(await screen.findByText('1 in progress')).toBeInTheDocument()
    expect(screen.getByText('0 completed')).toBeInTheDocument()
  })

  it('treats a difficulty that was never generated as not started', async () => {
    const user = userEvent.setup()
    const started = problem('url-shortener', 'URL shortener')
    started.difficulties = started.difficulties.map((state, index) => ({
      ...state,
      generated: true,
      challengeId: `c${index}`,
      status: 'COMPLETED',
    }))
    vi.mocked(listCanonicalProblems).mockResolvedValueOnce([
      started,
      problem('rate-limiter', 'Rate limiter'),
    ])
    renderTab()
    await screen.findByText('URL shortener')

    await user.click(screen.getByRole('combobox', { name: 'Status' }))
    await user.click(await screen.findByRole('option', { name: 'Not started' }))

    expect(screen.getByText('Rate limiter')).toBeInTheDocument()
    expect(screen.queryByText('URL shortener')).not.toBeInTheDocument()
  })

  it('reads the list again when the assistant language changes', async () => {
    vi.mocked(listCanonicalProblems)
      .mockResolvedValueOnce([problem('url-shortener', 'URL shortener')])
      .mockResolvedValueOnce([problem('url-shortener', 'Encurtador de URL')])
      .mockResolvedValue([problem('url-shortener', 'URL shortener')])
    renderTab()
    await screen.findByText('URL shortener')

    try {
      act(() => setLabLanguage('pt'))
      expect(await screen.findByText('Encurtador de URL')).toBeInTheDocument()
      expect(listCanonicalProblems).toHaveBeenCalledTimes(2)
    } finally {
      act(() => setLabLanguage('en'))
    }
  })

  it('reads the list again when the screen bumps the refresh token', async () => {
    vi.mocked(listCanonicalProblems)
      .mockResolvedValueOnce([problem('url-shortener', 'URL shortener')])
      .mockResolvedValueOnce([problem('url-shortener', 'URL shortener, generated')])
    const props = { onReady: vi.fn(), onHistory: vi.fn(), onGeneratedAfterClose: vi.fn() }
    const { rerender } = render(<CanonicalInterviewTab {...props} refreshToken={0} />)
    await screen.findByText('URL shortener')

    rerender(<CanonicalInterviewTab {...props} refreshToken={1} />)

    expect(await screen.findByText('URL shortener, generated')).toBeInTheDocument()
  })
})
