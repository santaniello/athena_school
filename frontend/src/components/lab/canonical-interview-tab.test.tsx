import { useState } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  canonicalProblemDeletionImpact,
  deleteCanonicalProblem,
  exportCanonicalProblems,
  importCanonicalProblems,
  generateCanonicalChallenge,
  listCanonicalProblems,
  registerCanonicalProblem,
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
    registerCanonicalProblem: vi.fn(),
    canonicalProblemDeletionImpact: vi.fn(),
    deleteCanonicalProblem: vi.fn(),
    exportCanonicalProblems: vi.fn(),
    importCanonicalProblems: vi.fn(),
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

// Stands in for the screen, which owns the refresh token the tab bumps when a
// problem is registered or deleted.
function Screen(props: Omit<Parameters<typeof CanonicalInterviewTab>[0], 'onProblemsChanged'>) {
  const [token, setToken] = useState(0)
  return (
    <CanonicalInterviewTab
      {...props}
      refreshToken={token}
      onProblemsChanged={() => setToken((current) => current + 1)}
    />
  )
}

function renderTab(overrides: Partial<Parameters<typeof CanonicalInterviewTab>[0]> = {}) {
  const props = {
    onReady: vi.fn(),
    onHistory: vi.fn(),
    onGeneratedAfterClose: vi.fn(),
    ...overrides,
  }
  render(<Screen {...props} />)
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
    const { rerender } = render(
      <CanonicalInterviewTab {...props} onProblemsChanged={vi.fn()} refreshToken={0} />,
    )
    await screen.findByText('URL shortener')

    rerender(<CanonicalInterviewTab {...props} onProblemsChanged={vi.fn()} refreshToken={1} />)

    expect(await screen.findByText('URL shortener, generated')).toBeInTheDocument()
  })

  it('invites the user to register the first problem when none exists', async () => {
    vi.mocked(listCanonicalProblems).mockResolvedValueOnce([])

    renderTab()

    expect(await screen.findByText('No interviews yet')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Register your first problem' })).toBeInTheDocument()
    expect(screen.queryByText('No challenges match your filters.')).not.toBeInTheDocument()
    expect(screen.getByText('0 interviews')).toBeInTheDocument()
  })

  it('opens the registration form from the empty state and from New problem', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems).mockResolvedValue([])
    renderTab()

    await user.click(await screen.findByRole('button', { name: 'Register your first problem' }))
    expect(screen.getByRole('dialog', { name: 'New problem' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'New problem' }))
    expect(screen.getByRole('dialog', { name: 'New problem' })).toBeInTheDocument()
  })

  it('shows New problem while the list is loading or failed to load', async () => {
    vi.mocked(listCanonicalProblems).mockReturnValueOnce(new Promise(() => {}))

    renderTab()

    expect(screen.getByRole('button', { name: 'New problem' })).toBeInTheDocument()
  })

  it('closes the form and reads the list again once a problem is registered', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems)
      .mockResolvedValueOnce([])
      .mockResolvedValueOnce([problem('p1', 'URL shortener')])
    vi.mocked(registerCanonicalProblem).mockResolvedValueOnce('p1')
    renderTab()
    await user.click(await screen.findByRole('button', { name: 'New problem' }))
    for (const [label, value] of [
      ['Name (English)', 'URL shortener'],
      ['Name (Portuguese)', 'Encurtador'],
      ['Summary (English)', 's'],
      ['Summary (Portuguese)', 's'],
      ['Core 1', 'a'],
      ['Core 2', 'b'],
      ['Scale: beginner', 'x'],
      ['Scale: intermediate', 'y'],
      ['Scale: advanced', 'z'],
    ]) {
      await user.type(screen.getByLabelText(label), value)
    }

    await user.click(screen.getByRole('button', { name: 'Register' }))

    expect(await screen.findByText('URL shortener')).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(listCanonicalProblems).toHaveBeenCalledTimes(2)
  })

  it('deletes a problem after the confirmation, which states its cost, and reads the list again', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems)
      .mockResolvedValueOnce([problem('p1', 'URL shortener'), problem('p2', 'Rate limiter')])
      .mockResolvedValueOnce([problem('p2', 'Rate limiter')])
    vi.mocked(canonicalProblemDeletionImpact).mockResolvedValueOnce({ challenges: 2, attempts: 4 })
    vi.mocked(deleteCanonicalProblem).mockResolvedValueOnce()
    renderTab()

    await user.click(await screen.findByRole('button', { name: 'Delete URL shortener' }))
    expect(await screen.findByText(/2 challenges, 4 attempts/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Delete' }))

    await waitFor(() => expect(screen.queryByText('URL shortener')).not.toBeInTheDocument())
    expect(deleteCanonicalProblem).toHaveBeenCalledWith('p1')
    expect(canonicalProblemDeletionImpact).toHaveBeenCalledWith('p1')
    expect(screen.getByText('Rate limiter')).toBeInTheDocument()
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })

  it('keeps the problem when the deletion is cancelled', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems).mockResolvedValue([problem('p1', 'URL shortener')])
    vi.mocked(canonicalProblemDeletionImpact).mockResolvedValueOnce({ challenges: 0, attempts: 0 })
    renderTab()
    await user.click(await screen.findByRole('button', { name: 'Delete URL shortener' }))
    await screen.findByText(/0 challenges/)

    await user.click(screen.getByRole('button', { name: 'Cancel' }))

    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(deleteCanonicalProblem).not.toHaveBeenCalled()
    expect(screen.getByText('URL shortener')).toBeInTheDocument()
  })

  it('keeps the confirmation of another problem open when an earlier deletion finishes late', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems).mockResolvedValue([
      problem('p1', 'URL shortener'),
      problem('p2', 'Rate limiter'),
    ])
    vi.mocked(canonicalProblemDeletionImpact).mockResolvedValue({ challenges: 1, attempts: 1 })
    let finish: () => void = () => {}
    vi.mocked(deleteCanonicalProblem).mockReturnValueOnce(
      new Promise<void>((resolve) => {
        finish = resolve
      }),
    )
    renderTab()
    await user.click(await screen.findByRole('button', { name: 'Delete URL shortener' }))
    await screen.findByText(/1 challenge, 1 attempt/)
    await user.click(screen.getByRole('button', { name: 'Delete' }))
    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    await user.click(await screen.findByRole('button', { name: 'Delete Rate limiter' }))
    await screen.findByText(/Delete "?Rate limiter/)

    await act(async () => finish())

    expect(screen.getByRole('alertdialog')).toBeInTheDocument()
    expect(screen.getByText(/Delete "?Rate limiter/)).toBeInTheDocument()
  })

  it('keeps the form of a new registration open when an earlier one finishes late', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems).mockResolvedValue([])
    let finish: (id: string) => void = () => {}
    vi.mocked(registerCanonicalProblem).mockReturnValueOnce(
      new Promise<string>((resolve) => {
        finish = resolve
      }),
    )
    renderTab()
    await user.click(await screen.findByRole('button', { name: 'New problem' }))
    for (const [label, value] of [
      ['Name (English)', 'A'],
      ['Name (Portuguese)', 'A'],
      ['Summary (English)', 's'],
      ['Summary (Portuguese)', 's'],
      ['Core 1', 'a'],
      ['Core 2', 'b'],
      ['Scale: beginner', 'x'],
      ['Scale: intermediate', 'y'],
      ['Scale: advanced', 'z'],
    ]) {
      await user.type(screen.getByLabelText(label), value)
    }
    await user.click(screen.getByRole('button', { name: 'Register' }))
    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    await user.click(screen.getAllByRole('button', { name: 'New problem' })[0])

    await act(async () => finish('p1'))

    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  describe('export and import', () => {
    it('reads the list again when an import fails, as problems may already be stored', async () => {
      vi.mocked(listCanonicalProblems).mockResolvedValue([])
      vi.mocked(importCanonicalProblems).mockRejectedValueOnce(new Error('disk full'))
      renderTab()

      await userEvent.click(await screen.findByRole('button', { name: 'Import' }))

      expect(await screen.findByRole('alert')).toBeInTheDocument()
      await waitFor(() => expect(listCanonicalProblems).toHaveBeenCalledTimes(2))
    })

    it('exports the problems and says where the file went', async () => {
      vi.mocked(listCanonicalProblems).mockResolvedValue([problem('p1', 'URL shortener')])
      vi.mocked(exportCanonicalProblems).mockResolvedValueOnce('/home/me/athena-problems.json')
      renderTab()

      await userEvent.click(await screen.findByRole('button', { name: 'Export' }))

      expect(await screen.findByRole('status')).toHaveTextContent(
        'Exported to /home/me/athena-problems.json',
      )
    })

    it('says nothing when the export dialog is cancelled', async () => {
      vi.mocked(listCanonicalProblems).mockResolvedValue([problem('p1', 'URL shortener')])
      vi.mocked(exportCanonicalProblems).mockResolvedValueOnce('')
      renderTab()

      await userEvent.click(await screen.findByRole('button', { name: 'Export' }))

      await waitFor(() => expect(exportCanonicalProblems).toHaveBeenCalled())
      expect(screen.queryByRole('status')).not.toBeInTheDocument()
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    it('has nothing to export while no problem is registered', async () => {
      vi.mocked(listCanonicalProblems).mockResolvedValue([])
      renderTab()

      expect(await screen.findByRole('button', { name: 'Export' })).toBeDisabled()
    })

    it('shows the export failure', async () => {
      vi.mocked(listCanonicalProblems).mockResolvedValue([problem('p1', 'URL shortener')])
      vi.mocked(exportCanonicalProblems).mockRejectedValueOnce(new Error('disk'))
      renderTab()

      await userEvent.click(await screen.findByRole('button', { name: 'Export' }))

      expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong')
    })

    it('imports a file, reports each problem and reads the list again', async () => {
      vi.mocked(listCanonicalProblems)
        .mockResolvedValueOnce([])
        .mockResolvedValue([problem('p1', 'Fresh')])
      vi.mocked(importCanonicalProblems).mockResolvedValueOnce({
        cancelled: false,
        imported: 1,
        skipped: 1,
        invalid: 1,
        items: [
          { name: 'Fresh', status: 'imported', reason: '' },
          { name: 'Taken', status: 'skipped', reason: '' },
          { name: 'Bad', status: 'invalid', reason: 'core needs 2 to 4 lines' },
        ],
      })
      renderTab()

      await userEvent.click(await screen.findByRole('button', { name: 'Import' }))

      const dialog = await screen.findByRole('dialog')
      expect(dialog).toHaveTextContent('1 imported, 1 skipped, 1 invalid')
      expect(dialog).toHaveTextContent('Fresh')
      expect(dialog).toHaveTextContent('Taken')
      expect(dialog).toHaveTextContent('Already registered')
      expect(dialog).toHaveTextContent('Bad')
      expect(dialog).toHaveTextContent('core needs 2 to 4 lines')
      expect(generateCanonicalChallenge).not.toHaveBeenCalled()
      await waitFor(() => expect(listCanonicalProblems).toHaveBeenCalledTimes(2))

      await userEvent.click(screen.getByRole('button', { name: 'Close' }))
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    })

    it('does not reload the list when nothing was imported', async () => {
      vi.mocked(listCanonicalProblems).mockResolvedValue([])
      vi.mocked(importCanonicalProblems).mockResolvedValueOnce({
        cancelled: false,
        imported: 0,
        skipped: 1,
        invalid: 0,
        items: [{ name: 'Taken', status: 'skipped', reason: '' }],
      })
      renderTab()

      await userEvent.click(await screen.findByRole('button', { name: 'Import' }))

      await screen.findByRole('dialog')
      expect(listCanonicalProblems).toHaveBeenCalledTimes(1)
    })

    it('shows nothing when the import dialog is cancelled', async () => {
      vi.mocked(listCanonicalProblems).mockResolvedValue([])
      vi.mocked(importCanonicalProblems).mockResolvedValueOnce({
        cancelled: true,
        imported: 0,
        skipped: 0,
        invalid: 0,
        items: [],
      })
      renderTab()

      await userEvent.click(await screen.findByRole('button', { name: 'Import' }))

      await waitFor(() => expect(importCanonicalProblems).toHaveBeenCalled())
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    })

    it('explains a file that cannot be imported', async () => {
      vi.mocked(listCanonicalProblems).mockResolvedValue([])
      vi.mocked(importCanonicalProblems).mockRejectedValueOnce(
        new Error(JSON.stringify({ code: 'invalid_export_file' })),
      )
      renderTab()

      await userEvent.click(await screen.findByRole('button', { name: 'Import' }))

      expect(await screen.findByRole('alert')).toHaveTextContent(
        'This file is not a problem export.',
      )
    })
  })
})
