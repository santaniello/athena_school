import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  generateCanonicalChallenge,
  listCanonicalProblems,
  listChallengeCatalog,
  listChallengeTopics,
  type CanonicalProblem,
  type Catalog,
  type CatalogItem,
} from '@/lib/exercise'
import { getPassScore } from '@/lib/passScore'
import ArchitectureLabScreen from './ArchitectureLabScreen'

vi.mock('@/lib/passScore', () => ({ getPassScore: vi.fn() }))

// The real dialog is covered by its own tests; this stand-in only exposes
// what the screen hands it.
vi.mock('@/components/attempt-history-dialog', () => ({
  AttemptHistoryDialog: (props: {
    challenge: { id: string; title: string; canonical?: boolean } | null
    onClose: () => void
  }) =>
    props.challenge ? (
      <div role="dialog" aria-label="History dialog">
        <span>
          history of {props.challenge.id} {props.challenge.title}
          {props.challenge.canonical ? ' (canonical)' : ''}
        </span>
        <button onClick={props.onClose}>close history</button>
      </div>
    ) : null,
}))

const onStartExam = vi.fn()

vi.mock('@/lib/exercise', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/exercise')>()
  return {
    ...original,
    listCanonicalProblems: vi.fn(),
    listChallengeCatalog: vi.fn(),
    listChallengeTopics: vi.fn(),
    generateCanonicalChallenge: vi.fn(),
  }
})

// The real dialog is covered by its own tests; this stand-in only exposes
// what the screen hands it.
vi.mock('@/components/generate-challenge-dialog', () => ({
  GenerateChallengeDialog: (props: {
    open: boolean
    defaultDifficulty: string
    onClose: () => void
    onGenerated: (challenge: { id: string }) => void
    onGeneratedAfterClose: (challenge: { id: string }) => void
  }) =>
    props.open ? (
      <div role="dialog" aria-label="Generate dialog">
        <span>default {props.defaultDifficulty}</span>
        <button onClick={props.onClose}>close dialog</button>
        <button onClick={() => props.onGenerated({ id: 'c-new' })}>finish generation</button>
        <button onClick={() => props.onGeneratedAfterClose({ id: 'c-late' })}>
          finish late generation
        </button>
      </div>
    ) : null,
}))

function item(id: string, overrides: Partial<CatalogItem> = {}): CatalogItem {
  return {
    id,
    kind: 'INTERVIEW',
    title: `Challenge ${id}`,
    topic: 'caching',
    difficulty: 'INTERMEDIATE',
    timeLimitMinutes: 45,
    status: 'NOT_STARTED',
    attempts: 0,
    bestDiagramScore: 0,
    ...overrides,
  }
}

function canonicalProblem(id: string, name: string): CanonicalProblem {
  return {
    id,
    name,
    summary: `${name} summary`,
    level: 'BEGINNER',
    attempts: 0,
    hasHistory: false,
    difficulties: [
      { difficulty: 'BEGINNER', generated: false, challengeId: '', status: '' },
      { difficulty: 'INTERMEDIATE', generated: false, challengeId: '', status: '' },
      { difficulty: 'ADVANCED', generated: false, challengeId: '', status: '' },
    ],
  }
}

function catalog(items: CatalogItem[], counts: Partial<Catalog> = {}): Catalog {
  return { total: items.length, completed: 0, inProgress: 0, items, ...counts }
}

// The screen opens on the Interview tab; the catalog of practice challenges is
// behind the Practice tab.
function renderPractice(experienceLevel = 'intermediate') {
  render(
    <ArchitectureLabScreen
      kind="PRACTICE"
      experienceLevel={experienceLevel}
      onStartExam={onStartExam}
    />,
  )
  return Promise.resolve()
}

describe('ArchitectureLabScreen', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.mocked(listCanonicalProblems).mockResolvedValue([])
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([]))
    vi.mocked(listChallengeTopics).mockResolvedValue(['caching', 'queues'])
    vi.mocked(getPassScore).mockResolvedValue(70)
  })

  it('shows the counts and one row per challenge', async () => {
    vi.mocked(listChallengeCatalog).mockResolvedValue(
      catalog(
        [item('c1'), item('c2', { status: 'COMPLETED', attempts: 1, bestDiagramScore: 90 })],
        {
          total: 12,
          completed: 3,
          inProgress: 2,
        },
      ),
    )

    await renderPractice()

    expect(await screen.findByText('12 challenges')).toBeInTheDocument()
    expect(screen.getByText('3 completed')).toBeInTheDocument()
    expect(screen.getByText('2 in progress')).toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
    expect(screen.getByText('Challenge c1')).toBeInTheDocument()
  })

  it('uses the singular for a single challenge', async () => {
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))

    await renderPractice()

    expect(await screen.findByText('1 challenge')).toBeInTheDocument()
  })

  it('shows a loading message until the first catalog arrives', async () => {
    vi.mocked(listChallengeCatalog).mockReturnValue(new Promise(() => {}))

    await renderPractice()

    expect(screen.getByText('Loading challenges…')).toBeInTheDocument()
  })

  it('searches by the typed text', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    await renderPractice()
    await screen.findByText('Challenge c1')

    await user.type(screen.getByRole('searchbox', { name: 'Search challenges' }), 'cache')

    await waitFor(() =>
      expect(listChallengeCatalog).toHaveBeenLastCalledWith(
        expect.objectContaining({ query: 'cache' }),
      ),
    )
  })

  it('filters by status, difficulty and topic together, and offers the topics present', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    await renderPractice()
    await screen.findByText('Challenge c1')

    await user.click(screen.getByRole('combobox', { name: 'Status' }))
    await user.click(await screen.findByRole('option', { name: 'Completed' }))
    await user.click(screen.getByRole('combobox', { name: 'Difficulty' }))
    await user.click(await screen.findByRole('option', { name: 'Advanced' }))
    await user.click(screen.getByRole('combobox', { name: 'Topic' }))
    expect(await screen.findByRole('option', { name: 'queues' })).toBeInTheDocument()
    await user.click(screen.getByRole('option', { name: 'caching' }))

    await waitFor(() =>
      expect(listChallengeCatalog).toHaveBeenLastCalledWith({
        query: '',
        status: 'COMPLETED',
        difficulty: 'ADVANCED',
        topic: 'caching',
        kind: 'PRACTICE',
      }),
    )
  })

  it('goes back to every status when "All" is chosen again', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    await renderPractice()
    await screen.findByText('Challenge c1')
    await user.click(screen.getByRole('combobox', { name: 'Status' }))
    await user.click(await screen.findByRole('option', { name: 'Completed' }))

    await user.click(screen.getByRole('combobox', { name: 'Status' }))
    await user.click(await screen.findByRole('option', { name: 'All statuses' }))

    await waitFor(() =>
      expect(listChallengeCatalog).toHaveBeenLastCalledWith(
        expect.objectContaining({ status: '' }),
      ),
    )
  })

  it('explains how to create a challenge when the catalog is empty, and offers to generate one', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([]))
    await renderPractice('beginner')

    expect(await screen.findByText('No challenges yet')).toBeInTheDocument()
    expect(screen.getByText(/generate one from a study session/i)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Generate your first challenge' }))

    expect(screen.getByRole('dialog', { name: 'Generate dialog' })).toBeInTheDocument()
    expect(screen.getByText('default BEGINNER')).toBeInTheDocument()
  })

  it('says nothing matches the filters, and clears them on request', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockImplementation(async (filter) =>
      filter.query ? catalog([], { total: 4 }) : catalog([item('c1')], { total: 4 }),
    )
    await renderPractice()
    await screen.findByText('Challenge c1')
    await user.type(screen.getByRole('searchbox', { name: 'Search challenges' }), 'zzz')

    expect(await screen.findByText('No challenges match your filters.')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Clear filters' }))

    expect(await screen.findByText('Challenge c1')).toBeInTheDocument()
    expect(screen.getByRole('searchbox', { name: 'Search challenges' })).toHaveValue('')
  })

  it('shows a retry when the catalog cannot be loaded', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog)
      .mockRejectedValueOnce(new Error('boom'))
      .mockResolvedValueOnce(catalog([item('c1')]))
    await renderPractice()

    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load the challenges.')
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    expect(await screen.findByText('Challenge c1')).toBeInTheDocument()
  })

  it('opens the generation dialog from the header, preselecting the difficulty of the profile', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    await renderPractice('advanced')
    await screen.findByText('Challenge c1')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Generate practice' }))

    expect(screen.getByText('default ADVANCED')).toBeInTheDocument()
  })

  it('closes the dialog without reloading when it is dismissed', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    await renderPractice()
    await screen.findByText('Challenge c1')
    await user.click(screen.getByRole('button', { name: 'Generate practice' }))

    await user.click(screen.getByRole('button', { name: 'close dialog' }))

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(listChallengeCatalog).toHaveBeenCalledTimes(1)
  })

  it('after a generation, closes the dialog, clears the filters, reloads and highlights the new challenge', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockImplementation(async (filter) =>
      filter.query ? catalog([item('c1')]) : catalog([item('c1'), item('c-new')]),
    )
    await renderPractice()
    await screen.findByText('Challenge c1')
    await user.type(screen.getByRole('searchbox', { name: 'Search challenges' }), 'x')
    await screen.findByText('Challenge c1')
    await user.click(screen.getByRole('button', { name: 'Generate practice' }))

    await user.click(screen.getByRole('button', { name: 'finish generation' }))

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(await screen.findByText('Challenge c-new')).toBeInTheDocument()
    expect(screen.getByRole('searchbox', { name: 'Search challenges' })).toHaveValue('')
    const rows = screen.getAllByRole('listitem')
    expect(rows.find((row) => row.getAttribute('aria-current') === 'true')).toHaveTextContent(
      'Challenge c-new',
    )
    expect(listChallengeTopics).toHaveBeenCalledTimes(2)
  })

  it('keeps the topic filter usable when the topics cannot be loaded', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeTopics).mockRejectedValue(new Error('boom'))
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))

    await renderPractice()

    expect(await screen.findByText('Challenge c1')).toBeInTheDocument()
    await user.click(screen.getByRole('combobox', { name: 'Topic' }))
    expect(await screen.findAllByRole('option')).toHaveLength(1)
    expect(screen.getByRole('option', { name: 'All topics' })).toBeInTheDocument()
  })

  it('starts with every filter on "All"', async () => {
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))

    await renderPractice()
    await screen.findByText('Challenge c1')

    expect(screen.getByRole('combobox', { name: 'Status' })).toHaveTextContent('All statuses')
    expect(screen.getByRole('combobox', { name: 'Difficulty' })).toHaveTextContent(
      'All difficulties',
    )
    expect(screen.getByRole('combobox', { name: 'Topic' })).toHaveTextContent('All topics')
  })

  it('reloads after a generation even when no filter was set', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    await renderPractice()
    await screen.findByText('Challenge c1')
    await user.click(screen.getByRole('button', { name: 'Generate practice' }))

    await user.click(screen.getByRole('button', { name: 'finish generation' }))

    await waitFor(() => expect(listChallengeCatalog).toHaveBeenCalledTimes(2))
  })

  it('keeps showing the rows while a reload is in flight', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog)
      .mockResolvedValueOnce(catalog([item('c1')]))
      .mockReturnValueOnce(new Promise(() => {}))
    await renderPractice()
    await screen.findByText('Challenge c1')
    await user.click(screen.getByRole('button', { name: 'Generate practice' }))

    await user.click(screen.getByRole('button', { name: 'finish generation' }))

    expect(screen.getByText('Challenge c1')).toBeInTheDocument()
    expect(screen.queryByText('Loading challenges…')).not.toBeInTheDocument()
  })

  it('reloads for a generation that finished after its dialog closed, leaving the screen alone', async () => {
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    const user = userEvent.setup()
    await renderPractice()
    await screen.findByText('Challenge c1')
    await user.type(screen.getByRole('searchbox', { name: 'Search challenges' }), 'cache')
    await user.click(screen.getByRole('button', { name: 'Generate practice' }))
    const callsBefore = vi.mocked(listChallengeCatalog).mock.calls.length
    const topicCallsBefore = vi.mocked(listChallengeTopics).mock.calls.length

    await user.click(screen.getByRole('button', { name: 'finish late generation' }))

    await waitFor(() =>
      expect(vi.mocked(listChallengeCatalog).mock.calls.length).toBeGreaterThan(callsBefore),
    )
    expect(vi.mocked(listChallengeTopics).mock.calls.length).toBeGreaterThan(topicCallsBefore)
    expect(screen.getByRole('dialog', { name: 'Generate dialog' })).toBeInTheDocument()
    expect(screen.getByRole('searchbox', { name: 'Search challenges' })).toHaveValue('cache')
  })

  it('opens the rules for the row Start was clicked on, and hands the exam over only when confirmed', async () => {
    const user = userEvent.setup()
    onStartExam.mockClear()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    await renderPractice()
    await screen.findByText('Challenge c1')

    await user.click(screen.getByRole('button', { name: 'Start' }))
    expect(await screen.findByRole('dialog')).toHaveTextContent('Challenge c1')
    expect(onStartExam).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Start exam' }))

    expect(onStartExam).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: 'c1', title: 'Challenge c1', timeLimitMinutes: 45 }),
    )
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('creates nothing when the rules are cancelled', async () => {
    const user = userEvent.setup()
    onStartExam.mockClear()
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1')]))
    await renderPractice()
    await screen.findByText('Challenge c1')
    await user.click(screen.getByRole('button', { name: 'Start' }))

    await user.click(await screen.findByRole('button', { name: 'Cancel' }))

    expect(onStartExam).not.toHaveBeenCalled()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('opens the history of a challenge with attempts and closes it again', async () => {
    const user = userEvent.setup()
    vi.mocked(listChallengeCatalog).mockResolvedValue(
      catalog([item('c1', { attempts: 2, status: 'COMPLETED', bestDiagramScore: 90 })]),
    )
    await renderPractice()
    await screen.findByText('Challenge c1')

    await user.click(screen.getByRole('button', { name: 'History' }))
    expect(await screen.findByRole('dialog')).toHaveTextContent('history of c1 Challenge c1')
    await user.click(screen.getByRole('button', { name: 'close history' }))

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('shows the canonical problems and no practice catalog for the Interview kind', async () => {
    vi.mocked(listCanonicalProblems).mockResolvedValue([
      canonicalProblem('url-shortener', 'URL shortener'),
    ])

    render(
      <ArchitectureLabScreen
        kind="INTERVIEW"
        experienceLevel="intermediate"
        onStartExam={onStartExam}
      />,
    )

    expect(await screen.findByText('URL shortener')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Generate practice' })).not.toBeInTheDocument()
  })

  it('asks the catalog for practice challenges only', async () => {
    vi.mocked(listChallengeCatalog).mockResolvedValue(catalog([item('c1', { kind: 'PRACTICE' })]))

    await renderPractice()
    await screen.findByText('Challenge c1')

    expect(listChallengeCatalog).toHaveBeenCalledWith(expect.objectContaining({ kind: 'PRACTICE' }))
  })

  it('opens the history of a canonical problem', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems).mockResolvedValue([
      { ...canonicalProblem('url-shortener', 'URL shortener'), attempts: 1, hasHistory: true },
    ])
    render(
      <ArchitectureLabScreen
        kind="INTERVIEW"
        experienceLevel="intermediate"
        onStartExam={onStartExam}
      />,
    )

    await user.click(await screen.findByRole('button', { name: 'History' }))

    expect(await screen.findByRole('dialog')).toHaveTextContent(
      'history of url-shortener URL shortener (canonical)',
    )
  })

  it('starts a canonical problem: the exam rules open once the challenge is ready, and confirming hands the exam over', async () => {
    const user = userEvent.setup()
    onStartExam.mockClear()
    vi.mocked(listCanonicalProblems).mockResolvedValue([
      canonicalProblem('url-shortener', 'URL shortener'),
    ])
    vi.mocked(generateCanonicalChallenge).mockResolvedValue({
      id: 'c9',
      kind: 'INTERVIEW',
      title: 'URL shortener',
      topic: 'url shortener',
      difficulty: 'INTERMEDIATE',
      timeLimitMinutes: 45,
    })
    render(
      <ArchitectureLabScreen
        kind="INTERVIEW"
        experienceLevel="intermediate"
        onStartExam={onStartExam}
      />,
    )

    await user.click(await screen.findByRole('button', { name: 'Start' }))
    await user.click(screen.getByRole('button', { name: 'Start' }))
    await user.click(await screen.findByRole('button', { name: 'Start exam' }))

    expect(generateCanonicalChallenge).toHaveBeenCalledWith('url-shortener', 'INTERMEDIATE')
    expect(onStartExam).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: 'c9', title: 'URL shortener', timeLimitMinutes: 45 }),
    )
  })

  it('creates nothing more when the rules of a canonical interview are cancelled', async () => {
    const user = userEvent.setup()
    onStartExam.mockClear()
    vi.mocked(listCanonicalProblems).mockResolvedValue([
      canonicalProblem('url-shortener', 'URL shortener'),
    ])
    vi.mocked(generateCanonicalChallenge).mockResolvedValue({
      id: 'c9',
      kind: 'INTERVIEW',
      title: 'URL shortener',
      topic: 'url shortener',
      difficulty: 'INTERMEDIATE',
      timeLimitMinutes: 45,
    })
    render(
      <ArchitectureLabScreen
        kind="INTERVIEW"
        experienceLevel="intermediate"
        onStartExam={onStartExam}
      />,
    )
    await user.click(await screen.findByRole('button', { name: 'Start' }))
    await user.click(screen.getByRole('button', { name: 'Start' }))

    await user.click(await screen.findByRole('button', { name: 'Cancel' }))

    expect(onStartExam).not.toHaveBeenCalled()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('refreshes the Interview list for a generation that finished after the view was left and opened again', async () => {
    const user = userEvent.setup()
    vi.mocked(listCanonicalProblems).mockResolvedValue([
      canonicalProblem('url-shortener', 'URL shortener'),
    ])
    let finish: (
      challenge: Awaited<ReturnType<typeof generateCanonicalChallenge>>,
    ) => void = () => {}
    vi.mocked(generateCanonicalChallenge).mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve
      }),
    )
    const view = (kind: 'INTERVIEW' | 'PRACTICE') => (
      <ArchitectureLabScreen kind={kind} experienceLevel="intermediate" onStartExam={onStartExam} />
    )
    const { rerender } = render(view('INTERVIEW'))
    await user.click(await screen.findByRole('button', { name: 'Start' }))
    await user.click(screen.getByRole('button', { name: 'Start' }))

    // The user leaves for Practice mid-generation and comes back
    rerender(view('PRACTICE'))
    rerender(view('INTERVIEW'))
    await screen.findByText('URL shortener')
    await waitFor(() => expect(listCanonicalProblems).toHaveBeenCalledTimes(2))

    finish({
      id: 'c9',
      kind: 'INTERVIEW',
      title: 'URL shortener',
      topic: 'url shortener',
      difficulty: 'INTERMEDIATE',
      timeLimitMinutes: 45,
    })

    // The list on screen is read again, and no exam rules pop up
    await waitFor(() => expect(listCanonicalProblems).toHaveBeenCalledTimes(3))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })
})
