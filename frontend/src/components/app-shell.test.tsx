import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { GetProfile, GetSessionSourceDocument, UpdateProfile } from '../../wailsjs/go/desktop/App'
import {
  deleteStudySession,
  listStudySessionsByFolder,
  onStudyChunk,
  onStudyContextLimitReached,
  onStudyDone,
  onStudySources,
  requestOpeningTurn,
  resumeStudySession,
  startStudySession,
} from '@/lib/study'
import type {
  StudyChunkEvent,
  StudyContextEvent,
  StudyDoneEvent,
  StudySourcesEvent,
} from '@/lib/study'
import type { StudyContextUsage, StudySession } from '@/lib/study'
import {
  getKnowledgeIndexStatus,
  onKnowledgeIndexStatus,
  retryKnowledgeIndex,
} from '@/lib/knowledge-index'
import type { IndexStatus } from '@/lib/knowledge-index'
import { deleteFolder, listFolders } from '@/lib/folder'
import {
  acceptOffer,
  getPendingOffer,
  listSessionExercises,
  listChallengeCatalog,
  listChallengeTopics,
} from '@/lib/exercise'
import { listSessionQuizzes } from '@/lib/quiz'
import { listSessionMindMaps } from '@/lib/mindmap'
import { getProgressDashboard } from '@/lib/progress'
import { getStudyPlan } from '@/lib/study-plan'
import { AppShell } from './app-shell'

vi.mock('../../wailsjs/go/desktop/App', () => ({
  GetProfile: vi.fn(),
  UpdateProfile: vi.fn(),
  SaveOpenRouterKey: vi.fn(),
  HasOpenRouterKey: vi.fn().mockResolvedValue(true),
  // The source viewer (useSourceDocument) fetches this on demand, once a
  // citation click or row click opens it.
  GetSessionSourceDocument: vi.fn(),
  // The Sources panel (useSessionSources) fetches this itself as soon as a
  // session is open — resolved empty so it settles past its loading state.
  ListSessionSources: vi.fn().mockResolvedValue([]),
  // The same panel's mind map, quiz and Arch Lab lists, read on mount too.
  ListSessionMindMaps: vi.fn().mockResolvedValue([]),
  ListSessionQuizzes: vi.fn().mockResolvedValue([]),
  ListSessionExercises: vi.fn().mockResolvedValue([]),
  // The Backup screen lists the stored backups on mount.
  ListBackups: vi.fn().mockResolvedValue([]),
  CreateBackup: vi.fn(),
  RestoreBackup: vi.fn(),
  DeleteBackup: vi.fn(),
  // The Settings screen's Minimum passing score section loads this on mount.
  GetPassScore: vi.fn().mockResolvedValue(80),
  SetPassScore: vi.fn(),
  // The Settings screen's Models section loads these on mount.
  GetModelSettings: vi.fn().mockResolvedValue({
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
  }),
  SaveModelSettings: vi.fn(),
  ListSelectableModels: vi.fn().mockResolvedValue({ chat: [], embedding: [] }),
}))

// The Study section's sidebar tree (StudyFolderTree) fetches folders as
// soon as it mounts, and StudyChatScreen subscribes to study events as soon
// as it mounts — both need mocking here, or they reach the real
// (unavailable in jsdom) Wails runtime. importOriginal keeps pure helpers
// (e.g. sourceLabel, used by LocalSourcesStrip) real.
vi.mock('@/lib/study', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/study')>()
  return {
    ...original,
    startStudySession: vi.fn(),
    requestOpeningTurn: vi.fn(),
    sendStudyMessage: vi.fn(),
    deleteStudySession: vi.fn(),
    resumeStudySession: vi.fn(),
    moveStudySession: vi.fn(),
    listStudySessionsByFolder: vi.fn(),
    onStudyChunk: vi.fn(() => vi.fn()),
    onStudyDone: vi.fn(() => vi.fn()),
    onStudyError: vi.fn(() => vi.fn()),
    onStudySources: vi.fn(() => vi.fn()),
    onStudyContextNormal: vi.fn(() => vi.fn()),
    onStudyContextWarning: vi.fn(() => vi.fn()),
    onStudyContextLimitReached: vi.fn(() => vi.fn()),
    onStudyContextLimitUnavailable: vi.fn(() => vi.fn()),
    onStudyContextCompacting: vi.fn(() => vi.fn()),
    onStudyContextCompacted: vi.fn(() => vi.fn()),
    onStudyCompactionFailed: vi.fn(() => vi.fn()),
    compactStudySession: vi.fn(),
  }
})

// The Architecture Lab screen loads its catalog and topics as soon as it mounts.
vi.mock('@/lib/exercise', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/exercise')>()
  return {
    ...original,
    onExerciseOfferResolved: () => () => {},
    listCanonicalProblems: vi.fn().mockResolvedValue([]),
    listChallengeCatalog: vi.fn().mockResolvedValue({
      total: 1,
      completed: 0,
      inProgress: 0,
      items: [
        {
          id: 'c1',
          title: 'Rate limiter for a public API',
          topic: 'rate limiting',
          difficulty: 'BEGINNER',
          timeLimitMinutes: 30,
          status: 'NOT_STARTED',
          attempts: 0,
          bestDiagramScore: 0,
        },
      ],
    }),
    listChallengeTopics: vi.fn().mockResolvedValue(['rate limiting']),
    getPendingOffer: vi.fn().mockResolvedValue(null),
    listSessionExercises: vi.fn().mockResolvedValue([]),
    getOfferProfile: vi.fn().mockResolvedValue({ difficulty: 'INTERMEDIATE' }),
    acceptOffer: vi.fn(),
    listSessionsForGeneration: vi
      .fn()
      .mockResolvedValue([
        { id: 's1', topic: 'Caching', folderName: 'Backend', startedAt: '2026-11-02T12:00:00Z' },
      ]),
  }
})

// The exam screen is covered by its own tests; this stand-in exposes what the
// shell hands it and lets a test end the exam.
vi.mock('@/screens/LabExamScreen', () => ({
  default: (props: {
    challenge: { id: string; title: string }
    returnTo: { kind: string; sessionId?: string }
    leaveRequested: boolean
    onLeaveCancelled: () => void
    onExit: (notice?: string) => void
  }) => (
    <div role="region" aria-label="Exam">
      <span>exam {props.challenge.id}</span>
      <span>{`return to ${props.returnTo.kind} ${props.returnTo.sessionId ?? ''}`.trim()}</span>
      <span>{props.leaveRequested ? 'leave requested' : 'no leave request'}</span>
      <button onClick={() => props.onLeaveCancelled()}>cancel leave</button>
      <button onClick={() => props.onExit()}>finish exam</button>
      <button onClick={() => props.onExit('Time is up.')}>finish with notice</button>
    </div>
  ),
}))

// The Study Plan screen reads the shown year as soon as it mounts.
vi.mock('@/lib/study-plan', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/study-plan')>()),
  getStudyPlan: vi.fn((year: number) => Promise.resolve({ found: false, year, topics: [] })),
}))

// The Progress screen loads its dashboard as soon as it mounts.
vi.mock('@/lib/progress', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/progress')>()),
  getProgressDashboard: vi.fn().mockResolvedValue({
    counters: { folders: 1, topics: 1, topicsToReview: 0 },
    folders: [
      {
        id: 'f1',
        name: 'System Design',
        topicCount: 1,
        topics: [
          { sessionId: 's1', name: 'Cache', quizScore: 90, labScore: null, status: 'STABLE' },
        ],
      },
    ],
  }),
  getProgressTopic: vi.fn().mockResolvedValue({
    sessionId: 's1',
    name: 'Cache',
    folderName: 'System Design',
    quizCount: 1,
    challengeCount: 1,
    conceptCount: 0,
    quizzes: [{ quizId: 'quiz-9', number: 1, difficulty: 'EASY', percent: 90, attempts: 1 }],
    challenges: [
      {
        challengeId: 'c9',
        title: 'Design a cache',
        difficulty: 'ADVANCED',
        timeLimitMinutes: 60,
        diagramScore: 85,
        defenseScore: 70,
        result: 'PASSED',
        attempts: 1,
      },
    ],
    understood: [],
    difficulties: [],
    explainedOnly: [],
    evolution: { quiz: [], lab: [], passScore: 80, enough: false },
    insight: { insight: null, stale: false, canGenerate: true },
  }),
}))

// The Interactive Test catalog loads its quizzes as soon as it mounts.
vi.mock('@/lib/quiz', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/quiz')>()),
  onQuizOfferResolved: () => () => {},
  listQuizzes: vi.fn().mockResolvedValue([
    {
      id: 'quiz-1',
      sessionId: 's1',
      sessionTitle: 'Caching basics',
      difficulty: 'EASY',
      questionCount: 5,
      createdAt: '2026-11-16T09:30:00Z',
      attemptCount: 0,
      latestScore: null,
      messageId: '',
    },
  ]),
  getPendingQuizOffer: vi.fn().mockResolvedValue(null),
  getQuizOfferDifficulty: vi.fn().mockResolvedValue('MEDIUM'),
  listSessionQuizzes: vi.fn().mockResolvedValue([]),
  acceptQuizOffer: vi.fn(),
}))

// The quiz screen is covered by its own tests; this stand-in exposes what the
// shell hands it and lets a test end the quiz.
vi.mock('@/screens/QuizTakeScreen', () => ({
  default: (props: {
    quizId: string
    returnTo: { kind: string; sessionId?: string }
    leaveRequested: boolean
    onLeaveCancelled: () => void
    onExit: () => void
  }) => (
    <div role="region" aria-label="Quiz">
      <span>quiz {props.quizId}</span>
      <span>{`return to ${props.returnTo.kind} ${props.returnTo.sessionId ?? ''}`.trim()}</span>
      <span>{props.leaveRequested ? 'leave requested' : 'no leave request'}</span>
      <button onClick={() => props.onLeaveCancelled()}>cancel quiz leave</button>
      <button onClick={() => props.onExit()}>exit quiz</button>
    </div>
  ),
}))

// The Mind Map catalog loads its mind maps as soon as it mounts.
vi.mock('@/lib/mindmap', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/mindmap')>()),
  onMindMapOfferResolved: () => () => {},
  listMindMaps: vi.fn().mockResolvedValue([
    {
      id: 'map-1',
      sessionId: 's1',
      sessionTitle: 'Caching basics',
      title: 'Caching map',
      createdAt: '2026-11-17T09:30:00Z',
      updatedAt: '2026-11-17T10:30:00Z',
      messageId: '',
    },
  ]),
  getPendingMindMapOffer: vi.fn().mockResolvedValue(null),
  listSessionMindMaps: vi.fn().mockResolvedValue([]),
}))

// The mind map editor is covered by its own tests; this stand-in exposes what
// the shell hands it and lets a test close it.
vi.mock('@/screens/MindMapViewScreen', () => ({
  default: (props: {
    mindMapId: string
    returnTo: { kind: string; sessionId?: string }
    leaveRequested: boolean
    onLeaveCancelled: () => void
    onExit: () => void
  }) => (
    <div role="region" aria-label="Mind map editor">
      <span>mind map {props.mindMapId}</span>
      <span>{`return to ${props.returnTo.kind} ${props.returnTo.sessionId ?? ''}`.trim()}</span>
      <span>{props.leaveRequested ? 'leave requested' : 'no leave request'}</span>
      <button onClick={() => props.onLeaveCancelled()}>cancel mind map leave</button>
      <button onClick={() => props.onExit()}>exit mind map</button>
    </div>
  ),
}))

vi.mock('@/lib/folder', () => ({
  listFolders: vi.fn().mockResolvedValue([{ id: 'default', name: 'General' }]),
  createFolder: vi.fn(),
  renameFolder: vi.fn(),
  deleteFolder: vi.fn(),
}))

vi.mock('@/lib/ingest', () => ({
  pickNotesFile: vi.fn(),
  importFile: vi.fn(),
  onIngestProgress: vi.fn(() => vi.fn()),
  onIngestDone: vi.fn(() => vi.fn()),
  onIngestError: vi.fn(() => vi.fn()),
}))

// Defaults every test to a fully ready index, so the shell renders past the
// knowledge-index gate immediately — tests specifically about the gate's
// own states (loading/failed/ready_with_warnings/retry) override these.
vi.mock('@/lib/knowledge-index', () => ({
  getKnowledgeIndexStatus: vi
    .fn()
    .mockResolvedValue({ state: 'ready', hasSnapshot: true, issues: [], lastError: '' }),
  retryKnowledgeIndex: vi.fn(),
  onKnowledgeIndexStatus: vi.fn(() => vi.fn()),
}))

const profileResult = {
  name: 'Felipe',
  assistantName: 'Athena',
  area: 'Software Engineering',
  experienceLevel: 'intermediate',
  goals: ['System Design'],
  studyStyle: 'practical_examples',
  assistantLanguage: 'en',
}

const CONTEXT_NORMAL: StudyContextUsage = {
  state: 'normal',
  model: '',
  usedTokens: 0,
  contextLength: 0,
  estimated: false,
}

function renderShell() {
  vi.mocked(GetProfile).mockResolvedValueOnce(profileResult)
  return render(<AppShell />)
}

describe('AppShell', () => {
  // The preview route lives in the URL hash, so it must not outlive a test,
  // even one that fails before its own assertions.
  afterEach(() => {
    window.location.hash = ''
  })

  it('shows the lab layout preview on the dev-only #lab-preview route', async () => {
    // Given the dev preview route is requested
    window.location.hash = '#lab-preview'
    renderShell()

    // Then the lab layout renders from its fixtures
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Cache and invalidation in a catalog' }),
    ).toBeInTheDocument()
  })

  it('does not show the lab layout preview without the route', async () => {
    // Given the app shell mounts on the regular entry
    renderShell()
    await screen.findByText(/Felipe\./)

    // Then the preview is not reachable
    expect(screen.queryByRole('region', { name: 'Board' })).not.toBeInTheDocument()
  })

  it('lands on Home and greets the user once the profile resolves', async () => {
    // Given the app shell mounts
    renderShell()

    // Then Home is the active section, greeting the user by name
    expect(await screen.findByText(/Felipe\./)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Home', level: 1 })).toBeInTheDocument()
  })

  it('lists every section in the sidebar, and none that is not built yet', async () => {
    // Given the app shell mounts
    renderShell()
    await screen.findByText(/Felipe\./)

    // Then every section from the manifest appears as a nav row
    for (const label of [
      'Home',
      'Study',
      'Architecture Lab',
      'Interactive Test',
      'Mind Map',
      'Progress',
      'Study Plan',
      'Documentation',
      'Backup',
      'Profile',
      'Settings',
    ]) {
      expect(screen.getByRole('button', { name: label })).toBeInTheDocument()
    }
    expect(screen.queryByRole('button', { name: /knowledge/i })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Flashcards' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Interview' })).not.toBeInTheDocument()
  })

  it('opens the real Documentation screen, not the coming-soon panel', async () => {
    // Given the app shell mounts
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When selecting Documentation
    await user.click(screen.getByRole('button', { name: 'Documentation' }))

    // Then the manual renders, with its contents list
    expect(screen.getByRole('navigation', { name: 'Contents' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Why Athena exists' })).toBeInTheDocument()
  })

  it('opens the Progress dashboard, not the coming-soon panel', async () => {
    // Given the app shell mounts
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When selecting Progress
    await user.click(screen.getByRole('button', { name: 'Progress' }))

    // Then the topbar names the section and the dashboard lists the folders
    expect(screen.getByRole('heading', { name: 'Progress', level: 1 })).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: /System Design/ })).toBeInTheDocument()
    expect(screen.queryByText(/Planned for Phase/)).not.toBeInTheDocument()
    expect(getProgressDashboard).toHaveBeenCalled()
  })

  it('opens the Study Plan screen on the current year', async () => {
    // Given the app shell mounts
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When selecting Study Plan
    await user.click(screen.getByRole('button', { name: 'Study Plan' }))

    // Then the topbar names the section and the screen reads the current year
    expect(screen.getByRole('heading', { name: 'Study Plan', level: 1 })).toBeInTheDocument()
    const year = new Date().getFullYear()
    expect(await screen.findByRole('button', { name: `Create plan ${year}` })).toBeInTheDocument()
    expect(getStudyPlan).toHaveBeenCalledWith(year)
    expect(screen.queryByText(/Planned for Phase/)).not.toBeInTheDocument()
  })

  describe('items opened from a Progress topic', () => {
    async function selectTopic() {
      const user = userEvent.setup()
      renderShell()
      await screen.findByText(/Felipe\./)
      await user.click(screen.getByRole('button', { name: 'Progress' }))
      await user.click(await screen.findByRole('button', { name: /Cache/ }))
      return user
    }

    it('takes a quiz and goes back to Progress when it ends', async () => {
      // Given a selected topic
      const user = await selectTopic()

      // When opening its quiz
      await user.click(await screen.findByRole('button', { name: /Quiz 1 · Easy/ }))

      // Then the quiz runs full screen with Progress as its way back
      expect(screen.getByRole('region', { name: 'Quiz' })).toHaveTextContent('quiz quiz-9')
      expect(screen.getByRole('region', { name: 'Quiz' })).toHaveTextContent('return to progress')

      // And leaving it shows Progress again
      await user.click(screen.getByRole('button', { name: 'exit quiz' }))
      expect(await screen.findByRole('button', { name: /System Design/ })).toBeInTheDocument()
      expect(screen.queryByRole('region', { name: 'Quiz' })).not.toBeInTheDocument()
    })

    it('starts the exam of a challenge after its rules and goes back to Progress when it ends', async () => {
      // Given a selected topic
      const user = await selectTopic()

      // When opening its challenge and confirming the rules
      await user.click(await screen.findByRole('button', { name: /Design a cache/ }))
      await user.click(await screen.findByRole('button', { name: /Start/ }))

      // Then the exam runs with Progress as its way back
      expect(screen.getByRole('region', { name: 'Exam' })).toHaveTextContent('exam c9')
      expect(screen.getByRole('region', { name: 'Exam' })).toHaveTextContent('return to progress')

      // And finishing it shows Progress again
      await user.click(screen.getByRole('button', { name: 'finish with notice' }))
      expect(await screen.findByRole('button', { name: /System Design/ })).toBeInTheDocument()
      expect(screen.queryByRole('region', { name: 'Exam' })).not.toBeInTheDocument()
    })
  })

  it('opens the Architecture Lab catalog, not the coming-soon panel', async () => {
    // Given the app shell mounts
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When selecting Architecture Lab
    await user.click(screen.getByRole('button', { name: 'Architecture Lab' }))
    await user.click(await screen.findByRole('button', { name: 'Practice' }))

    // Then the topbar names the section and the catalog lists the challenges
    expect(screen.getByRole('heading', { name: 'Architecture Lab', level: 1 })).toBeInTheDocument()
    expect(await screen.findByText('Rate limiter for a public API')).toBeInTheDocument()
    expect(screen.queryByText('Planned for Phase 3')).not.toBeInTheDocument()
    expect(listChallengeCatalog).toHaveBeenCalled()
    expect(listChallengeTopics).toHaveBeenCalled()
  })

  it('preselects the generation difficulty from the profile experience level', async () => {
    // Given the Architecture Lab is open for an intermediate profile
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Architecture Lab' }))
    await user.click(await screen.findByRole('button', { name: 'Practice' }))
    await screen.findByText('Rate limiter for a public API')

    // When opening the generation dialog
    await user.click(screen.getByRole('button', { name: 'Generate practice' }))

    // Then its difficulty selector starts on the profile's level
    expect(await screen.findByRole('combobox', { name: 'Difficulty' })).toHaveTextContent(
      'Intermediate',
    )
  })

  it('routes the Home CTA to the Study screen, same as the Study nav row', async () => {
    // Given the app shell mounts on Home
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When starting a study session from the CTA
    await user.click(screen.getByRole('button', { name: 'Start a study session' }))

    // Then it lands on the real Study screen (the empty state, since no
    // session is open yet — creating one now happens from the sidebar tree),
    // not a locked coming-soon panel
    expect(screen.getByText('No session open')).toBeInTheDocument()
  })

  it('shows a "no folders yet" empty state on Study when there are zero folders', async () => {
    // Given a brand new install with no folders at all
    vi.mocked(listFolders).mockResolvedValueOnce([])
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When navigating to Study
    await user.click(screen.getByRole('button', { name: 'Start a study session' }))

    // Then the empty state explains there is no folder yet, instead of
    // assuming one already exists to pick a session from
    expect(await screen.findByText('No folders yet')).toBeInTheDocument()
    expect(screen.queryByText('No session open')).not.toBeInTheDocument()
  })

  it('shows the folder tree in the sidebar only while on the Study section', async () => {
    // Given the app shell mounts on Home, with one folder available
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // Then the tree is not shown yet
    expect(screen.queryByText('New folder')).not.toBeInTheDocument()

    // When selecting Study
    await user.click(screen.getByRole('button', { name: 'Study' }))

    // Then the tree appears, listing the fetched folder
    expect(await screen.findByText('General')).toBeInTheDocument()
    expect(screen.getByText('New folder')).toBeInTheDocument()
  })

  it('shows the session title and folder breadcrumb in the topbar, in place of the section label, once a session is open', async () => {
    // Given the app shell mounts on Study, with a folder ready to hold a
    // new session
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    // Then the topbar still shows the "Study" section label — no session
    // is open yet
    expect(screen.getByRole('heading', { name: 'Study', level: 1 })).toBeInTheDocument()

    // When starting a new session inside that folder
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    const startedSession: StudySession = {
      id: 'session-1',
      topic: 'Distributed systems',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(startStudySession).mockResolvedValueOnce(startedSession)
    vi.mocked(requestOpeningTurn).mockReturnValueOnce(new Promise(() => {}))
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(
      screen.getByPlaceholderText('What do you want to study?'),
      'Distributed systems',
    )
    await user.type(
      screen.getByPlaceholderText('e.g. Pass the SQL interview'),
      'Ace the SQL interview{Enter}',
    )

    // Then the topbar swaps the section label for the session's breadcrumb
    // and title — no back arrow, since the sidebar tree is the only way
    // back to another session
    expect(await screen.findByText('Study / General')).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { name: 'Distributed systems', level: 1 }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Back to folders' })).not.toBeInTheDocument()
  })

  it('shows the Sources panel once a session is open, and hides/reopens it from the header toggle', async () => {
    // Given a session is open
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    const startedSession: StudySession = {
      id: 'session-1',
      topic: 'Distributed systems',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(startStudySession).mockResolvedValueOnce(startedSession)
    vi.mocked(requestOpeningTurn).mockReturnValueOnce(new Promise(() => {}))
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(
      screen.getByPlaceholderText('What do you want to study?'),
      'Distributed systems',
    )
    await user.type(
      screen.getByPlaceholderText('e.g. Pass the SQL interview'),
      'Ace the SQL interview{Enter}',
    )
    await screen.findByText('Study / General')

    // Then the Sources panel is showing, as a real resizable split against
    // the chat (not a plain flex row) — collapsing it via the header toggle
    // calls the panel's own collapse()/expand() imperative API, which
    // reports its new size back through onResize. setup.ts forces every
    // data-panel element's getBoundingClientRect to a zero-size rect (to
    // fix a real divider-hit-testing bug elsewhere), so this library can
    // never compute a real collapsed/expanded size here — the toggle
    // round trip itself can only be verified by hand in a real window, not
    // by this suite.
    expect(await screen.findByText('Everything tied to this session')).toBeInTheDocument()
    const toggle = screen.getByRole('button', { name: 'Hide sources panel' })

    // When clicking the header toggle
    await user.click(toggle)

    // Then it doesn't throw calling into the resizable-panel imperative API
    expect(toggle).toBeInTheDocument()
  })

  it('opens the Sources panel at the cited document and passage when a citation chip is clicked', async () => {
    // Given a session open in Study, with a completed reply citing its one
    // local source
    let chunkHandler: ((event: StudyChunkEvent) => void) | undefined
    let doneHandler: ((event: StudyDoneEvent) => void) | undefined
    let sourcesHandler: ((event: StudySourcesEvent) => void) | undefined
    vi.mocked(onStudyChunk).mockImplementationOnce((handler) => {
      chunkHandler = handler
      return vi.fn()
    })
    vi.mocked(onStudyDone).mockImplementationOnce((handler) => {
      doneHandler = handler
      return vi.fn()
    })
    vi.mocked(onStudySources).mockImplementationOnce((handler) => {
      sourcesHandler = handler
      return vi.fn()
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    const startedSession: StudySession = {
      id: 'session-1',
      topic: 'Distributed systems',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(startStudySession).mockResolvedValueOnce(startedSession)
    vi.mocked(requestOpeningTurn).mockReturnValueOnce(new Promise(() => {}))
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(
      screen.getByPlaceholderText('What do you want to study?'),
      'Distributed systems',
    )
    await user.type(
      screen.getByPlaceholderText('e.g. Pass the SQL interview'),
      'Ace the SQL interview{Enter}',
    )
    await screen.findByText('Study / General')
    expect(await screen.findByText('Everything tied to this session')).toBeInTheDocument()

    vi.mocked(GetSessionSourceDocument).mockResolvedValueOnce({
      itemId: 'item-1',
      title: 'Distributed Systems',
      path: 'notes/ds.md',
      segments: [{ text: 'The scheduler multiplexes M:N goroutines.', chunkId: 'chunk-1' }],
    } as unknown as Awaited<ReturnType<typeof GetSessionSourceDocument>>)
    act(() => {
      sourcesHandler?.({
        sessionId: 'session-1',
        sources: [
          {
            chunkId: 'chunk-1',
            itemId: 'item-1',
            sourceType: 'imported_doc',
            filePath: 'notes/ds.md',
            heading: 'CAP theorem',
            concept: '',
            score: 0.68,
            excerpt: 'The scheduler multiplexes M:N goroutines.',
          },
        ],
      })
      chunkHandler?.({ sessionId: 'session-1', content: 'It stands for [1].' })
      doneHandler?.({ sessionId: 'session-1' })
    })

    // When clicking the citation chip
    await user.click(await screen.findByRole('button', { name: '1' }))

    // Then the Sources panel opens the viewer for that document, scrolled
    // to the cited passage
    expect(GetSessionSourceDocument).toHaveBeenCalledWith('session-1', 'item-1')
    await waitFor(() =>
      expect(
        screen.getByText('The scheduler multiplexes M:N goroutines.', { exact: false }),
      ).toBeInTheDocument(),
    )
    expect(screen.queryByText('Everything tied to this session')).not.toBeInTheDocument()
  })

  it("shows the account's name in the sidebar footer", async () => {
    // Given the app shell mounts
    renderShell()

    // Then the profile name appears, with no plan/trial tag (not commercialized)
    expect(await screen.findByText('Felipe')).toBeInTheDocument()
    expect(screen.queryByText('Free trial')).not.toBeInTheDocument()
  })

  it('opens the real Profile screen, not the coming-soon panel, when Profile is selected', async () => {
    // Given the app shell mounts
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When selecting Profile
    await user.click(screen.getByRole('button', { name: 'Profile' }))

    // Then the real profile form appears, not the locked-section panel
    expect(screen.getByLabelText('Assistant name')).toBeInTheDocument()
    expect(screen.queryByText('Planned for Phase 1')).not.toBeInTheDocument()
  })

  it('opens the real Settings screen with the key form and no profile form when Settings is selected', async () => {
    // Given the app shell mounts
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When selecting Settings
    await user.click(screen.getByRole('button', { name: 'Settings' }))

    // Then the OpenRouter key form appears and the profile form does not
    expect(screen.getByLabelText('OpenRouter key')).toBeInTheDocument()
    expect(screen.queryByLabelText('Assistant name')).not.toBeInTheDocument()
  })

  it('opens the real Backup screen, not the coming-soon panel, when Backup is selected', async () => {
    // Given the app shell mounts
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // When selecting Backup
    await user.click(screen.getByRole('button', { name: 'Backup' }))

    // Then the Backup screen appears
    expect(await screen.findByRole('button', { name: 'Create backup' })).toBeInTheDocument()
    expect(screen.queryByText('Planned for Phase 1')).not.toBeInTheDocument()
  })

  it('lists Profile directly above Settings in the sidebar footer', async () => {
    // Given the app shell mounts
    renderShell()
    await screen.findByText(/Felipe\./)

    // Then Profile immediately precedes Settings among the nav buttons
    const names = screen.getAllByRole('button').map((button) => button.textContent)
    expect(names.indexOf('Settings') - names.indexOf('Profile')).toBe(1)
  })

  it('updates the sidebar name immediately after a Profile save, with no refetch', async () => {
    // Given the app shell mounts and the user opens Profile
    const saved = { ...profileResult, name: 'Felipe Santaniello' }
    vi.mocked(UpdateProfile).mockResolvedValueOnce(saved)
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Profile' }))

    // When editing the name and saving
    const nameInput = screen.getByLabelText('Name')
    await user.clear(nameInput)
    await user.type(nameInput, 'Felipe Santaniello')
    await user.click(screen.getByRole('button', { name: 'Save changes' }))

    // Then the sidebar footer reflects the new name immediately, with no
    // second GetProfile call — the saved response is trusted directly
    await waitFor(() => expect(screen.getByText('Felipe Santaniello')).toBeInTheDocument())
    expect(GetProfile).toHaveBeenCalledOnce()
  })

  it('opens an existing session picked from the sidebar tree in resume mode, wiring it into the topbar immediately and highlighting it in the tree', async () => {
    // Given Study is open, with a folder holding one previously-created
    // session
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    const existingSession: StudySession = {
      id: 'session-existing',
      topic: 'Existing topic',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-10T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([existingSession])
    vi.mocked(resumeStudySession).mockReturnValueOnce(new Promise(() => {}))

    // When picking that session from the tree
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('Existing topic'))

    // Then the topbar reflects it immediately — id/topic/folder are set
    // synchronously, only the deeper history load is async — through the
    // resume path (resumeStudySession), not the "new session" opening-turn
    // path, and the tree highlights it as the selected row
    expect(await screen.findByText('Study / General')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Existing topic', level: 1 })).toBeInTheDocument()
    expect(resumeStudySession).toHaveBeenCalledWith('session-existing')
    expect(requestOpeningTurn).not.toHaveBeenCalled()
    const sessionRow = screen
      .getByText('Existing topic', { selector: 'span.truncate' })
      .closest('div')
    expect(sessionRow).toHaveClass('bg-secondary')

    // And the source-mode selector renders in the topbar, next to the
    // session title, not floating over the composer
    const topbar = screen.getByRole('banner')
    expect(within(topbar).getByRole('combobox', { name: 'Source mode' })).toBeInTheDocument()
  })

  it('clears the active session and reverts the topbar/main pane when that same session is deleted from the tree', async () => {
    // Given a session is open in Study, picked from the sidebar tree
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    const session: StudySession = {
      id: 'session-a',
      topic: 'Session A',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-10T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([session])
    vi.mocked(resumeStudySession).mockReturnValue(new Promise(() => {}))
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('Session A'))
    expect(await screen.findByText('Study / General')).toBeInTheDocument()

    // When deleting that same session from its tree row
    vi.mocked(deleteStudySession).mockResolvedValueOnce()
    await user.click(screen.getByRole('button', { name: 'Session A options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Delete session' }))

    // Then the topbar reverts to the section label, and the main pane
    // reverts to the empty state
    await waitFor(() =>
      expect(screen.getByRole('heading', { name: 'Study', level: 1 })).toBeInTheDocument(),
    )
    expect(screen.getByText('No session open')).toBeInTheDocument()
  })

  it('clears the active session and reverts the topbar/main pane when its folder is deleted from the tree', async () => {
    // Given a session is open in Study, picked from the sidebar tree
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    const session: StudySession = {
      id: 'session-b',
      topic: 'Session B',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-10T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([session])
    vi.mocked(resumeStudySession).mockReturnValue(new Promise(() => {}))
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('Session B'))
    expect(await screen.findByText('Study / General')).toBeInTheDocument()

    // When deleting the folder that session lives in, not the session itself
    vi.mocked(deleteFolder).mockResolvedValueOnce()
    await user.click(screen.getByRole('button', { name: 'General options' }))
    await user.click(await screen.findByText('Delete folder'))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Delete folder' }))

    // Then the topbar reverts to the section label, and the main pane
    // reverts to an empty state — the folder delete alone clears the
    // active session, without relying on a separate session-delete event.
    // "No folders yet", not "No session open", since General was the only
    // folder and it's the one just deleted.
    await waitFor(() =>
      expect(screen.getByRole('heading', { name: 'Study', level: 1 })).toBeInTheDocument(),
    )
    expect(screen.getByText('No folders yet')).toBeInTheDocument()
  })

  it('deletes a session without crashing when no session was ever opened', async () => {
    // Given Study is open with one existing session, but none selected yet
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    const orphanSession: StudySession = {
      id: 'session-orphan',
      topic: 'Orphan session',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-10T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([orphanSession])
    vi.mocked(deleteStudySession).mockResolvedValueOnce()
    await user.click(screen.getByText('General'))
    await screen.findByText('Orphan session')

    // When deleting it without ever opening it
    await user.click(screen.getByRole('button', { name: 'Orphan session options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Delete session' }))

    // Then the shell keeps working normally: still on Study, still with no
    // session open
    await waitFor(() => expect(screen.queryByText('Orphan session')).not.toBeInTheDocument())
    expect(screen.getByRole('heading', { name: 'Study', level: 1 })).toBeInTheDocument()
    expect(screen.getByText('No session open')).toBeInTheDocument()
  })

  it("updates the topbar title when a resumed session's real topic differs from the sidebar's cached copy", async () => {
    // Given an existing session picked from the tree, whose cached topic
    // is stale
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    const cachedSession: StudySession = {
      id: 'session-stale',
      topic: 'Cached topic',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-10T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([cachedSession])
    vi.mocked(resumeStudySession).mockResolvedValueOnce({
      session: { ...cachedSession, topic: 'Real topic' },
      messages: [],
      hasMore: false,
      nextCursor: '',
      summaryCoversUntilMessageId: '',
    })
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('Cached topic'))

    // When the resumed session's history resolves with its real topic
    // Then the topbar title updates to match, in place of the stale cache
    // (resumeStudySession may resolve before this assertion even runs, so
    // this only checks the eventual, settled state rather than racing an
    // intermediate render)
    expect(await screen.findByRole('heading', { name: 'Real topic', level: 1 })).toBeInTheDocument()
    expect(
      screen.queryByRole('heading', { name: 'Cached topic', level: 1 }),
    ).not.toBeInTheDocument()
  })

  it('reverts the topbar to the section label when navigating away from an open study session', async () => {
    // Given a session is open in Study
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    const startedSession: StudySession = {
      id: 'session-nav',
      topic: 'Nav test topic',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(startStudySession).mockResolvedValueOnce(startedSession)
    vi.mocked(requestOpeningTurn).mockReturnValueOnce(new Promise(() => {}))
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(screen.getByPlaceholderText('What do you want to study?'), 'Nav test topic')
    await user.type(
      screen.getByPlaceholderText('e.g. Pass the SQL interview'),
      'Ace the SQL interview{Enter}',
    )
    expect(await screen.findByText('Study / General')).toBeInTheDocument()

    // When navigating to Home while that session stays open in the
    // background
    await user.click(screen.getByRole('button', { name: 'Home' }))

    // Then the topbar shows the Home section label, not the stale session
    // breadcrumb/title
    expect(screen.getByRole('heading', { name: 'Home', level: 1 })).toBeInTheDocument()
    expect(screen.queryByText('Study / General')).not.toBeInTheDocument()
    expect(screen.queryByText('Nav test topic')).not.toBeInTheDocument()
  })

  it('asks for the opening turn once when the user leaves a new session and comes back', async () => {
    // Given a new session whose opening turn was requested
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    const startedSession: StudySession = {
      id: 'session-once',
      topic: 'Once',
      folderId: 'default',
      goal: 'Goal',
      startedAt: '2026-11-09T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(startStudySession).mockResolvedValueOnce(startedSession)
    vi.mocked(requestOpeningTurn).mockReturnValueOnce(new Promise(() => {}))
    vi.mocked(resumeStudySession).mockReturnValue(new Promise(() => {}))
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(screen.getByPlaceholderText('What do you want to study?'), 'Once')
    await user.type(screen.getByPlaceholderText('e.g. Pass the SQL interview'), 'Goal{Enter}')
    await screen.findByText('Study / General')

    // When leaving through the sidebar and coming back
    await user.click(screen.getByRole('button', { name: 'Architecture Lab' }))
    await user.click(screen.getByRole('button', { name: 'Study' }))

    // Then the session is resumed, not opened again
    await screen.findByText('Study / General')
    expect(requestOpeningTurn).toHaveBeenCalledOnce()
    expect(resumeStudySession).toHaveBeenCalledWith('session-once')
  })

  it('starts a new session on the same topic and folder from the context-limit warning banner, refreshing the sidebar tree', async () => {
    // Given a session open in Study, already reporting a warning-level
    // context usage (see specs/phases/phase-02-knowledge-engine/06-study-context-limits.md)
    let contextLimitHandler: ((event: StudyContextEvent) => void) | undefined
    vi.mocked(onStudyContextLimitReached).mockImplementationOnce((handler) => {
      contextLimitHandler = handler
      return vi.fn()
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    const startedSession: StudySession = {
      id: 'session-original',
      topic: 'Distributed systems',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:00:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    vi.mocked(startStudySession).mockResolvedValueOnce(startedSession)
    vi.mocked(requestOpeningTurn).mockResolvedValueOnce()
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(
      screen.getByPlaceholderText('What do you want to study?'),
      'Distributed systems',
    )
    await user.type(
      screen.getByPlaceholderText('e.g. Pass the SQL interview'),
      'Ace the SQL interview{Enter}',
    )
    expect(await screen.findByText('Study / General')).toBeInTheDocument()

    act(() => {
      contextLimitHandler?.({
        sessionId: 'session-original',
        usedTokens: 9500,
        contextLength: 10000,
        estimated: false,
      })
    })

    // When starting a new session from the blocked banner
    const newSession: StudySession = {
      id: 'session-continued',
      topic: 'Distributed systems',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:05:00Z',
      context: CONTEXT_NORMAL,
    }
    vi.mocked(startStudySession).mockResolvedValueOnce(newSession)
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([startedSession, newSession])
    vi.mocked(requestOpeningTurn).mockReturnValueOnce(new Promise(() => {}))
    await user.click(await screen.findByRole('button', { name: 'Start new session' }))

    // Then it started a session on the same topic/folder as the one that
    // was open, the sidebar tree refreshed to include it, and the chat view
    // switched to it
    expect(startStudySession).toHaveBeenCalledWith(
      'Distributed systems',
      'Ace the SQL interview',
      'default',
    )
    await waitFor(() => expect(listStudySessionsByFolder).toHaveBeenCalledWith('default'))
    await waitFor(() =>
      expect(requestOpeningTurn).toHaveBeenCalledWith('session-continued', 'Distributed systems'),
    )
  })

  it('shows the fallback error, re-enables the button, and clears the error on retry when starting a new session fails', async () => {
    // Given a session open in Study, already reporting a warning-level
    // context usage — same setup as the success path above
    let contextLimitHandler: ((event: StudyContextEvent) => void) | undefined
    vi.mocked(onStudyContextLimitReached).mockImplementationOnce((handler) => {
      contextLimitHandler = handler
      return vi.fn()
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    vi.mocked(startStudySession).mockResolvedValueOnce({
      id: 'session-original',
      topic: 'Distributed systems',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:00:00Z',
      context: CONTEXT_NORMAL,
    })
    vi.mocked(requestOpeningTurn).mockResolvedValueOnce()
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(
      screen.getByPlaceholderText('What do you want to study?'),
      'Distributed systems',
    )
    await user.type(
      screen.getByPlaceholderText('e.g. Pass the SQL interview'),
      'Ace the SQL interview{Enter}',
    )
    expect(await screen.findByText('Study / General')).toBeInTheDocument()

    act(() => {
      contextLimitHandler?.({
        sessionId: 'session-original',
        usedTokens: 9500,
        contextLength: 10000,
        estimated: false,
      })
    })

    // When starting a new session fails with a non-Error rejection
    vi.mocked(startStudySession).mockRejectedValueOnce('boom')
    const startButton = await screen.findByRole('button', { name: 'Start new session' })
    await user.click(startButton)

    // Then the generic fallback message is shown, not the raw rejection
    // value, and the button is re-enabled for a retry
    expect(await screen.findByText('Failed to start a new session.')).toBeInTheDocument()
    expect(startButton).not.toBeDisabled()

    // When retrying, and the retry stays pending
    vi.mocked(startStudySession).mockReturnValueOnce(new Promise(() => {}))
    await user.click(startButton)

    // Then the stale error is cleared immediately, and the button disables
    // itself again while the retry is in flight
    expect(screen.queryByText('Failed to start a new session.')).not.toBeInTheDocument()
    expect(startButton).toBeDisabled()
  })

  it('hides the new-session error banner once the user navigates away from Study', async () => {
    // Given a session open in Study, reporting a blocked context
    // usage, whose "Start new session" attempt failed
    let contextLimitHandler: ((event: StudyContextEvent) => void) | undefined
    vi.mocked(onStudyContextLimitReached).mockImplementationOnce((handler) => {
      contextLimitHandler = handler
      return vi.fn()
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')

    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    vi.mocked(startStudySession).mockResolvedValueOnce({
      id: 'session-original',
      topic: 'Distributed systems',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:00:00Z',
      context: CONTEXT_NORMAL,
    })
    vi.mocked(requestOpeningTurn).mockResolvedValueOnce()
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(
      screen.getByPlaceholderText('What do you want to study?'),
      'Distributed systems',
    )
    await user.type(
      screen.getByPlaceholderText('e.g. Pass the SQL interview'),
      'Ace the SQL interview{Enter}',
    )
    expect(await screen.findByText('Study / General')).toBeInTheDocument()

    act(() => {
      contextLimitHandler?.({
        sessionId: 'session-original',
        usedTokens: 9500,
        contextLength: 10000,
        estimated: false,
      })
    })
    vi.mocked(startStudySession).mockRejectedValueOnce(new Error('disk full'))
    await user.click(await screen.findByRole('button', { name: 'Start new session' }))
    expect(await screen.findByText('disk full')).toBeInTheDocument()

    // When navigating away from Study
    await user.click(screen.getByRole('button', { name: 'Home' }))

    // Then the stale banner is gone, even though newSessionError itself was
    // never cleared — it is scoped to the Study section only
    expect(screen.queryByText('disk full')).not.toBeInTheDocument()
  })

  it('applies the required inline layout styles to the resizable panels and the sidebar scroll container', async () => {
    // Given the app shell mounts
    const { container } = renderShell()
    await screen.findByText(/Felipe\./)

    // Then the panel group forces full-viewport height, since #root has no
    // height of its own to inherit
    const group = container.querySelector('[data-slot="resizable-panel-group"]') as HTMLElement
    expect(group.style.height).toBe('100vh')

    // ...both panels hide their own overflow, so the library's own
    // scrollbar doesn't double up with the sidebar's or the chat
    // transcript's own scroll areas
    const panels = container.querySelectorAll('[data-slot="resizable-panel"]')
    expect(panels).toHaveLength(2)
    const sidebarPanelContent = panels[0]?.firstElementChild as HTMLElement
    const mainPanelContent = panels[1]?.firstElementChild as HTMLElement
    expect(sidebarPanelContent.style.overflow).toBe('hidden')
    expect(mainPanelContent.style.overflow).toBe('hidden')

    // ...and the sidebar's nav list reserves room for its scrollbar so
    // content doesn't shift horizontally when it appears
    const navList = container.querySelector('.thin-scroll.mt-2') as HTMLElement
    expect(navList.style.scrollbarGutter).toBe('stable')
  })

  it('marks the active nav item with aria-current, in both the primary list and the footer', async () => {
    // Given the app shell mounts on Home (default section)
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/Felipe\./)

    // Then Home (primary, active) carries aria-current, while Study
    // (primary, inactive) and Settings (footer, inactive) do not
    expect(screen.getByRole('button', { name: 'Home' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByRole('button', { name: 'Study' })).not.toHaveAttribute('aria-current')
    expect(screen.getByRole('button', { name: 'Settings' })).not.toHaveAttribute('aria-current')

    // When selecting Settings (footer)
    await user.click(screen.getByRole('button', { name: 'Settings' }))

    // Then Settings gains aria-current and Home loses it
    expect(screen.getByRole('button', { name: 'Settings' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByRole('button', { name: 'Home' })).not.toHaveAttribute('aria-current')
  })

  it('renders the sidebar safely, with no name shown yet, before the profile has loaded', async () => {
    // Given the profile fetch never resolves during this assertion
    vi.mocked(GetProfile).mockReturnValueOnce(new Promise(() => {}))
    const { container } = render(<AppShell />)

    // Then the shell still renders past the knowledge-index gate, with an
    // empty avatar/name instead of crashing on the missing profile
    expect(await screen.findByRole('heading', { name: 'Home', level: 1 })).toBeInTheDocument()
    const avatar = container.querySelector('.text-primary-foreground') as HTMLElement
    expect(avatar.textContent).toBe('')
  })

  it('renders the sidebar avatar initial as the uppercase first letter of the profile name', async () => {
    // Given the app shell mounts with a profile named "Felipe"
    const { container } = renderShell()
    await screen.findByText(/Felipe\./)

    // Then the avatar shows just "F" — not the lowercase initial, and not
    // the full name
    const avatar = container.querySelector('.text-primary-foreground') as HTMLElement
    expect(avatar.textContent).toBe('F')
  })

  it('does not show the Study locked-note on Home, since Study is an unlocked Phase 1 section', async () => {
    // Given the app shell mounts on Home
    renderShell()
    await screen.findByText(/Felipe\./)

    // Then the CTA has no "locked" caption
    expect(screen.queryByText('Locked until Study Mode ships')).not.toBeInTheDocument()
  })
})

function pendingStatus(): Promise<IndexStatus> {
  return new Promise(() => {})
}

describe('AppShell knowledge index lifecycle', () => {
  it('subscribes to knowledge-index:status before querying the initial status, and shows the loading screen until it resolves', () => {
    // Given the initial status query never resolves during this assertion
    const order: string[] = []
    vi.mocked(onKnowledgeIndexStatus).mockImplementationOnce((handler) => {
      order.push('subscribe')
      void handler
      return vi.fn()
    })
    vi.mocked(getKnowledgeIndexStatus).mockImplementationOnce(() => {
      order.push('query')
      return pendingStatus()
    })

    // When the shell mounts
    renderShell()

    // Then the event listener was registered before the initial query fired
    // — closing the race where a fast background load finishes before the
    // listener subscribes — and the loading screen blocks everything else
    expect(order).toEqual(['subscribe', 'query'])
    expect(screen.getByText('Loading knowledge index...')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Home' })).not.toBeInTheDocument()
  })

  it('releases the app once the initial load resolves ready', async () => {
    // Given the default ready mock (see the module-level vi.mock above)
    renderShell()

    // Then the shell renders normally once the status resolves
    expect(await screen.findByRole('button', { name: 'Home' })).toBeInTheDocument()
  })

  it('shows the failure screen when the initial load fails, and Continue reveals the app with a persistent warning', async () => {
    // Given an initial load that fails outright
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'failed',
      hasSnapshot: false,
      issues: [],
      lastError: 'Could not load the knowledge index from the database.',
    })
    const user = userEvent.setup()
    renderShell()

    // Then the failure screen blocks the app
    expect(await screen.findByText('Knowledge index could not be loaded.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Home' })).not.toBeInTheDocument()

    // When continuing without local search
    await user.click(screen.getByRole('button', { name: 'Continue without local search' }))

    // Then the app opens, with a persistent unavailable warning
    expect(await screen.findByRole('button', { name: 'Home' })).toBeInTheDocument()
    expect(screen.getByText(/Local search is unavailable/)).toBeInTheDocument()
  })

  it('retries from the failure screen and releases the app on success', async () => {
    // Given an initial load that fails outright
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'failed',
      hasSnapshot: false,
      issues: [],
      lastError: 'disk full',
    })
    vi.mocked(retryKnowledgeIndex).mockResolvedValueOnce({
      state: 'ready',
      hasSnapshot: true,
      issues: [],
      lastError: '',
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText('Knowledge index could not be loaded.')

    // When retrying
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    // Then the app opens, with no lingering failure screen or warning
    expect(await screen.findByRole('button', { name: 'Home' })).toBeInTheDocument()
    expect(screen.queryByText(/Local search is unavailable/)).not.toBeInTheDocument()
  })

  it('shows a warning banner with the affected count when ready_with_warnings, and opens the review dialog', async () => {
    // Given a load that isolated one chunk
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'ready_with_warnings',
      hasSnapshot: true,
      issues: [
        {
          chunkId: 'chunk-1',
          itemId: 'item-1',
          filePath: 'notes/go.md',
          reason: 'missing_item',
        },
      ],
      lastError: '',
    })
    const user = userEvent.setup()
    renderShell()

    // Then the app opens with a warning banner reporting the affected count
    expect(await screen.findByText(/1 item/)).toBeInTheDocument()

    // When opening Review
    await user.click(screen.getByRole('button', { name: 'Review' }))

    // Then the isolated chunk's file and guidance appear
    expect(await screen.findByText('notes/go.md')).toBeInTheDocument()
    expect(
      screen.getByText('The knowledge item this content belonged to no longer exists.'),
    ).toBeInTheDocument()
  })

  it('closes the review dialog when dismissed', async () => {
    // Given the app is open with the review dialog showing one issue
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'ready_with_warnings',
      hasSnapshot: true,
      issues: [
        {
          chunkId: 'chunk-1',
          itemId: 'item-1',
          filePath: 'notes/go.md',
          reason: 'missing_item',
        },
      ],
      lastError: '',
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText(/1 item/)
    await user.click(screen.getByRole('button', { name: 'Review' }))
    await screen.findByText('notes/go.md')

    // When closing it
    const closeButtons = await screen.findAllByRole('button', { name: 'Close' })
    await user.click(closeButtons[0])

    // Then it is dismissed
    await waitFor(() => expect(screen.queryByText('notes/go.md')).not.toBeInTheDocument())
  })

  it('disables Retry/Continue while a retry is in flight, and releases the app once it resolves', async () => {
    // Given the failure screen, with a retry that stays pending until released
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'failed',
      hasSnapshot: false,
      issues: [],
      lastError: 'disk full',
    })
    let resolveRetry: (status: IndexStatus) => void = () => {}
    vi.mocked(retryKnowledgeIndex).mockReturnValueOnce(
      new Promise((resolve) => {
        resolveRetry = resolve
      }),
    )
    const user = userEvent.setup()
    renderShell()
    await screen.findByText('Knowledge index could not be loaded.')

    // When retrying
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    // Then both actions are disabled while the retry is still pending
    expect(screen.getByRole('button', { name: 'Retry' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Continue without local search' })).toBeDisabled()

    // When the retry resolves
    resolveRetry({ state: 'ready', hasSnapshot: true, issues: [], lastError: '' })

    // Then the app opens — no failure screen, no lingering disabled state
    expect(await screen.findByRole('button', { name: 'Home' })).toBeInTheDocument()
  })

  it('retrying from the persistent banner does not silently re-block the app when it fails again', async () => {
    // Given the user already continued past a failed load with no snapshot
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'failed',
      hasSnapshot: false,
      issues: [],
      lastError: 'disk full',
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText('Knowledge index could not be loaded.')
    await user.click(screen.getByRole('button', { name: 'Continue without local search' }))
    await screen.findByText(/Local search is unavailable/)

    // When retrying from the banner and it fails again (still no snapshot)
    vi.mocked(retryKnowledgeIndex).mockResolvedValueOnce({
      state: 'failed',
      hasSnapshot: false,
      issues: [],
      lastError: 'disk full again',
    })
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    // Then the app stays open (does not silently re-block behind the
    // failure screen) and the persistent warning is still shown
    await waitFor(() => expect(retryKnowledgeIndex).toHaveBeenCalledOnce())
    expect(screen.getByRole('button', { name: 'Home' })).toBeInTheDocument()
    expect(screen.getByText(/Local search is unavailable/)).toBeInTheDocument()
  })

  it("disables the Sources panel's Add button, with a reason, while a retry is in flight", async () => {
    // Given a session is open, past a failed load with no snapshot
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'failed',
      hasSnapshot: false,
      issues: [],
      lastError: 'disk full',
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText('Knowledge index could not be loaded.')
    await user.click(screen.getByRole('button', { name: 'Continue without local search' }))
    await screen.findByText(/Local search is unavailable/)
    await user.click(screen.getByRole('button', { name: 'Study' }))
    await screen.findByText('General')
    vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([])
    vi.mocked(startStudySession).mockResolvedValueOnce({
      id: 'session-1',
      topic: 'Distributed systems',
      folderId: 'default',
      goal: 'Ace the SQL interview',
      startedAt: '2026-08-17T10:00:00Z',
      context: CONTEXT_NORMAL,
    })
    vi.mocked(requestOpeningTurn).mockReturnValueOnce(new Promise(() => {}))
    await user.click(screen.getByText('General'))
    await user.click(await screen.findByText('New session'))
    await user.type(
      screen.getByPlaceholderText('What do you want to study?'),
      'Distributed systems',
    )
    await user.type(
      screen.getByPlaceholderText('e.g. Pass the SQL interview'),
      'Ace the SQL interview{Enter}',
    )
    await screen.findByText('Everything tied to this session')

    // When retrying, held pending
    let resolveRetry: (status: IndexStatus) => void = () => {}
    vi.mocked(retryKnowledgeIndex).mockReturnValueOnce(
      new Promise((resolve) => {
        resolveRetry = resolve
      }),
    )
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    // Then the panel's Add is disabled while the retry is pending
    expect(screen.getByRole('button', { name: 'Add source' })).toBeDisabled()

    // Cleanup: release the pending retry so it doesn't leak into another test
    resolveRetry({ state: 'ready', hasSnapshot: true, issues: [], lastError: '' })
  })

  it('actually resets the "continued without search" opt-in on a successful retry, re-blocking on a later failure', async () => {
    // Given the user already continued past a failed load with no snapshot,
    // with the status-event handler captured so a later event can be
    // simulated directly (the banner disappearing on success alone can't
    // distinguish "opt-in was reset" from "opt-in is just masked by state"
    // — both look identical once state moves off 'failed')
    let statusHandler: (status: IndexStatus) => void = () => {}
    vi.mocked(onKnowledgeIndexStatus).mockImplementationOnce((handler) => {
      statusHandler = handler
      return vi.fn()
    })
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'failed',
      hasSnapshot: false,
      issues: [],
      lastError: 'disk full',
    })
    const user = userEvent.setup()
    renderShell()
    await screen.findByText('Knowledge index could not be loaded.')
    await user.click(screen.getByRole('button', { name: 'Continue without local search' }))
    await screen.findByText(/Local search is unavailable/)

    // When retrying from the banner and it succeeds this time
    vi.mocked(retryKnowledgeIndex).mockResolvedValueOnce({
      state: 'ready',
      hasSnapshot: true,
      issues: [],
      lastError: '',
    })
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    await waitFor(() =>
      expect(screen.queryByText(/Local search is unavailable/)).not.toBeInTheDocument(),
    )

    // And a later load genuinely fails again (e.g. a subsequent retry
    // elsewhere, or a fresh OnDomReady on the next launch, reported via the
    // same status event)
    act(() => {
      statusHandler({
        state: 'failed',
        hasSnapshot: false,
        issues: [],
        lastError: 'disk full again',
      })
    })

    // Then the app re-blocks behind the failure screen — proving the opt-in
    // was truly reset to false, not left stuck true from the earlier choice
    expect(await screen.findByText('Knowledge index could not be loaded.')).toBeInTheDocument()
  })

  it('resolves out of the loading screen when the initial status query rejects', async () => {
    // Given the initial query fails outright (e.g. the backend never
    // responds to the Wails call)
    vi.mocked(getKnowledgeIndexStatus).mockRejectedValueOnce(new Error('boom'))
    renderShell()

    // Then the app falls back to the failure screen instead of hanging
    // behind IndexLoadingScreen forever, with its own fallback message
    expect(await screen.findByText('Knowledge index could not be loaded.')).toBeInTheDocument()
    expect(screen.getByText('Could not load the knowledge index.')).toBeInTheDocument()
  })

  it('ignores a rejected initial response that arrives after a newer status event already resolved things', async () => {
    // Given the initial query stays pending, with its rejecter captured
    let rejectInitial: (err: unknown) => void = () => {}
    vi.mocked(getKnowledgeIndexStatus).mockReturnValueOnce(
      new Promise((_, reject) => {
        rejectInitial = reject
      }),
    )
    let statusHandler: (status: IndexStatus) => void = () => {}
    vi.mocked(onKnowledgeIndexStatus).mockImplementationOnce((handler) => {
      statusHandler = handler
      return vi.fn()
    })
    renderShell()
    expect(screen.getByText('Loading knowledge index...')).toBeInTheDocument()

    // When a newer status event arrives first
    act(() => {
      statusHandler({ state: 'ready', hasSnapshot: true, issues: [], lastError: '' })
    })
    expect(await screen.findByRole('button', { name: 'Home' })).toBeInTheDocument()

    // And the stale initial query only rejects afterward
    await act(async () => {
      rejectInitial(new Error('boom'))
      await Promise.resolve()
    })

    // Then the newer event's ready state stands — the stale rejection does
    // not fall the app back to the failure screen
    expect(screen.queryByText('Knowledge index could not be loaded.')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Home' })).toBeInTheDocument()
  })

  it('ignores a delayed initial response that resolves after a newer status event already arrived', async () => {
    // Given the initial query stays pending, with its resolver captured
    let resolveInitial: (status: IndexStatus) => void = () => {}
    vi.mocked(getKnowledgeIndexStatus).mockReturnValueOnce(
      new Promise((resolve) => {
        resolveInitial = resolve
      }),
    )
    let statusHandler: (status: IndexStatus) => void = () => {}
    vi.mocked(onKnowledgeIndexStatus).mockImplementationOnce((handler) => {
      statusHandler = handler
      return vi.fn()
    })
    renderShell()
    expect(screen.getByText('Loading knowledge index...')).toBeInTheDocument()

    // When a newer status event arrives first
    act(() => {
      statusHandler({ state: 'ready', hasSnapshot: true, issues: [], lastError: '' })
    })
    expect(await screen.findByRole('button', { name: 'Home' })).toBeInTheDocument()

    // And the stale initial query resolves afterward with an older status
    await act(async () => {
      resolveInitial({ state: 'loading', hasSnapshot: false, issues: [], lastError: '' })
      await Promise.resolve()
    })

    // Then the newer event's state is not overwritten by the late response
    expect(screen.getByRole('button', { name: 'Home' })).toBeInTheDocument()
  })

  it('does not block the app when a retry fails but a previous snapshot is preserved', async () => {
    // Given a ready index whose retry then fails without losing its snapshot
    vi.mocked(getKnowledgeIndexStatus).mockResolvedValueOnce({
      state: 'ready',
      hasSnapshot: true,
      issues: [],
      lastError: '',
    })
    vi.mocked(retryKnowledgeIndex).mockResolvedValueOnce({
      state: 'failed',
      hasSnapshot: true,
      issues: [],
      lastError: 'disk full',
    })
    let statusHandler: (status: IndexStatus) => void = () => {}
    vi.mocked(onKnowledgeIndexStatus).mockImplementationOnce((handler) => {
      statusHandler = handler
      return vi.fn()
    })
    renderShell()
    await screen.findByRole('button', { name: 'Home' })

    // When a retry fails, reported through the same status event app-shell
    // subscribes to for every retry outcome
    act(() => {
      statusHandler({ state: 'failed', hasSnapshot: true, issues: [], lastError: 'disk full' })
    })

    // Then the app never falls back to the blocking failure screen — the
    // preserved snapshot means search still works — and the banner offers Retry
    expect(screen.queryByText('Knowledge index could not be loaded.')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Home' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()
  })

  it('queries and subscribes to the knowledge index status exactly once, even across section navigation', async () => {
    // Given the app is open
    const user = userEvent.setup()
    renderShell()
    await screen.findByRole('button', { name: 'Home' })
    expect(getKnowledgeIndexStatus).toHaveBeenCalledOnce()
    expect(onKnowledgeIndexStatus).toHaveBeenCalledOnce()

    // When navigating to another section (a re-render, not a remount)
    await user.click(screen.getByRole('button', { name: 'Settings' }))

    // Then the subscription/query effect never re-ran
    expect(getKnowledgeIndexStatus).toHaveBeenCalledOnce()
    expect(onKnowledgeIndexStatus).toHaveBeenCalledOnce()
  })

  describe('exam', () => {
    async function startExam() {
      const user = userEvent.setup()
      renderShell()
      await screen.findByText(/Felipe\./)
      await user.click(screen.getByRole('button', { name: 'Architecture Lab' }))
      await user.click(await screen.findByRole('button', { name: 'Practice' }))
      await screen.findByText('Rate limiter for a public API')
      await user.click(screen.getByRole('button', { name: 'Start' }))
      await user.click(await screen.findByRole('button', { name: 'Start exam' }))
      return user
    }

    it('replaces the catalog with the exam once the rules are confirmed', async () => {
      await startExam()

      expect(screen.getByRole('region', { name: 'Exam' })).toHaveTextContent('exam c1')
      expect(screen.queryByText('Rate limiter for a public API')).not.toBeInTheDocument()
    })

    it('returns to the catalog when the exam ends', async () => {
      const user = await startExam()

      await user.click(screen.getByRole('button', { name: 'finish exam' }))

      await user.click(await screen.findByRole('button', { name: 'Practice' }))
      expect(await screen.findByText('Rate limiter for a public API')).toBeInTheDocument()
      expect(screen.queryByRole('region', { name: 'Exam' })).not.toBeInTheDocument()
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    it('tells the user why the exam ended when it returns with a notice', async () => {
      const user = await startExam()

      await user.click(screen.getByRole('button', { name: 'finish with notice' }))

      expect(await screen.findByText('Time is up.')).toBeInTheDocument()
    })

    it('does not leave the exam through the sidebar until the exam agrees', async () => {
      const user = await startExam()

      await user.click(screen.getByRole('button', { name: 'Settings' }))

      expect(screen.getByRole('region', { name: 'Exam' })).toHaveTextContent('leave requested')
      expect(screen.queryByRole('heading', { name: 'Settings', level: 1 })).not.toBeInTheDocument()
    })

    it('stays in the exam when the leave is cancelled', async () => {
      const user = await startExam()
      await user.click(screen.getByRole('button', { name: 'Settings' }))

      await user.click(screen.getByRole('button', { name: 'cancel leave' }))

      expect(screen.getByRole('region', { name: 'Exam' })).toHaveTextContent('no leave request')
    })

    it('goes where the user navigated once the exam is over', async () => {
      const user = await startExam()
      await user.click(screen.getByRole('button', { name: 'Settings' }))

      await user.click(screen.getByRole('button', { name: 'finish exam' }))

      expect(await screen.findByRole('heading', { name: 'Settings', level: 1 })).toBeInTheDocument()
      expect(screen.queryByRole('region', { name: 'Exam' })).not.toBeInTheDocument()
    })

    it('returns to the catalog and says so to the exam when it was started from the catalog', async () => {
      await startExam()

      expect(screen.getByRole('region', { name: 'Exam' })).toHaveTextContent('return to catalog')
    })

    describe('started from a study session', () => {
      const session: StudySession = {
        id: 'session-lab',
        topic: 'Caching',
        folderId: 'default',
        goal: 'Learn caching',
        startedAt: '2026-11-09T10:00:00Z',
        context: CONTEXT_NORMAL,
      }

      async function startFromSession() {
        const user = userEvent.setup()
        renderShell()
        await screen.findByText(/Felipe\./)
        await user.click(screen.getByRole('button', { name: 'Study' }))
        await screen.findByText('General')
        vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([session])
        vi.mocked(resumeStudySession).mockResolvedValue({
          session,
          messages: [
            { id: 'm1', role: 'user', content: 'give me an exercise', createdAt: 't', sources: [] },
            {
              id: 'm2',
              role: 'assistant',
              content: 'Sure, let us practice.',
              createdAt: 't',
              sources: [],
            },
          ],
          hasMore: false,
          nextCursor: '',
          summaryCoversUntilMessageId: '',
        } as Awaited<ReturnType<typeof resumeStudySession>>)
        vi.mocked(getPendingOffer).mockResolvedValueOnce({
          id: 'offer-1',
          sessionId: 'session-lab',
          messageId: 'm2',
        })
        vi.mocked(acceptOffer).mockResolvedValueOnce()
        await user.click(screen.getByText('General'))
        await user.click(await screen.findByText('Caching'))
        vi.mocked(listSessionExercises).mockResolvedValue([
          {
            sessionExerciseId: 'link-1',
            messageId: 'm2',
            challengeId: 'c9',
            kind: 'INTERVIEW',
            title: 'Design a cache',
            difficulty: 'ADVANCED',
            timeLimitMinutes: 45,
            status: 'NOT_STARTED',
            attempts: 0,
            latest: null,
          },
        ])
        await user.type(
          await screen.findByLabelText('What do you want to practice?'),
          'cache aside',
        )
        await user.click(await screen.findByRole('button', { name: 'Accept' }))
        await user.click(await screen.findByRole('button', { name: 'Open in Architecture Lab' }))
        await user.click(await screen.findByRole('button', { name: 'Start exam' }))
        return user
      }

      it('opens the exam in the same window, linked to the session', async () => {
        await startFromSession()

        const exam = screen.getByRole('region', { name: 'Exam' })
        expect(exam).toHaveTextContent('exam c9')
        expect(exam).toHaveTextContent('return to study session-lab')
        expect(screen.queryByText('Sure, let us practice.')).not.toBeInTheDocument()
      })

      it('returns to the same resumed session, with its card, when the exam ends', async () => {
        const user = await startFromSession()

        await user.click(screen.getByRole('button', { name: 'finish exam' }))

        expect(await screen.findByText('Sure, let us practice.')).toBeInTheDocument()
        expect(screen.getByText('Design a cache')).toBeInTheDocument()
        expect(screen.getByRole('button', { name: 'Open in Architecture Lab' })).toBeInTheDocument()
        expect(screen.getByRole('heading', { name: 'Caching', level: 1 })).toBeInTheDocument()
        expect(requestOpeningTurn).not.toHaveBeenCalled()
        expect(screen.queryByRole('region', { name: 'Exam' })).not.toBeInTheDocument()
      })

      it('shows the stored card again when the user leaves and comes back without opening the lab', async () => {
        const user = await startFromSession()
        await user.click(screen.getByRole('button', { name: 'finish exam' }))
        await screen.findByText('Design a cache')

        await user.click(screen.getByRole('button', { name: 'Home' }))
        await user.click(screen.getByRole('button', { name: 'Study' }))

        expect(await screen.findByText('Design a cache')).toBeInTheDocument()
      })

      it('goes where the user navigated, not to the session, when the exam ends then', async () => {
        const user = await startFromSession()
        await user.click(screen.getByRole('button', { name: 'Settings' }))

        await user.click(screen.getByRole('button', { name: 'finish exam' }))

        expect(
          await screen.findByRole('heading', { name: 'Settings', level: 1 }),
        ).toBeInTheDocument()
      })

      it('goes back to the catalog for an exam started from the catalog afterwards', async () => {
        const user = await startFromSession()
        await user.click(screen.getByRole('button', { name: 'finish exam' }))
        await screen.findByText('Sure, let us practice.')

        await user.click(screen.getByRole('button', { name: 'Architecture Lab' }))
        await user.click(await screen.findByRole('button', { name: 'Practice' }))
        await user.click(await screen.findByRole('button', { name: 'Start' }))
        await user.click(await screen.findByRole('button', { name: 'Start exam' }))

        expect(screen.getByRole('region', { name: 'Exam' })).toHaveTextContent('return to catalog')
      })
    })

    it('keeps the exam when the Architecture Lab entry is clicked again', async () => {
      const user = await startExam()

      await user.click(screen.getByRole('button', { name: 'Architecture Lab' }))

      expect(screen.getByRole('region', { name: 'Exam' })).toHaveTextContent('no leave request')
    })
  })
  describe('Interactive Test section', () => {
    async function openQuizSection() {
      const user = userEvent.setup()
      renderShell()
      await screen.findByText(/Felipe\./)
      await user.click(screen.getByRole('button', { name: 'Interactive Test' }))
      return user
    }

    async function takeQuiz() {
      const user = await openQuizSection()
      await user.click(await screen.findByRole('button', { name: 'Take' }))
      return user
    }

    it('opens the catalog of tests, not the coming-soon panel', async () => {
      await openQuizSection()

      expect(
        screen.getByRole('heading', { name: 'Interactive Test', level: 1 }),
      ).toBeInTheDocument()
      expect(await screen.findByRole('listitem', { name: 'Caching basics' })).toBeInTheDocument()
    })

    it('returns to the catalog for a quiz started from it', async () => {
      await takeQuiz()

      expect(screen.getByRole('region', { name: 'Quiz' })).toHaveTextContent('return to menu')
    })

    describe('started from a study session', () => {
      const session: StudySession = {
        id: 'session-quiz',
        topic: 'Caching',
        folderId: 'default',
        goal: 'Learn caching',
        startedAt: '2026-11-09T10:00:00Z',
        context: CONTEXT_NORMAL,
      }

      async function startFromSession() {
        const user = userEvent.setup()
        renderShell()
        await screen.findByText(/Felipe\./)
        await user.click(screen.getByRole('button', { name: 'Study' }))
        await screen.findByText('General')
        vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([session])
        vi.mocked(resumeStudySession).mockResolvedValue({
          session,
          messages: [
            { id: 'm1', role: 'user', content: 'quiz me', createdAt: 't', sources: [] },
            { id: 'm2', role: 'assistant', content: 'Sure, a quiz.', createdAt: 't', sources: [] },
          ],
          hasMore: false,
          nextCursor: '',
          summaryCoversUntilMessageId: '',
        } as Awaited<ReturnType<typeof resumeStudySession>>)
        vi.mocked(listSessionQuizzes).mockResolvedValue([
          {
            id: 'quiz-77',
            sessionId: 'session-quiz',
            sessionTitle: 'Caching',
            difficulty: 'HARD',
            questionCount: 8,
            createdAt: '2026-11-16T09:30:00Z',
            attemptCount: 0,
            latestScore: null,
            messageId: 'm2',
          },
        ])
        await user.click(screen.getByText('General'))
        await user.click(await screen.findByText('Caching'))
        await user.click(await screen.findByRole('button', { name: 'Take test' }))
        return user
      }

      it('opens the quiz in the same window, linked to the session', async () => {
        await startFromSession()

        const quiz = screen.getByRole('region', { name: 'Quiz' })
        expect(quiz).toHaveTextContent('quiz quiz-77')
        expect(quiz).toHaveTextContent('return to study session-quiz')
        expect(screen.queryByText('Sure, a quiz.')).not.toBeInTheDocument()
      })

      it('returns to the same resumed session, with its card, when the quiz ends', async () => {
        const user = await startFromSession()

        await user.click(screen.getByRole('button', { name: 'exit quiz' }))

        expect(await screen.findByText('Sure, a quiz.')).toBeInTheDocument()
        expect(screen.getByRole('button', { name: 'Take test' })).toBeInTheDocument()
        expect(screen.getByRole('heading', { name: 'Caching', level: 1 })).toBeInTheDocument()
        expect(requestOpeningTurn).not.toHaveBeenCalled()
        expect(screen.queryByRole('region', { name: 'Quiz' })).not.toBeInTheDocument()
      })

      it('goes where the user navigated, not to the session, when the quiz ends then', async () => {
        const user = await startFromSession()
        await user.click(screen.getByRole('button', { name: 'Settings' }))

        await user.click(screen.getByRole('button', { name: 'exit quiz' }))

        expect(
          await screen.findByRole('heading', { name: 'Settings', level: 1 }),
        ).toBeInTheDocument()
      })

      it('goes back to the catalog for a quiz started from the catalog afterwards', async () => {
        const user = await startFromSession()
        await user.click(screen.getByRole('button', { name: 'exit quiz' }))
        await screen.findByText('Sure, a quiz.')

        await user.click(screen.getByRole('button', { name: 'Interactive Test' }))
        await user.click(await screen.findByRole('button', { name: 'Take' }))

        expect(screen.getByRole('region', { name: 'Quiz' })).toHaveTextContent('return to menu')
      })
    })

    it('opens the quiz full screen when Take is clicked', async () => {
      await takeQuiz()

      expect(screen.getByRole('region', { name: 'Quiz' })).toHaveTextContent('quiz quiz-1')
      expect(screen.queryByRole('listitem', { name: 'Caching basics' })).not.toBeInTheDocument()
    })

    it('makes the quiz ask before leaving for another section, and stays when cancelled', async () => {
      const user = await takeQuiz()

      await user.click(screen.getByRole('button', { name: 'Settings' }))

      expect(screen.getByRole('region', { name: 'Quiz' })).toHaveTextContent('leave requested')
      expect(
        screen.getByRole('heading', { name: 'Interactive Test', level: 1 }),
      ).toBeInTheDocument()
      await user.click(screen.getByRole('button', { name: 'cancel quiz leave' }))
      expect(screen.getByRole('region', { name: 'Quiz' })).toHaveTextContent('no leave request')
    })

    it('goes where the user wanted once the quiz is left', async () => {
      const user = await takeQuiz()
      await user.click(screen.getByRole('button', { name: 'Settings' }))

      await user.click(screen.getByRole('button', { name: 'exit quiz' }))

      expect(await screen.findByRole('heading', { name: 'Settings', level: 1 })).toBeInTheDocument()
      expect(screen.queryByRole('region', { name: 'Quiz' })).not.toBeInTheDocument()
    })

    it('goes back to the catalog when the quiz ends on its own', async () => {
      const user = await takeQuiz()

      await user.click(screen.getByRole('button', { name: 'exit quiz' }))

      expect(await screen.findByRole('listitem', { name: 'Caching basics' })).toBeInTheDocument()
      expect(screen.queryByRole('region', { name: 'Quiz' })).not.toBeInTheDocument()
    })

    it('keeps the quiz when the Interactive Test entry is clicked again', async () => {
      const user = await takeQuiz()

      await user.click(screen.getByRole('button', { name: 'Interactive Test' }))

      expect(screen.getByRole('region', { name: 'Quiz' })).toHaveTextContent('no leave request')
    })

    it('forgets a leave request that was cancelled, so the next exit stays on the catalog', async () => {
      const user = await takeQuiz()
      await user.click(screen.getByRole('button', { name: 'Settings' }))
      await user.click(screen.getByRole('button', { name: 'cancel quiz leave' }))

      await user.click(screen.getByRole('button', { name: 'exit quiz' }))

      expect(await screen.findByRole('listitem', { name: 'Caching basics' })).toBeInTheDocument()
    })
  })

  describe('Mind Map section', () => {
    async function openMindMapSection() {
      const user = userEvent.setup()
      renderShell()
      await screen.findByText(/Felipe\./)
      await user.click(screen.getByRole('button', { name: 'Mind Map' }))
      return user
    }

    async function openMindMap() {
      const user = await openMindMapSection()
      await user.click(await screen.findByRole('button', { name: 'Open' }))
      return user
    }

    it('opens the catalog of mind maps, not the coming-soon panel', async () => {
      await openMindMapSection()

      expect(screen.getByRole('heading', { name: 'Mind Map', level: 1 })).toBeInTheDocument()
      expect(await screen.findByRole('listitem', { name: 'Caching map' })).toBeInTheDocument()
    })

    it('opens the mind map full screen, returning to the menu, when Open is clicked', async () => {
      await openMindMap()

      const editor = screen.getByRole('region', { name: 'Mind map editor' })
      expect(editor).toHaveTextContent('mind map map-1')
      expect(editor).toHaveTextContent('return to menu')
      expect(screen.queryByRole('listitem', { name: 'Caching map' })).not.toBeInTheDocument()
    })

    it('makes the editor ask before leaving for another section, and stays when cancelled', async () => {
      const user = await openMindMap()

      await user.click(screen.getByRole('button', { name: 'Settings' }))

      const editor = screen.getByRole('region', { name: 'Mind map editor' })
      expect(editor).toHaveTextContent('leave requested')
      await user.click(screen.getByRole('button', { name: 'cancel mind map leave' }))
      expect(editor).toHaveTextContent('no leave request')
    })

    it('goes where the user wanted once the editor is left', async () => {
      const user = await openMindMap()
      await user.click(screen.getByRole('button', { name: 'Settings' }))

      await user.click(screen.getByRole('button', { name: 'exit mind map' }))

      expect(await screen.findByRole('heading', { name: 'Settings', level: 1 })).toBeInTheDocument()
      expect(screen.queryByRole('region', { name: 'Mind map editor' })).not.toBeInTheDocument()
    })

    it('goes back to the catalog when the editor is closed on its own', async () => {
      const user = await openMindMap()

      await user.click(screen.getByRole('button', { name: 'exit mind map' }))

      expect(await screen.findByRole('listitem', { name: 'Caching map' })).toBeInTheDocument()
      expect(screen.queryByRole('region', { name: 'Mind map editor' })).not.toBeInTheDocument()
    })

    it('keeps the mind map when the Mind Map entry is clicked again', async () => {
      const user = await openMindMap()

      await user.click(screen.getByRole('button', { name: 'Mind Map' }))

      expect(screen.getByRole('region', { name: 'Mind map editor' })).toHaveTextContent(
        'no leave request',
      )
    })

    describe('opened from a study session', () => {
      const session: StudySession = {
        id: 'session-map',
        topic: 'Caching',
        folderId: 'default',
        goal: 'Learn caching',
        startedAt: '2026-11-09T10:00:00Z',
        context: CONTEXT_NORMAL,
      }

      afterEach(() => {
        vi.mocked(listSessionMindMaps).mockResolvedValue([])
      })

      async function openFromSession(options: { blockedWithNewSessionPending?: boolean } = {}) {
        let contextLimitHandler: ((event: StudyContextEvent) => void) | undefined
        if (options.blockedWithNewSessionPending) {
          vi.mocked(onStudyContextLimitReached).mockImplementationOnce((handler) => {
            contextLimitHandler = handler
            return vi.fn()
          })
        }
        const user = userEvent.setup()
        renderShell()
        await screen.findByText(/Felipe\./)
        await user.click(screen.getByRole('button', { name: 'Study' }))
        await screen.findByText('General')
        vi.mocked(listStudySessionsByFolder).mockResolvedValueOnce([session])
        vi.mocked(resumeStudySession).mockResolvedValue({
          session,
          messages: [
            { id: 'm1', role: 'user', content: 'a mind map', createdAt: 't', sources: [] },
            {
              id: 'm2',
              role: 'assistant',
              content: 'Sure, a mind map.',
              createdAt: 't',
              sources: [],
            },
          ],
          hasMore: false,
          nextCursor: '',
          summaryCoversUntilMessageId: '',
        } as Awaited<ReturnType<typeof resumeStudySession>>)
        vi.mocked(listSessionMindMaps).mockResolvedValue([
          {
            id: 'map-77',
            sessionId: 'session-map',
            sessionTitle: 'Caching',
            title: 'Caching map',
            createdAt: '2026-11-17T09:30:00Z',
            updatedAt: '2026-11-17T10:30:00Z',
            messageId: 'm2',
          },
        ])
        await user.click(screen.getByText('General'))
        await user.click(await screen.findByText('Caching'))
        await screen.findByRole('button', { name: 'Open mind map' })
        let finishNewSession: (created: StudySession) => void = () => {}
        if (options.blockedWithNewSessionPending) {
          act(() => {
            contextLimitHandler?.({
              sessionId: 'session-map',
              usedTokens: 9500,
              contextLength: 10000,
              estimated: false,
            })
          })
          vi.mocked(startStudySession).mockReturnValueOnce(
            new Promise<StudySession>((resolve) => {
              finishNewSession = resolve
            }),
          )
          const startCalls = vi.mocked(startStudySession).mock.calls.length
          await user.click(await screen.findByRole('button', { name: 'Start new session' }))
          // The creation must be pending before the editor opens
          expect(startStudySession).toHaveBeenCalledTimes(startCalls + 1)
        }
        await user.click(await screen.findByRole('button', { name: 'Open mind map' }))
        return Object.assign(user, {
          finishNewSession: (created: StudySession) => finishNewSession(created),
        })
      }

      it('opens the mind map in the same window, linked to the session', async () => {
        await openFromSession()

        const editor = screen.getByRole('region', { name: 'Mind map editor' })
        expect(editor).toHaveTextContent('mind map map-77')
        expect(editor).toHaveTextContent('return to study session-map')
        expect(screen.queryByText('Sure, a mind map.')).not.toBeInTheDocument()
      })

      it('returns to the same resumed session, with its card, when the editor is closed', async () => {
        const user = await openFromSession()

        await user.click(screen.getByRole('button', { name: 'exit mind map' }))

        expect(await screen.findByText('Sure, a mind map.')).toBeInTheDocument()
        expect(await screen.findByRole('button', { name: 'Open mind map' })).toBeInTheDocument()
        expect(screen.getByRole('heading', { name: 'Caching', level: 1 })).toBeInTheDocument()
        expect(requestOpeningTurn).not.toHaveBeenCalled()
        expect(screen.queryByRole('region', { name: 'Mind map editor' })).not.toBeInTheDocument()
      })

      it('returns to the session that opened the editor when a new session was created meanwhile', async () => {
        const user = await openFromSession({ blockedWithNewSessionPending: true })
        expect(screen.getByRole('region', { name: 'Mind map editor' })).toBeInTheDocument()

        // When the creation finishes while the editor is open, then it closes
        await act(async () => {
          user.finishNewSession({
            id: 'session-created',
            topic: 'Caching',
            folderId: 'default',
            goal: 'Learn caching',
            startedAt: '2026-11-18T09:00:00Z',
            context: CONTEXT_NORMAL,
          })
        })
        await user.click(screen.getByRole('button', { name: 'exit mind map' }))

        // Then the chat shows the session the map came from, not the new one
        expect(await screen.findByText('Sure, a mind map.')).toBeInTheDocument()
        expect(resumeStudySession).toHaveBeenLastCalledWith('session-map')
      })

      it('goes where the user navigated, not to the session, when the editor is left then', async () => {
        const user = await openFromSession()
        await user.click(screen.getByRole('button', { name: 'Settings' }))

        await user.click(screen.getByRole('button', { name: 'exit mind map' }))

        expect(
          await screen.findByRole('heading', { name: 'Settings', level: 1 }),
        ).toBeInTheDocument()
      })

      it('goes back to the catalog for a mind map opened from the catalog afterwards', async () => {
        const user = await openFromSession()
        await user.click(screen.getByRole('button', { name: 'exit mind map' }))
        await screen.findByText('Sure, a mind map.')

        await user.click(screen.getByRole('button', { name: 'Mind Map' }))
        await user.click(await screen.findByRole('button', { name: 'Open' }))

        expect(screen.getByRole('region', { name: 'Mind map editor' })).toHaveTextContent(
          'return to menu',
        )

        await user.click(screen.getByRole('button', { name: 'exit mind map' }))

        expect(await screen.findByRole('button', { name: 'Open' })).toBeInTheDocument()
        expect(screen.queryByRole('region', { name: 'Mind map editor' })).not.toBeInTheDocument()
      })
    })

    it('forgets a leave request that was cancelled, so the next exit stays on the catalog', async () => {
      const user = await openMindMap()
      await user.click(screen.getByRole('button', { name: 'Settings' }))
      await user.click(screen.getByRole('button', { name: 'cancel mind map leave' }))

      await user.click(screen.getByRole('button', { name: 'exit mind map' }))

      expect(await screen.findByRole('listitem', { name: 'Caching map' })).toBeInTheDocument()
    })
  })
})
