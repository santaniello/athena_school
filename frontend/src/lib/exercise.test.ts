import { setLabLanguage } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  AcceptOffer,
  CancelChallengeGeneration,
  DeclineOffer,
  GetPendingOffer,
  GetProfile,
  DiscardAttempt,
  EvaluateAttempt,
  EvaluateDefense,
  GenerateCanonicalChallenge,
  GenerateChallenge,
  GetAttempt,
  GetAttemptResult,
  GetEvaluation,
  ListAttemptHistory,
  ListCanonicalHistory,
  ListCanonicalProblems,
  RegisterCanonicalProblem,
  DraftCanonicalProblem,
  CanonicalProblemDeletionImpact,
  DeleteCanonicalProblem,
  ExportCanonicalProblems,
  ImportCanonicalProblems,
  ListChallengeCatalog,
  ListChallengeTopics,
  ListHints,
  ListSessionExercises,
  ListSessionsForGeneration,
  NextDefenseQuestion,
  AnswerDefenseQuestion,
  RequestHint,
  StartAttempt,
  SubmitAttempt,
} from '../../wailsjs/go/desktop/App'
import { desktop } from '../../wailsjs/go/models'
import {
  offerPendingMessage,
  acceptOffer,
  toExamToStart,
  declineOffer,
  getOfferProfile,
  getPendingOffer,
  listSessionExercises,
  CHALLENGE_DIFFICULTIES,
  CHALLENGE_KINDS,
  CHALLENGE_STATUSES,
  difficultyLabel,
  statusLabel,
  ATTEMPT_IN_PROGRESS,
  DIAGRAM_CONTENT_TYPE,
  SUBMISSION_TOO_LARGE,
  SUBMISSION_TOO_LATE,
  DONT_KNOW_ANSWER,
  MAX_ANSWER_LENGTH,
  answerDefenseQuestion,
  cancelChallengeGeneration,
  draftCanonicalProblem,
  defenseErrorMessage,
  discardAttempt,
  evaluateDefense,
  nextDefenseQuestion,
  evaluateAttempt,
  evaluationErrorMessage,
  exerciseErrorCode,
  difficultyForExperience,
  exerciseErrorMessage,
  formatSessionDate,
  formatTimeLimit,
  practiceSuggestions,
  kindLabel,
  generateChallenge,
  getAttempt,
  getAttemptResult,
  getEvaluation,
  difficultyStateLabel,
  generateCanonicalChallenge,
  generatedCount,
  listAttemptHistory,
  listCanonicalHistory,
  listCanonicalProblems,
  registerCanonicalProblem,
  canonicalProblemDeletionImpact,
  deleteCanonicalProblem,
  exportCanonicalProblems,
  importCanonicalProblems,
  exerciseErrorField,
  listChallengeCatalog,
  listChallengeTopics,
  listHints,
  listSessionsForGeneration,
  requestHint,
  startAttempt,
  submitAttempt,
} from './exercise'

vi.mock('../../wailsjs/go/desktop/App', () => ({
  AcceptOffer: vi.fn(),
  GenerateCanonicalChallenge: vi.fn(),
  ListCanonicalHistory: vi.fn(),
  ListCanonicalProblems: vi.fn(),
  RegisterCanonicalProblem: vi.fn(),
  DraftCanonicalProblem: vi.fn(),
  CanonicalProblemDeletionImpact: vi.fn(),
  DeleteCanonicalProblem: vi.fn(),
  ExportCanonicalProblems: vi.fn(),
  ImportCanonicalProblems: vi.fn(),
  DeclineOffer: vi.fn(),
  GetPendingOffer: vi.fn(),
  ListSessionExercises: vi.fn(),
  GetProfile: vi.fn(),
  CancelChallengeGeneration: vi.fn(),
  GenerateChallenge: vi.fn(),
  ListChallengeCatalog: vi.fn(),
  ListChallengeTopics: vi.fn(),
  ListSessionsForGeneration: vi.fn(),
  StartAttempt: vi.fn(),
  SubmitAttempt: vi.fn(),
  DiscardAttempt: vi.fn(),
  GetAttempt: vi.fn(),
  EvaluateAttempt: vi.fn(),
  EvaluateDefense: vi.fn(),
  NextDefenseQuestion: vi.fn(),
  AnswerDefenseQuestion: vi.fn(),
  GetEvaluation: vi.fn(),
  GetAttemptResult: vi.fn(),
  ListAttemptHistory: vi.fn(),
  RequestHint: vi.fn(),
  ListHints: vi.fn(),
}))

const item = {
  id: 'c1',
  title: 'Cache',
  topic: 'caching',
  difficulty: 'INTERMEDIATE',
  timeLimitMinutes: 45,
  status: 'COMPLETED',
  attempts: 2,
  bestDiagramScore: 86,
}

describe('exercise bindings', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists the catalog with the filter as the backend expects it', async () => {
    vi.mocked(ListChallengeCatalog).mockResolvedValueOnce(
      desktop.ChallengeCatalogDTO.createFrom({
        total: 3,
        completed: 1,
        inProgress: 1,
        items: [item],
      }),
    )

    const catalog = await listChallengeCatalog({
      query: 'cache',
      status: 'COMPLETED',
      difficulty: 'INTERMEDIATE',
      topic: 'caching',
      kind: 'PRACTICE',
    })

    expect(ListChallengeCatalog).toHaveBeenCalledWith({
      query: 'cache',
      status: 'COMPLETED',
      difficulty: 'INTERMEDIATE',
      topic: 'caching',
      kind: 'PRACTICE',
    })
    expect(catalog).toEqual({ total: 3, completed: 1, inProgress: 1, items: [item] })
  })

  it('sends empty strings for filters that are not set', async () => {
    vi.mocked(ListChallengeCatalog).mockResolvedValueOnce(
      desktop.ChallengeCatalogDTO.createFrom({ total: 0, completed: 0, inProgress: 0, items: [] }),
    )

    await listChallengeCatalog({})

    expect(ListChallengeCatalog).toHaveBeenCalledWith({
      query: '',
      status: '',
      difficulty: '',
      topic: '',
      kind: '',
    })
  })

  it('lists the topics', async () => {
    vi.mocked(ListChallengeTopics).mockResolvedValueOnce(['caching', 'queues'])

    await expect(listChallengeTopics()).resolves.toEqual(['caching', 'queues'])
  })

  it('lists the study sessions a challenge can be generated from', async () => {
    vi.mocked(ListSessionsForGeneration).mockResolvedValueOnce([
      { id: 's1', topic: 'Caching', folderName: 'Backend', startedAt: '2026-11-02T09:30:00Z' },
    ])

    await expect(listSessionsForGeneration()).resolves.toEqual([
      { id: 's1', topic: 'Caching', folderName: 'Backend', startedAt: '2026-11-02T09:30:00Z' },
    ])
  })

  it('generates a practice with its goal and gets it back untimed', async () => {
    vi.mocked(GenerateChallenge).mockResolvedValueOnce({
      id: 'c10',
      kind: 'PRACTICE',
      title: 'Slow price API',
      topic: 'caching',
      difficulty: 'BEGINNER',
      timeLimitMinutes: 0,
    })

    const created = await generateChallenge('s1', 'BEGINNER', 'cache aside')

    expect(GenerateChallenge).toHaveBeenCalledWith('s1', 'BEGINNER', 'cache aside')
    expect(created).toEqual({
      id: 'c10',
      kind: 'PRACTICE',
      title: 'Slow price API',
      topic: 'caching',
      difficulty: 'BEGINNER',
      timeLimitMinutes: 0,
    })
  })

  it('lists the canonical problems with every difficulty state', async () => {
    vi.mocked(ListCanonicalProblems).mockResolvedValueOnce([
      desktop.CanonicalProblemDTO.createFrom({
        id: 'url-shortener',
        name: 'URL shortener',
        summary: 'Short links.',
        level: 'BEGINNER',
        attempts: 2,
        hasHistory: true,
        difficulties: [
          { difficulty: 'BEGINNER', generated: true, challengeId: 'c1', status: 'COMPLETED' },
          { difficulty: 'INTERMEDIATE', generated: false, challengeId: '', status: '' },
        ],
      }),
    ])

    const problems = await listCanonicalProblems()

    expect(problems).toEqual([
      {
        id: 'url-shortener',
        name: 'URL shortener',
        summary: 'Short links.',
        level: 'BEGINNER',
        attempts: 2,
        hasHistory: true,
        difficulties: [
          { difficulty: 'BEGINNER', generated: true, challengeId: 'c1', status: 'COMPLETED' },
          { difficulty: 'INTERMEDIATE', generated: false, challengeId: '', status: '' },
        ],
      },
    ])
    expect(generatedCount(problems[0])).toBe(1)
    expect(difficultyStateLabel(problems[0].difficulties[0])).toBe('Completed')
    expect(difficultyStateLabel(problems[0].difficulties[1])).toBe('Not generated')
  })

  it('registers a canonical problem and returns its id', async () => {
    vi.mocked(RegisterCanonicalProblem).mockResolvedValueOnce({ id: 'p1' })
    const input = {
      nameEn: 'URL shortener',
      namePt: 'Encurtador de URL',
      summaryEn: 'Short links.',
      summaryPt: 'Links curtos.',
      level: 'BEGINNER' as const,
      core: ['Create', 'Redirect'],
      scaleBeginner: 'small',
      scaleIntermediate: 'medium',
      scaleAdvanced: 'large',
    }

    const id = await registerCanonicalProblem(input)

    expect(RegisterCanonicalProblem).toHaveBeenCalledWith(input)
    expect(id).toBe('p1')
  })

  it('drafts a problem and drops a level that is not valid', async () => {
    vi.mocked(DraftCanonicalProblem).mockResolvedValueOnce({
      nameEn: 'X',
      namePt: 'Y',
      summaryEn: '',
      summaryPt: '',
      level: 'EXPERT',
      core: null,
      scaleBeginner: '',
      scaleIntermediate: '',
      scaleAdvanced: '',
      referenceUnread: true,
    } as never)

    const draft = await draftCanonicalProblem('X', 'https://x.test')

    expect(DraftCanonicalProblem).toHaveBeenCalledWith('X', 'https://x.test')
    expect(draft).toMatchObject({ level: '', core: [], referenceUnread: true })
  })

  it('reads what deleting a problem removes and deletes it', async () => {
    vi.mocked(CanonicalProblemDeletionImpact).mockResolvedValueOnce({ challenges: 2, attempts: 4 })
    vi.mocked(DeleteCanonicalProblem).mockResolvedValueOnce()

    const impact = await canonicalProblemDeletionImpact('p1')
    await deleteCanonicalProblem('p1')

    expect(CanonicalProblemDeletionImpact).toHaveBeenCalledWith('p1')
    expect(impact).toEqual({ challenges: 2, attempts: 4 })
    expect(DeleteCanonicalProblem).toHaveBeenCalledWith('p1')
  })

  it('exports the problems and returns the chosen path, empty when cancelled', async () => {
    vi.mocked(ExportCanonicalProblems).mockResolvedValueOnce('/home/me/athena-problems.json')

    const path = await exportCanonicalProblems()

    expect(path).toBe('/home/me/athena-problems.json')
  })

  it('imports a file and returns the report with every item', async () => {
    vi.mocked(ImportCanonicalProblems).mockResolvedValueOnce({
      cancelled: false,
      imported: 1,
      skipped: 1,
      invalid: 0,
      items: [
        { name: 'A', status: 'imported' },
        { name: 'B', status: 'skipped' },
      ],
    } as Awaited<ReturnType<typeof ImportCanonicalProblems>>)

    const report = await importCanonicalProblems()

    expect(report).toEqual({
      cancelled: false,
      imported: 1,
      skipped: 1,
      invalid: 0,
      items: [
        { name: 'A', status: 'imported', reason: '' },
        { name: 'B', status: 'skipped', reason: '' },
      ],
    })
  })

  it('reads the field of a coded error', () => {
    const coded = new Error('{"code":"invalid_canonical_problem","message":"m","field":"core"}')

    expect(exerciseErrorField(coded)).toBe('core')
    expect(exerciseErrorField(new Error('{"code":"internal","message":"m"}'))).toBe('')
    expect(exerciseErrorField(new Error('not json'))).toBe('')
    expect(exerciseErrorField('{"code":"x","field":3}')).toBe('')
  })

  it('explains the canonical problem errors', () => {
    const message = (code: string) => exerciseErrorMessage(new Error(`{"code":"${code}"}`))

    expect(message('canonical_problem_name_taken')).toMatch(/already/i)
    expect(message('canonical_problem_generating')).toMatch(/generated/i)
    expect(message('canonical_problem_not_found')).toMatch(/no longer/i)
  })

  it('gets the canonical challenge of a problem and difficulty', async () => {
    vi.mocked(GenerateCanonicalChallenge).mockResolvedValueOnce({
      id: 'c9',
      kind: 'INTERVIEW',
      title: 'URL shortener',
      topic: 'url shortener',
      difficulty: 'ADVANCED',
      timeLimitMinutes: 60,
    })

    const created = await generateCanonicalChallenge('url-shortener', 'ADVANCED')

    expect(GenerateCanonicalChallenge).toHaveBeenCalledWith('url-shortener', 'ADVANCED')
    expect(created).toEqual({
      id: 'c9',
      kind: 'INTERVIEW',
      title: 'URL shortener',
      topic: 'url shortener',
      difficulty: 'ADVANCED',
      timeLimitMinutes: 60,
    })
  })

  it('lists the history of a canonical problem with the difficulty of each attempt', async () => {
    vi.mocked(ListCanonicalHistory).mockResolvedValueOnce([
      {
        attemptId: 'a1',
        difficulty: 'ADVANCED',
        finishedAt: '2026-11-07T10:00:00Z',
        diagramScore: 85,
        understandingScore: 60,
        outcome: 'FAILED',
      },
    ])

    const items = await listCanonicalHistory('url-shortener')

    expect(ListCanonicalHistory).toHaveBeenCalledWith('url-shortener')
    expect(items).toEqual([
      {
        attemptId: 'a1',
        difficulty: 'ADVANCED',
        finishedAt: '2026-11-07T10:00:00Z',
        diagramScore: 85,
        understandingScore: 60,
        outcome: 'FAILED',
      },
    ])
  })

  it('cancels the generation in flight', async () => {
    vi.mocked(CancelChallengeGeneration).mockResolvedValueOnce()

    await cancelChallengeGeneration()

    expect(CancelChallengeGeneration).toHaveBeenCalledOnce()
  })
})

describe('labels', () => {
  it('names every status the way the catalog shows it', () => {
    expect(CHALLENGE_STATUSES.map(statusLabel)).toEqual([
      'Not started',
      'In progress',
      'Needs improvement',
      'Completed',
    ])
  })

  it('names every difficulty', () => {
    expect(CHALLENGE_DIFFICULTIES.map(difficultyLabel)).toEqual([
      'Beginner',
      'Intermediate',
      'Advanced',
    ])
  })

  it('shows a value it does not know as it came', () => {
    expect(statusLabel('ARCHIVED')).toBe('ARCHIVED')
    expect(difficultyLabel('EXPERT')).toBe('EXPERT')
    expect(kindLabel('QUIZ')).toBe('QUIZ')
  })

  it('follows the profile language', () => {
    setLabLanguage('pt')

    expect(CHALLENGE_STATUSES.map(statusLabel)).toEqual([
      'Não iniciado',
      'Em andamento',
      'Precisa melhorar',
      'Concluído',
    ])
    expect(CHALLENGE_DIFFICULTIES.map(difficultyLabel)).toEqual([
      'Iniciante',
      'Intermediário',
      'Avançado',
    ])
    expect(formatTimeLimit(0)).toBe('Sem limite de tempo')
    expect(exerciseErrorMessage(undefined)).toBe('Algo deu errado. Tente novamente.')
    expect(offerPendingMessage()).toBe('Aceite ou recuse a oferta para continuar a conversa.')
    expect(formatSessionDate('2026-11-02T12:00:00Z')).toBe('2 de nov. de 2026')
  })

  it('falls back to English for a language it does not have', () => {
    setLabLanguage('fr')

    expect(statusLabel('COMPLETED')).toBe('Completed')
  })
})

describe('exerciseErrorCode', () => {
  it('reads the code from the JSON the backend rejects with, as a string or an Error', () => {
    const text = JSON.stringify({ code: 'invalid_generation', message: 'x' })

    expect(exerciseErrorCode(text)).toBe('invalid_generation')
    expect(exerciseErrorCode(new Error(text))).toBe('invalid_generation')
  })

  it('is empty for anything that is not a coded error', () => {
    expect(exerciseErrorCode('plain text')).toBe('')
    expect(exerciseErrorCode(new Error('{"message":"no code"}'))).toBe('')
    expect(exerciseErrorCode('{"code": 7}')).toBe('')
    expect(exerciseErrorCode(undefined)).toBe('')
    expect(exerciseErrorCode('7')).toBe('')
    expect(exerciseErrorCode('null')).toBe('')
    expect(exerciseErrorCode(7)).toBe('')
  })
})

describe('exerciseErrorMessage', () => {
  it('explains an invalid model output and invites a retry', () => {
    expect(exerciseErrorMessage(JSON.stringify({ code: 'invalid_generation' }))).toBe(
      'The generated challenge was not valid. Try again.',
    )
  })

  it('explains a session that no longer exists', () => {
    expect(exerciseErrorMessage(JSON.stringify({ code: 'source_session_not_found' }))).toBe(
      'That study session no longer exists. Pick another one.',
    )
  })

  it('explains that the folder no longer has the Architecture Lab enabled', () => {
    expect(exerciseErrorMessage(JSON.stringify({ code: 'arch_lab_not_enabled' }))).toBe(
      'The Architecture Lab is not enabled for this session’s folder. Enable it in the folder menu.',
    )
  })

  it('explains a generation that is already running', () => {
    expect(exerciseErrorMessage(JSON.stringify({ code: 'generation_in_progress' }))).toBe(
      'A challenge is already being generated.',
    )
  })

  it('explains a file that is not a problem export or has an unknown version', () => {
    expect(exerciseErrorMessage(JSON.stringify({ code: 'invalid_export_file' }))).toBe(
      'This file is not a problem export.',
    )
    expect(exerciseErrorMessage(JSON.stringify({ code: 'unsupported_export_version' }))).toBe(
      'This export file comes from a version of the app that this one cannot read.',
    )
  })

  it('falls back to a generic message for anything else', () => {
    expect(exerciseErrorMessage(JSON.stringify({ code: 'internal' }))).toBe(
      'Something went wrong. Please try again.',
    )
    expect(exerciseErrorMessage(undefined)).toBe('Something went wrong. Please try again.')
  })
})

describe('difficultyForExperience', () => {
  it('preselects the difficulty matching the profile experience level', () => {
    expect(difficultyForExperience('beginner')).toBe('BEGINNER')
    expect(difficultyForExperience('intermediate')).toBe('INTERMEDIATE')
    expect(difficultyForExperience('advanced')).toBe('ADVANCED')
  })

  it('falls back to intermediate for an unknown or missing level', () => {
    expect(difficultyForExperience('guru')).toBe('INTERMEDIATE')
    expect(difficultyForExperience(undefined)).toBe('INTERMEDIATE')
  })
})

describe('formatSessionDate', () => {
  it('writes the day, month and year of the start time', () => {
    expect(formatSessionDate('2026-11-02T12:00:00Z')).toBe('Nov 2, 2026')
  })
})

const attemptDto = desktop.AttemptDTO.createFrom({
  id: 'a1',
  challengeId: 'c1',
  challengeTitle: 'Cache',
  challengeTopic: 'caching',
  state: 'IN_PROGRESS',
  deadline: '2026-11-01T10:45:00Z',
  statement: {
    scenario: 'A link service.',
    functionalRequirements: ['Shorten a URL'],
    nonFunctionalRequirements: ['p99 under 100 ms'],
    constraints: ['No new database'],
    objectives: ['Cut read load'],
    starterDiagram: '<mxGraphModel/>',
  },
  criteria: [
    {
      key: 'architecture',
      name: 'Overall architecture',
      description: 'Coherent.',
      weight: 20,
      mandatory: true,
      levels: ['0', '1', '2', '3', '4'],
    },
  ],
})

const attempt = {
  id: 'a1',
  challengeId: 'c1',
  title: 'Cache',
  topic: 'caching',
  deadline: '2026-11-01T10:45:00Z',
  starterDiagram: '<mxGraphModel/>',
  statement: {
    scenario: 'A link service.',
    functionalRequirements: ['Shorten a URL'],
    nonFunctionalRequirements: ['p99 under 100 ms'],
    constraints: ['No new database'],
    objectives: ['Cut read load'],
  },
  criteria: [
    {
      id: 'architecture',
      name: 'Overall architecture',
      description: 'Coherent.',
      weight: 20,
      mandatory: true,
    },
  ],
}

describe('attempt bindings', () => {
  beforeEach(() => vi.clearAllMocks())

  it('starts a standalone attempt and maps it to what the exam screen needs', async () => {
    vi.mocked(StartAttempt).mockResolvedValueOnce(attemptDto)

    const started = await startAttempt('c1', false)

    expect(StartAttempt).toHaveBeenCalledWith('c1', '', false)
    expect(started).toEqual(attempt)
  })

  it('asks the backend to discard the running attempt only when told to', async () => {
    vi.mocked(StartAttempt).mockResolvedValueOnce(attemptDto)

    await startAttempt('c1', true)

    expect(StartAttempt).toHaveBeenCalledWith('c1', '', true)
  })

  it('links the attempt to a study session when one is given', async () => {
    vi.mocked(StartAttempt).mockResolvedValueOnce(attemptDto)

    await startAttempt('c1', false, 's1')

    expect(StartAttempt).toHaveBeenCalledWith('c1', 's1', false)
  })

  it('submits the diagram XML as drawio-xml', async () => {
    vi.mocked(SubmitAttempt).mockResolvedValueOnce(attemptDto)

    await submitAttempt('a1', '<mxGraphModel/>')

    expect(DIAGRAM_CONTENT_TYPE).toBe('drawio-xml')
    expect(SubmitAttempt).toHaveBeenCalledWith('a1', 'drawio-xml', '<mxGraphModel/>')
  })

  it('discards an attempt', async () => {
    vi.mocked(DiscardAttempt).mockResolvedValueOnce()

    await discardAttempt('a1')

    expect(DiscardAttempt).toHaveBeenCalledWith('a1')
  })

  it('reads an attempt', async () => {
    vi.mocked(GetAttempt).mockResolvedValueOnce(attemptDto)

    expect(await getAttempt('a1')).toEqual(attempt)
    expect(GetAttempt).toHaveBeenCalledWith('a1')
  })

  it('names the codes the exam screen switches on', () => {
    expect(ATTEMPT_IN_PROGRESS).toBe('attempt_in_progress')
    expect(SUBMISSION_TOO_LATE).toBe('submission_too_late')
    expect(SUBMISSION_TOO_LARGE).toBe('submission_too_large')
  })

  it('explains a diagram that is too large', () => {
    expect(exerciseErrorMessage(JSON.stringify({ code: 'submission_too_large' }))).toBe(
      'The diagram is too large to submit. Remove some elements.',
    )
  })

  it('explains a submission that arrived after the time was over', () => {
    expect(exerciseErrorMessage(JSON.stringify({ code: 'submission_too_late' }))).toBe(
      'The time was over and the exam could not be submitted.',
    )
  })
})

describe('hint bindings', () => {
  beforeEach(() => vi.clearAllMocks())

  const hintDto = (id: string, content: string) =>
    new desktop.HintDTO({
      id,
      attemptId: 'a1',
      position: 1,
      content,
      createdAt: '2026-11-07T09:15:00Z',
    })

  it('asks for a hint with the attempt and the board XML and maps it to a message', async () => {
    vi.mocked(RequestHint).mockResolvedValueOnce(hintDto('h1', 'What if the cache is down?'))

    const hint = await requestHint('a1', '<mxGraphModel/>')

    expect(RequestHint).toHaveBeenCalledExactlyOnceWith('a1', '<mxGraphModel/>')
    expect(hint).toEqual({ id: 'h1', text: 'What if the cache is down?' })
  })

  it('lists the hints already given, in order', async () => {
    vi.mocked(ListHints).mockResolvedValueOnce([hintDto('h1', 'first'), hintDto('h2', 'second')])

    const hints = await listHints('a1')

    expect(ListHints).toHaveBeenCalledExactlyOnceWith('a1')
    expect(hints).toEqual([
      { id: 'h1', text: 'first' },
      { id: 'h2', text: 'second' },
    ])
  })
})

describe('evaluation bindings', () => {
  beforeEach(() => vi.clearAllMocks())

  const dto = () =>
    desktop.EvaluationDTO.createFrom({
      attemptId: 'a1',
      model: 'vendor/model-x',
      score: 72,
      summary: 'Solid.',
      strengths: ['API'],
      gaps: ['No failover'],
      recommendations: ['Add replicas'],
      results: [
        {
          criterionKey: 'scalability',
          criterionName: 'Scalability',
          level: 3,
          justification: 'Cache shown.',
          evidence: 'API -> Cache',
          insufficientEvidence: false,
        },
        {
          criterionKey: 'resilience',
          criterionName: 'Resilience',
          level: 0,
          justification: 'Not shown.',
          evidence: '',
          insufficientEvidence: true,
        },
      ],
      createdAt: '2026-11-07T10:00:00Z',
    })

  const expected = {
    score: 72,
    summary: 'Solid.',
    strengths: ['API'],
    gaps: ['No failover'],
    recommendations: ['Add replicas'],
    results: [
      {
        key: 'scalability',
        name: 'Scalability',
        level: 3,
        justification: 'Cache shown.',
        evidence: 'API -> Cache',
        insufficientEvidence: false,
      },
      {
        key: 'resilience',
        name: 'Resilience',
        level: 0,
        justification: 'Not shown.',
        evidence: '',
        insufficientEvidence: true,
      },
    ],
  }

  it('evaluates the attempt and maps the result', async () => {
    vi.mocked(EvaluateAttempt).mockResolvedValueOnce(dto())

    const evaluation = await evaluateAttempt('a1')

    expect(EvaluateAttempt).toHaveBeenCalledExactlyOnceWith('a1')
    expect(evaluation).toEqual(expected)
  })

  it('reads the stored evaluation', async () => {
    vi.mocked(GetEvaluation).mockResolvedValueOnce(dto())

    const evaluation = await getEvaluation('a1')

    expect(GetEvaluation).toHaveBeenCalledExactlyOnceWith('a1')
    expect(evaluation).toEqual(expected)
  })

  it.each([
    ['invalid_diagram', 'The diagram could not be read.'],
    ['empty_diagram', 'The diagram is empty.'],
    ['invalid_evaluation', 'The evaluator returned an invalid evaluation.'],
    ['internal', 'The evaluator could not complete the evaluation.'],
    ['', 'The evaluator could not complete the evaluation.'],
  ])('explains an evaluation failure coded %s', (code, message) => {
    expect(evaluationErrorMessage(JSON.stringify({ code }))).toBe(message)
  })
})

describe('defense bindings', () => {
  beforeEach(() => vi.clearAllMocks())

  it('uses the fixed answer the backend recognises and its length limit', () => {
    expect(DONT_KNOW_ANSWER).toBe("I don't know")
    expect(MAX_ANSWER_LENGTH).toBe(4000)
  })

  it('asks for the next question and maps it', async () => {
    vi.mocked(NextDefenseQuestion).mockResolvedValueOnce(
      desktop.DefenseQuestionDTO.createFrom({ position: 2, question: 'Why a cache?', total: 5 }),
    )

    const question = await nextDefenseQuestion('a1')

    expect(NextDefenseQuestion).toHaveBeenCalledExactlyOnceWith('a1')
    expect(question).toEqual({ position: 2, text: 'Why a cache?', total: 5 })
  })

  it.each([true, false])('sends an answer and reports complete=%s', async (complete) => {
    vi.mocked(AnswerDefenseQuestion).mockResolvedValueOnce(
      desktop.DefenseDTO.createFrom({ total: 5, turns: [], complete }),
    )

    const progress = await answerDefenseQuestion('a1', 'To cut reads.')

    expect(AnswerDefenseQuestion).toHaveBeenCalledExactlyOnceWith('a1', 'To cut reads.')
    expect(progress).toEqual({ total: 5, complete })
  })

  it('evaluates the defense and maps the outcome with its reasons', async () => {
    vi.mocked(EvaluateDefense).mockResolvedValueOnce(
      desktop.OutcomeDTO.createFrom({
        result: 'FAILED',
        passScore: 80,
        diagramScore: 85,
        understandingScore: 60,
        reasons: [
          {
            kind: 'UNDERSTANDING_SCORE',
            evaluation: 'UNDERSTANDING',
            criterionKey: '',
            criterionName: '',
          },
          {
            kind: 'MANDATORY_CRITERION',
            evaluation: 'DIAGRAM',
            criterionKey: 'resilience',
            criterionName: 'Resilience',
          },
        ],
      }),
    )

    const outcome = await evaluateDefense('a1')

    expect(EvaluateDefense).toHaveBeenCalledExactlyOnceWith('a1')
    expect(outcome).toEqual({
      result: 'FAILED',
      passScore: 80,
      diagramScore: 85,
      understandingScore: 60,
      reasons: [
        { kind: 'UNDERSTANDING_SCORE', evaluation: 'UNDERSTANDING', criterionName: '' },
        { kind: 'MANDATORY_CRITERION', evaluation: 'DIAGRAM', criterionName: 'Resilience' },
      ],
    })
  })

  it.each([
    ['invalid_answer', 'The answer must be between 1 and 4,000 characters.'],
    ['invalid_evaluation', 'The tutor returned an invalid evaluation.'],
    ['invalid_diagram', 'The diagram could not be read.'],
    ['internal', 'The tutor could not continue the defense.'],
    ['', 'The tutor could not continue the defense.'],
  ])('explains a defense failure coded %s', (code, message) => {
    expect(defenseErrorMessage(JSON.stringify({ code }))).toBe(message)
  })
})

describe('history bindings', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists the finished attempts of a challenge', async () => {
    vi.mocked(ListAttemptHistory).mockResolvedValueOnce([
      desktop.AttemptHistoryItemDTO.createFrom({
        attemptId: 'a2',
        finishedAt: '2026-11-08T10:00:00Z',
        diagramScore: 90,
        understandingScore: 70,
        outcome: 'FAILED',
      }),
    ])

    const items = await listAttemptHistory('c1')

    expect(ListAttemptHistory).toHaveBeenCalledExactlyOnceWith('c1')
    expect(items).toEqual([
      {
        attemptId: 'a2',
        finishedAt: '2026-11-08T10:00:00Z',
        diagramScore: 90,
        understandingScore: 70,
        outcome: 'FAILED',
      },
    ])
  })

  it('reads the full result of a finished attempt', async () => {
    vi.mocked(GetAttemptResult).mockResolvedValueOnce(
      desktop.AttemptResultDTO.createFrom({
        challenge: {
          id: 'c1',
          title: 'Cache',
          topic: 'caching',
          difficulty: 'ADVANCED',
          statement: {
            scenario: 'A link service.',
            functionalRequirements: ['Shorten'],
            nonFunctionalRequirements: ['Fast'],
            constraints: ['No DB'],
            objectives: ['Cut load'],
          },
        },
        attemptId: 'a1',
        startedAt: '2026-11-07T09:30:00Z',
        submittedAt: '2026-11-07T10:00:00Z',
        finishedAt: '2026-11-07T11:00:00Z',
        timeSpentSeconds: 1800,
        submitReason: 'TIME_EXPIRED',
        hintsUsed: 2,
        maxHints: 3,
        outcome: {
          result: 'FAILED',
          passScore: 80,
          diagramScore: 85,
          understandingScore: 60,
          reasons: [
            { kind: 'UNDERSTANDING_SCORE', evaluation: 'UNDERSTANDING', criterionName: '' },
          ],
        },
        diagram: {
          score: 85,
          summary: 'Good.',
          strengths: ['s'],
          gaps: ['g'],
          recommendations: ['r'],
          results: [
            {
              criterionKey: 'architecture',
              criterionName: 'Architecture',
              weight: 60,
              level: 3,
              justification: 'ok',
              evidence: 'box A',
              insufficientEvidence: false,
            },
          ],
        },
        understanding: {
          score: 60,
          summary: '',
          strengths: [],
          gaps: [],
          recommendations: [],
          results: [
            {
              criterionKey: 'architecture',
              criterionName: 'Architecture',
              weight: 60,
              level: 0,
              justification: '',
              evidence: '',
              insufficientEvidence: true,
            },
          ],
        },
        defense: [{ position: 1, question: 'Why?', answer: 'Because.' }],
        submission: '<mxfile/>',
      }),
    )

    const result = await getAttemptResult('a1')

    expect(GetAttemptResult).toHaveBeenCalledExactlyOnceWith('a1')
    expect(result).toEqual({
      challenge: {
        id: 'c1',
        title: 'Cache',
        topic: 'caching',
        difficulty: 'ADVANCED',
        statement: {
          scenario: 'A link service.',
          functionalRequirements: ['Shorten'],
          nonFunctionalRequirements: ['Fast'],
          constraints: ['No DB'],
          objectives: ['Cut load'],
        },
      },
      attemptId: 'a1',
      startedAt: '2026-11-07T09:30:00Z',
      finishedAt: '2026-11-07T11:00:00Z',
      timeSpentSeconds: 1800,
      submitReason: 'TIME_EXPIRED',
      hintsUsed: 2,
      maxHints: 3,
      outcome: {
        result: 'FAILED',
        passScore: 80,
        diagramScore: 85,
        understandingScore: 60,
        reasons: [{ kind: 'UNDERSTANDING_SCORE', evaluation: 'UNDERSTANDING', criterionName: '' }],
      },
      diagram: {
        score: 85,
        summary: 'Good.',
        strengths: ['s'],
        gaps: ['g'],
        recommendations: ['r'],
        results: [
          {
            key: 'architecture',
            name: 'Architecture',
            weight: 60,
            level: 3,
            justification: 'ok',
            evidence: 'box A',
            insufficientEvidence: false,
          },
        ],
      },
      understanding: {
        score: 60,
        summary: '',
        strengths: [],
        gaps: [],
        recommendations: [],
        results: [
          {
            key: 'architecture',
            name: 'Architecture',
            weight: 60,
            level: 0,
            justification: '',
            evidence: '',
            insufficientEvidence: true,
          },
        ],
      },
      defense: [{ position: 1, question: 'Why?', answer: 'Because.' }],
      submission: '<mxfile/>',
    })
  })
})

describe('exercise offer', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reads the pending offer of a session', async () => {
    vi.mocked(GetPendingOffer).mockResolvedValueOnce(
      desktop.ExerciseOfferDTO.createFrom({ id: 'o1', sessionId: 's1', messageId: 'm1' }),
    )

    const offer = await getPendingOffer('s1')

    expect(GetPendingOffer).toHaveBeenCalledWith('s1')
    expect(offer).toEqual({ id: 'o1', sessionId: 's1', messageId: 'm1' })
  })

  it('reports no offer as null', async () => {
    vi.mocked(GetPendingOffer).mockResolvedValueOnce(null as unknown as desktop.ExerciseOfferDTO)

    expect(await getPendingOffer('s1')).toBeNull()
  })

  it('accepts an offer', async () => {
    vi.mocked(AcceptOffer).mockResolvedValueOnce(
      desktop.SessionExerciseDTO.createFrom({ challengeId: 'c1' }),
    )

    await expect(acceptOffer('o1', 'ADVANCED', 'cache aside')).resolves.toBeUndefined()

    expect(AcceptOffer).toHaveBeenCalledWith('o1', 'ADVANCED', 'cache aside')
  })

  it('declines an offer', async () => {
    vi.mocked(DeclineOffer).mockResolvedValueOnce()

    await declineOffer('o1')

    expect(DeclineOffer).toHaveBeenCalledWith('o1')
  })

  it('reads the starting difficulty from the profile', async () => {
    vi.mocked(GetProfile).mockResolvedValueOnce(
      desktop.UserProfileInput.createFrom({ assistantLanguage: 'pt', experienceLevel: 'beginner' }),
    )
    expect(await getOfferProfile()).toEqual({ difficulty: 'BEGINNER' })
  })

  it('falls back to Intermediate when the profile cannot be read', async () => {
    vi.mocked(GetProfile).mockRejectedValueOnce(new Error('boom'))
    expect(await getOfferProfile()).toEqual({ difficulty: 'INTERMEDIATE' })
  })

  it('explains a vanished offer and keeps the pending message', () => {
    expect(exerciseErrorMessage(new Error('{"code":"offer_not_found","message":"x"}'))).toBe(
      'This exercise offer is no longer available.',
    )
    expect(offerPendingMessage()).toBe('Accept or decline the offer to keep chatting.')
  })
})

describe('toExamToStart', () => {
  it('takes what the rules dialog and the exam need from the card of a session exercise', () => {
    expect(
      toExamToStart({
        sessionExerciseId: 'l1',
        messageId: 'm1',
        challengeId: 'c9',
        kind: 'INTERVIEW',
        title: 'Design a cache',
        difficulty: 'ADVANCED',
        timeLimitMinutes: 45,
        status: 'NOT_STARTED',
        attempts: 0,
        latest: null,
      }),
    ).toEqual({ id: 'c9', title: 'Design a cache', difficulty: 'ADVANCED', timeLimitMinutes: 45 })
  })
})

describe('listSessionExercises', () => {
  beforeEach(() => vi.clearAllMocks())

  it('maps each card, with and without a latest result', async () => {
    vi.mocked(ListSessionExercises).mockResolvedValueOnce([
      desktop.SessionExerciseCardDTO.createFrom({
        sessionExerciseId: 'l1',
        messageId: 'm1',
        challengeId: 'c1',
        kind: 'INTERVIEW',
        title: 'Design a feed',
        difficulty: 'ADVANCED',
        timeLimitMinutes: 60,
        status: 'COMPLETED',
        attempts: 2,
        latest: { outcome: 'FAILED', diagramScore: 40, understandingScore: 55 },
      }),
      desktop.SessionExerciseCardDTO.createFrom({
        sessionExerciseId: 'l2',
        messageId: 'm2',
        challengeId: 'c2',
        kind: 'PRACTICE',
        title: 'Second',
        difficulty: 'BEGINNER',
        timeLimitMinutes: 0,
        status: 'NOT_STARTED',
        attempts: 0,
        latest: null,
      }),
    ])

    const cards = await listSessionExercises('s1')

    expect(ListSessionExercises).toHaveBeenCalledWith('s1')
    expect(cards).toEqual([
      {
        sessionExerciseId: 'l1',
        messageId: 'm1',
        challengeId: 'c1',
        kind: 'INTERVIEW',
        title: 'Design a feed',
        difficulty: 'ADVANCED',
        timeLimitMinutes: 60,
        status: 'COMPLETED',
        attempts: 2,
        latest: { outcome: 'FAILED', diagramScore: 40, understandingScore: 55 },
      },
      {
        sessionExerciseId: 'l2',
        messageId: 'm2',
        challengeId: 'c2',
        kind: 'PRACTICE',
        title: 'Second',
        difficulty: 'BEGINNER',
        timeLimitMinutes: 0,
        status: 'NOT_STARTED',
        attempts: 0,
        latest: null,
      },
    ])
  })

  it('reads a null list as no cards', async () => {
    vi.mocked(ListSessionExercises).mockResolvedValueOnce(
      null as unknown as desktop.SessionExerciseCardDTO[],
    )

    expect(await listSessionExercises('s1')).toEqual([])
  })
})

describe('formatTimeLimit', () => {
  it('says there is no limit for an untimed practice', () => {
    expect(formatTimeLimit(0)).toBe('No time limit')
  })

  it('writes the minutes of a timed exam', () => {
    expect(formatTimeLimit(45)).toBe('45 min')
    expect(formatTimeLimit(1)).toBe('1 min')
  })
})

describe('practiceSuggestions', () => {
  it('suggests the study topic as what to practice', () => {
    expect(practiceSuggestions('  Distributed caching ')).toEqual(['Distributed caching'])
  })

  it('suggests nothing without a topic', () => {
    expect(practiceSuggestions('  ')).toEqual([])
    expect(practiceSuggestions(undefined)).toEqual([])
  })
})

describe('kindLabel', () => {
  it('names both kinds', () => {
    expect(CHALLENGE_KINDS.map(kindLabel)).toEqual(['Interview', 'Practice'])
  })
})
