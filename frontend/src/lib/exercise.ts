import {
  AcceptOffer,
  AnswerDefenseQuestion,
  CancelChallengeGeneration,
  DeclineOffer,
  DiscardAttempt,
  EvaluateAttempt,
  EvaluateDefense,
  GenerateCanonicalChallenge,
  GenerateChallenge,
  GetAttempt,
  GetAttemptResult,
  GetEvaluation,
  GetPendingOffer,
  ListSessionExercises,
  GetProfile,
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
  ListSessionsForGeneration,
  NextDefenseQuestion,
  RequestHint,
  StartAttempt,
  SubmitAttempt,
} from '../../wailsjs/go/desktop/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import type { desktop } from '../../wailsjs/go/models'
import i18n from '@/i18n'
import type { LabCriterion, LabHint, LabStatement } from './lab'

// The Architecture Lab catalog. The frontend only renders what the backend
// returns: statuses and counts are derived there. See
// specs/phases/phase-03-architecture-lab/07-challenge-catalog-ui.md.

export type ChallengeStatus = 'NOT_STARTED' | 'IN_PROGRESS' | 'NEEDS_IMPROVEMENT' | 'COMPLETED'
export type ChallengeDifficulty = 'BEGINNER' | 'INTERMEDIATE' | 'ADVANCED'
// An interview simulates a job interview (broad scenario, timed, full rubric).
// A practice trains one concept the user names (no time limit, lean rubric).
// See specs/phases/phase-03-architecture-lab/18-practice-challenges.md.
export type ChallengeKind = 'INTERVIEW' | 'PRACTICE'

export const CHALLENGE_KINDS: ChallengeKind[] = ['INTERVIEW', 'PRACTICE']

// The labels follow the profile's assistant language (see src/i18n). A value
// the backend sends that is not known here is shown as it came.
export function kindLabel(kind: string): string {
  return CHALLENGE_KINDS.includes(kind as ChallengeKind) ? i18n.t(`kind.${kind}`) : kind
}

// A practice has no time limit, which the backend sends as 0 minutes.
export function formatTimeLimit(minutes: number): string {
  return minutes === 0 ? i18n.t('time.none') : i18n.t('time.minutes', { count: minutes })
}

// What a practice could be about, offered as one-click chips: the topic of the
// study session. No model call.
export function practiceSuggestions(topic: string | undefined): string[] {
  const trimmed = topic?.trim() ?? ''
  return trimmed === '' ? [] : [trimmed]
}

export const CHALLENGE_STATUSES: ChallengeStatus[] = [
  'NOT_STARTED',
  'IN_PROGRESS',
  'NEEDS_IMPROVEMENT',
  'COMPLETED',
]

export function statusLabel(status: string): string {
  return CHALLENGE_STATUSES.includes(status as ChallengeStatus)
    ? i18n.t(`status.${status}`)
    : status
}

export const CHALLENGE_DIFFICULTIES: ChallengeDifficulty[] = [
  'BEGINNER',
  'INTERMEDIATE',
  'ADVANCED',
]

export function difficultyLabel(difficulty: string): string {
  return CHALLENGE_DIFFICULTIES.includes(difficulty as ChallengeDifficulty)
    ? i18n.t(`difficulty.${difficulty}`)
    : difficulty
}

// An unset field does not filter.
export interface CatalogFilter {
  query?: string
  status?: ChallengeStatus | ''
  difficulty?: ChallengeDifficulty | ''
  topic?: string
  // Limits the list to one kind; the Practice tab asks for PRACTICE.
  kind?: ChallengeKind | ''
}

// A row shows only what does not give the exam away.
export interface CatalogItem {
  id: string
  kind: string
  title: string
  topic: string
  difficulty: string
  timeLimitMinutes: number
  status: string
  attempts: number
  bestDiagramScore: number
}

export interface Catalog {
  total: number
  completed: number
  inProgress: number
  items: CatalogItem[]
}

export interface SessionOption {
  id: string
  topic: string
  folderName: string
  startedAt: string
}

export interface GeneratedChallenge {
  id: string
  kind: string
  title: string
  topic: string
  difficulty: string
  timeLimitMinutes: number
}

export async function listChallengeCatalog(filter: CatalogFilter): Promise<Catalog> {
  const catalog = await ListChallengeCatalog({
    query: filter.query ?? '',
    status: filter.status ?? '',
    difficulty: filter.difficulty ?? '',
    topic: filter.topic ?? '',
    kind: filter.kind ?? '',
  })
  return {
    total: catalog.total,
    completed: catalog.completed,
    inProgress: catalog.inProgress,
    items: catalog.items.map((item) => ({ ...item })),
  }
}

export function listChallengeTopics(): Promise<string[]> {
  return ListChallengeTopics()
}

export async function listSessionsForGeneration(): Promise<SessionOption[]> {
  const sessions = await ListSessionsForGeneration()
  return sessions.map((session) => ({ ...session }))
}

// Generates a practice challenge from a study session, on the goal the user wrote.
export async function generateChallenge(
  sessionId: string,
  difficulty: ChallengeDifficulty,
  practiceGoal: string,
): Promise<GeneratedChallenge> {
  return toGeneratedChallenge(await GenerateChallenge(sessionId, difficulty, practiceGoal))
}

function toGeneratedChallenge(created: desktop.ChallengeSummaryDTO): GeneratedChallenge {
  return {
    id: created.id,
    kind: created.kind,
    title: created.title,
    topic: created.topic,
    difficulty: created.difficulty,
    timeLimitMinutes: created.timeLimitMinutes,
  }
}

// The canonical interviews: a fixed list of classic problems, each with one
// challenge per difficulty, generated the first time it is started. The backend
// names the problems in the profile's language and derives every status. See
// specs/phases/phase-07-improve-arch-lab/03-canonical-interviews.md.
export interface DifficultyState {
  difficulty: ChallengeDifficulty
  generated: boolean
  challengeId: string
  // Empty while the challenge is not generated.
  status: string
}

export interface CanonicalProblem {
  id: string
  name: string
  summary: string
  // The problem's own classification, shown as its tag.
  level: string
  difficulties: DifficultyState[]
  attempts: number
  hasHistory: boolean
}

export async function listCanonicalProblems(): Promise<CanonicalProblem[]> {
  const problems = await ListCanonicalProblems()
  return problems.map((problem) => ({
    id: problem.id,
    name: problem.name,
    summary: problem.summary,
    level: problem.level,
    attempts: problem.attempts,
    hasHistory: problem.hasHistory,
    difficulties: problem.difficulties.map((state) => ({
      difficulty: state.difficulty as ChallengeDifficulty,
      generated: state.generated,
      challengeId: state.challengeId,
      status: state.status,
    })),
  }))
}

// How many difficulties of the problem already have a challenge.
export function generatedCount(problem: CanonicalProblem): number {
  return problem.difficulties.filter((state) => state.generated).length
}

// "Not generated" until the challenge exists, then its status.
export function difficultyStateLabel(state: DifficultyState): string {
  return state.generated ? statusLabel(state.status) : i18n.t('canonical.notGenerated')
}

// Returns the problem's challenge at the difficulty, generating it with one
// model call when it does not exist yet. It never starts the exam.
export async function generateCanonicalChallenge(
  problemId: string,
  difficulty: ChallengeDifficulty,
): Promise<GeneratedChallenge> {
  return toGeneratedChallenge(await GenerateCanonicalChallenge(problemId, difficulty))
}

// What the user types to register a canonical problem. Core and the scale
// lines are English: they are only fed to the model. The backend validates
// every rule.
export interface CanonicalProblemInput {
  nameEn: string
  namePt: string
  summaryEn: string
  summaryPt: string
  // '' when none was chosen: the backend refuses it and names the field.
  level: ChallengeDifficulty | ''
  core: string[]
  scaleBeginner: string
  scaleIntermediate: string
  scaleAdvanced: string
}

// Registers the problem and returns its id.
export async function registerCanonicalProblem(input: CanonicalProblemInput): Promise<string> {
  const registered = await RegisterCanonicalProblem(input)
  return registered.id
}

// The model's proposal for the registration form. Any field may be empty and
// the level is '' when the model's was not valid; the user reviews all of it.
export interface CanonicalProblemDraft {
  nameEn: string
  namePt: string
  summaryEn: string
  summaryPt: string
  level: ChallengeDifficulty | ''
  core: string[]
  scaleBeginner: string
  scaleIntermediate: string
  scaleAdvanced: string
  // The link could not be read: the draft comes from the name alone.
  referenceUnread: boolean
}

// Asks the model to fill the form from a name and an optional reference link.
// It stores nothing; cancelChallengeGeneration() cancels it.
export async function draftCanonicalProblem(
  name: string,
  referenceUrl: string,
): Promise<CanonicalProblemDraft> {
  const draft = await DraftCanonicalProblem(name, referenceUrl)
  return {
    nameEn: draft.nameEn,
    namePt: draft.namePt,
    summaryEn: draft.summaryEn,
    summaryPt: draft.summaryPt,
    level: CHALLENGE_DIFFICULTIES.includes(draft.level as ChallengeDifficulty)
      ? (draft.level as ChallengeDifficulty)
      : '',
    core: draft.core ?? [],
    scaleBeginner: draft.scaleBeginner,
    scaleIntermediate: draft.scaleIntermediate,
    scaleAdvanced: draft.scaleAdvanced,
    referenceUnread: draft.referenceUnread,
  }
}

// What deleting a problem takes with it.
export interface DeletionImpact {
  challenges: number
  attempts: number
}

export async function canonicalProblemDeletionImpact(id: string): Promise<DeletionImpact> {
  const impact = await CanonicalProblemDeletionImpact(id)
  return { challenges: impact.challenges, attempts: impact.attempts }
}

// Deletes the problem with its challenges and attempts. It cannot be undone.
export function deleteCanonicalProblem(id: string): Promise<void> {
  return DeleteCanonicalProblem(id)
}

// Saves the registered problems' definitions to a file the user chooses.
// Resolves to the path, or '' when the user cancelled.
export function exportCanonicalProblems(): Promise<string> {
  return ExportCanonicalProblems()
}

export interface ImportItem {
  name: string
  // imported, skipped (the name already exists) or invalid
  status: string
  reason: string
}

export interface ImportReport {
  // The user closed the file dialog: nothing was read.
  cancelled: boolean
  imported: number
  skipped: number
  invalid: number
  items: ImportItem[]
}

// Registers the problems of a file the user chooses. Nothing is generated: the
// challenges are created on Start.
export async function importCanonicalProblems(): Promise<ImportReport> {
  const report = await ImportCanonicalProblems()
  return {
    cancelled: report.cancelled,
    imported: report.imported,
    skipped: report.skipped,
    invalid: report.invalid,
    items: (report.items ?? []).map((item) => ({
      name: item.name,
      status: item.status,
      reason: item.reason ?? '',
    })),
  }
}

export function cancelChallengeGeneration(): Promise<void> {
  return CancelChallengeGeneration()
}

// Wails rejects with the Go error's text, which for the exercise bindings is
// {"code": "...", "message": "..."} (see ExerciseError). Returns the code, or
// '' when the rejection is not one.
export function exerciseErrorCode(err: unknown): string {
  const raw = err instanceof Error ? err.message : typeof err === 'string' ? err : ''
  try {
    const parsed: unknown = JSON.parse(raw)
    if (typeof parsed === 'object' && parsed !== null && 'code' in parsed) {
      return typeof parsed.code === 'string' ? parsed.code : ''
    }
  } catch {
    // not JSON: not a coded error
  }
  return ''
}

// The field a coded error is about, as the backend names it (a canonical
// problem's name, summary, level, core or scale), or '' when it names none.
export function exerciseErrorField(err: unknown): string {
  const raw = err instanceof Error ? err.message : typeof err === 'string' ? err : ''
  try {
    const parsed: unknown = JSON.parse(raw)
    if (typeof parsed === 'object' && parsed !== null && 'field' in parsed) {
      return typeof parsed.field === 'string' ? parsed.field : ''
    }
  } catch {
    // not JSON: not a coded error
  }
  return ''
}

export const ATTEMPT_IN_PROGRESS = 'attempt_in_progress'
export const SUBMISSION_TOO_LATE = 'submission_too_late'
export const SUBMISSION_TOO_LARGE = 'submission_too_large'

const ERROR_CODES = [
  'invalid_generation',
  'arch_lab_not_enabled',
  'offer_not_found',
  'source_session_not_found',
  'generation_in_progress',
  'canonical_problem_name_taken',
  'canonical_problem_generating',
  'canonical_problem_not_found',
  'invalid_export_file',
  'export_file_too_large',
  'unsupported_export_version',
  SUBMISSION_TOO_LARGE,
  SUBMISSION_TOO_LATE,
]

export function exerciseErrorMessage(err: unknown): string {
  const code = exerciseErrorCode(err)
  return ERROR_CODES.includes(code) ? i18n.t(`errors.${code}`) : i18n.t('errors.generic')
}

// Preselects the generation dialog's difficulty from the profile's experience
// level (beginner, intermediate or advanced).
export function difficultyForExperience(level: string | undefined): ChallengeDifficulty {
  const match = CHALLENGE_DIFFICULTIES.find((difficulty) => difficulty.toLowerCase() === level)
  return match ?? 'INTERMEDIATE'
}

export function formatSessionDate(startedAt: string): string {
  const locale = i18n.language === 'pt' ? 'pt-BR' : 'en-US'
  return new Date(startedAt).toLocaleDateString(locale, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  })
}

// The exam attempt, as the exam screen reads it. See
// specs/phases/phase-03-architecture-lab/10-diagram-workspace.md.
export interface Attempt {
  id: string
  challengeId: string
  title: string
  topic: string
  // ISO timestamp; the backend owns the clock. Empty for an untimed practice.
  deadline: string
  // The diagram a practice starts from (mxGraphModel XML); empty for a blank board.
  starterDiagram: string
  statement: LabStatement
  criteria: LabCriterion[]
}

// The content type a submitted diagram carries.
export const DIAGRAM_CONTENT_TYPE = 'drawio-xml'

function toAttempt(dto: desktop.AttemptDTO): Attempt {
  return {
    id: dto.id,
    challengeId: dto.challengeId,
    title: dto.challengeTitle,
    topic: dto.challengeTopic,
    deadline: dto.deadline,
    starterDiagram: dto.statement.starterDiagram,
    statement: {
      scenario: dto.statement.scenario,
      functionalRequirements: dto.statement.functionalRequirements,
      nonFunctionalRequirements: dto.statement.nonFunctionalRequirements,
      constraints: dto.statement.constraints,
      objectives: dto.statement.objectives,
    },
    criteria: dto.criteria.map((criterion) => ({
      id: criterion.key,
      name: criterion.name,
      description: criterion.description,
      weight: criterion.weight,
      mandatory: criterion.mandatory,
    })),
  }
}

// Starts an exam, standalone or, with a session id, linked to that study
// session. When another exam is running it rejects with ATTEMPT_IN_PROGRESS
// unless discardInProgress is true.
export async function startAttempt(
  challengeId: string,
  discardInProgress: boolean,
  sessionId = '',
): Promise<Attempt> {
  return toAttempt(await StartAttempt(challengeId, sessionId, discardInProgress))
}

export async function submitAttempt(attemptId: string, xml: string): Promise<void> {
  await SubmitAttempt(attemptId, DIAGRAM_CONTENT_TYPE, xml)
}

export function discardAttempt(attemptId: string): Promise<void> {
  return DiscardAttempt(attemptId)
}

export async function getAttempt(attemptId: string): Promise<Attempt> {
  return toAttempt(await GetAttempt(attemptId))
}

// The tutor's hints during the exam. The backend counts them and refuses the
// fourth; a failed request spends nothing. See
// specs/phases/phase-03-architecture-lab/10-01-tutor-hints.md.
function toHint(dto: desktop.HintDTO): LabHint {
  return { id: dto.id, text: dto.content }
}

// Asks the tutor for a hint, given the board as it is now.
export async function requestHint(attemptId: string, boardXml: string): Promise<LabHint> {
  return toHint(await RequestHint(attemptId, boardXml))
}

// The hints already given for the attempt, in the order given.
export async function listHints(attemptId: string): Promise<LabHint[]> {
  return (await ListHints(attemptId)).map(toHint)
}

// The diagram evaluation of a submitted attempt: the score is computed by the
// backend, the model only picks levels. See
// specs/phases/phase-03-architecture-lab/11-architecture-evaluator.md.
export interface EvaluationResult {
  key: string
  name: string
  // The criterion's weight in the rubric, in percentage points.
  weight: number
  // 0..4; meaningless when insufficientEvidence is set.
  level: number
  justification: string
  evidence: string
  // The diagram did not show enough to judge the criterion.
  insufficientEvidence: boolean
}

export interface Evaluation {
  score: number
  summary: string
  strengths: string[]
  gaps: string[]
  recommendations: string[]
  results: EvaluationResult[]
}

function toEvaluation(dto: desktop.EvaluationDTO): Evaluation {
  return {
    score: dto.score,
    summary: dto.summary,
    strengths: dto.strengths,
    gaps: dto.gaps,
    recommendations: dto.recommendations,
    results: dto.results.map((result) => ({
      key: result.criterionKey,
      name: result.criterionName,
      weight: result.weight,
      level: result.level,
      justification: result.justification,
      evidence: result.evidence,
      insufficientEvidence: result.insufficientEvidence,
    })),
  }
}

// Evaluates a submitted attempt. A failure can be retried by calling it again.
export async function evaluateAttempt(attemptId: string): Promise<Evaluation> {
  return toEvaluation(await EvaluateAttempt(attemptId))
}

export async function getEvaluation(attemptId: string): Promise<Evaluation> {
  return toEvaluation(await GetEvaluation(attemptId))
}

const EVALUATION_ERROR_CODES = ['invalid_diagram', 'empty_diagram', 'invalid_evaluation']

export function evaluationErrorMessage(err: unknown): string {
  const code = exerciseErrorCode(err)
  return EVALUATION_ERROR_CODES.includes(code)
    ? i18n.t(`errors.evaluation.${code}`)
    : i18n.t('errors.evaluationFailed')
}

// The tutor's defense: questions one at a time, then the outcome. See
// specs/phases/phase-03-architecture-lab/12-architecture-defense.md.

// The text the backend recognises as no knowledge of the criterion. It is sent
// as is whatever the language: the button shows a translated label but the
// domain compares this English literal.
export const DONT_KNOW_ANSWER = "I don't know"
export const MAX_ANSWER_LENGTH = 4000

export interface DefenseQuestion {
  position: number
  text: string
  total: number
}

export interface DefenseProgress {
  total: number
  // The last answer is in: the defense can be evaluated.
  complete: boolean
}

export type OutcomeResult = 'PASSED' | 'FAILED'

export interface OutcomeReason {
  kind: 'DIAGRAM_SCORE' | 'UNDERSTANDING_SCORE' | 'MANDATORY_CRITERION'
  evaluation: 'DIAGRAM' | 'UNDERSTANDING'
  // Set for MANDATORY_CRITERION, '' otherwise.
  criterionName: string
}

export interface Outcome {
  result: OutcomeResult
  passScore: number
  diagramScore: number
  understandingScore: number
  reasons: OutcomeReason[]
}

// The question the user must answer now. The first call starts the defense.
export async function nextDefenseQuestion(attemptId: string): Promise<DefenseQuestion> {
  const dto = await NextDefenseQuestion(attemptId)
  return { position: dto.position, text: dto.question, total: dto.total }
}

export async function answerDefenseQuestion(
  attemptId: string,
  answer: string,
): Promise<DefenseProgress> {
  const dto = await AnswerDefenseQuestion(attemptId, answer)
  return { total: dto.total, complete: dto.complete }
}

// Judges the answers and finishes the attempt. A failure can be retried by
// calling it again.
export async function evaluateDefense(attemptId: string): Promise<Outcome> {
  return toOutcome(await EvaluateDefense(attemptId))
}

function toOutcome(dto: desktop.OutcomeDTO): Outcome {
  return {
    result: dto.result as OutcomeResult,
    passScore: dto.passScore,
    diagramScore: dto.diagramScore,
    understandingScore: dto.understandingScore,
    reasons: dto.reasons.map((reason) => ({
      kind: reason.kind as OutcomeReason['kind'],
      evaluation: reason.evaluation as OutcomeReason['evaluation'],
      criterionName: reason.criterionName,
    })),
  }
}

const DEFENSE_ERROR_CODES = ['invalid_answer', 'invalid_evaluation', 'invalid_diagram']

export function defenseErrorMessage(err: unknown): string {
  const code = exerciseErrorCode(err)
  return DEFENSE_ERROR_CODES.includes(code)
    ? i18n.t(`errors.defense.${code}`)
    : i18n.t('errors.defenseFailed')
}

// The history and the result of finished attempts, read-only. The backend
// decides the outcome and its reasons; nothing is derived here. See
// specs/phases/phase-03-architecture-lab/13-evaluation-and-history-screen.md.

export interface AttemptHistoryItem {
  attemptId: string
  // ISO timestamp.
  finishedAt: string
  diagramScore: number
  understandingScore: number
  outcome: OutcomeResult
}

export interface DefenseTurn {
  position: number
  question: string
  answer: string
}

export type SubmitReason = 'USER' | 'TIME_EXPIRED'

export interface AttemptResult {
  challenge: {
    id: string
    title: string
    topic: string
    difficulty: string
    statement: LabStatement
  }
  attemptId: string
  // ISO timestamps.
  startedAt: string
  finishedAt: string
  timeSpentSeconds: number
  submitReason: SubmitReason
  hintsUsed: number
  maxHints: number
  outcome: Outcome
  diagram: Evaluation
  understanding: Evaluation
  defense: DefenseTurn[]
  // The submitted diagram, draw.io XML.
  submission: string
}

// The finished attempts of a challenge, newest first.
export async function listAttemptHistory(challengeId: string): Promise<AttemptHistoryItem[]> {
  const items = await ListAttemptHistory(challengeId)
  return items.map((item) => ({
    attemptId: item.attemptId,
    finishedAt: item.finishedAt,
    diagramScore: item.diagramScore,
    understandingScore: item.understandingScore,
    outcome: item.outcome as OutcomeResult,
  }))
}

// A finished attempt in the history of a canonical problem, which spans its
// difficulties.
export interface CanonicalHistoryItem extends AttemptHistoryItem {
  difficulty: string
}

export async function listCanonicalHistory(problemId: string): Promise<CanonicalHistoryItem[]> {
  const items = await ListCanonicalHistory(problemId)
  return items.map((item) => ({
    attemptId: item.attemptId,
    difficulty: item.difficulty,
    finishedAt: item.finishedAt,
    diagramScore: item.diagramScore,
    understandingScore: item.understandingScore,
    outcome: item.outcome as OutcomeResult,
  }))
}

// The full result of a finished attempt; rejects with attempt_not_finished
// for any other.
export async function getAttemptResult(attemptId: string): Promise<AttemptResult> {
  const dto = await GetAttemptResult(attemptId)
  return {
    challenge: {
      id: dto.challenge.id,
      title: dto.challenge.title,
      topic: dto.challenge.topic,
      difficulty: dto.challenge.difficulty,
      statement: {
        scenario: dto.challenge.statement.scenario,
        functionalRequirements: dto.challenge.statement.functionalRequirements,
        nonFunctionalRequirements: dto.challenge.statement.nonFunctionalRequirements,
        constraints: dto.challenge.statement.constraints,
        objectives: dto.challenge.statement.objectives,
      },
    },
    attemptId: dto.attemptId,
    startedAt: dto.startedAt,
    finishedAt: dto.finishedAt,
    timeSpentSeconds: dto.timeSpentSeconds,
    submitReason: dto.submitReason as SubmitReason,
    hintsUsed: dto.hintsUsed,
    maxHints: dto.maxHints,
    outcome: toOutcome(dto.outcome),
    diagram: toEvaluation(dto.diagram),
    understanding: toEvaluation(dto.understanding),
    defense: dto.defense.map((turn) => ({
      position: turn.position,
      question: turn.question,
      answer: turn.answer,
    })),
    submission: dto.submission,
  }
}

// The exercise offer of the study chat: the tutor's answer to the user's
// request for an exercise, accepted or declined. See
// specs/phases/phase-03-architecture-lab/14-ai-challenge-generation.md.
export interface ExerciseOffer {
  id: string
  sessionId: string
  messageId: string
}

// The persistent chat card of an accepted exercise: a view of the session's
// link, never the scenario, requirements or rubric. See
// specs/phases/phase-03-architecture-lab/17-session-exercises-ui.md.
export interface SessionExerciseCard {
  sessionExerciseId: string
  messageId: string
  challengeId: string
  kind: string
  title: string
  difficulty: string
  timeLimitMinutes: number
  status: string
  attempts: number
  // null until the challenge has a finished attempt.
  latest: { outcome: string; diagramScore: number; understandingScore: number } | null
}

export async function listSessionExercises(sessionId: string): Promise<SessionExerciseCard[]> {
  const cards = (await ListSessionExercises(sessionId)) ?? []
  return cards.map((card) => ({
    sessionExerciseId: card.sessionExerciseId,
    messageId: card.messageId,
    challengeId: card.challengeId,
    kind: card.kind,
    title: card.title,
    difficulty: card.difficulty,
    timeLimitMinutes: card.timeLimitMinutes,
    status: card.status,
    attempts: card.attempts,
    latest: card.latest
      ? {
          outcome: card.latest.outcome,
          diagramScore: card.latest.diagramScore,
          understandingScore: card.latest.understandingScore,
        }
      : null,
  }))
}

// What the rules dialog and the exam screen need to start the exam of a
// challenge.
export interface ExamToStart {
  id: string
  title: string
  difficulty: string
  timeLimitMinutes: number
}

// The exam of a challenge linked to a study session.
export function toExamToStart(card: SessionExerciseCard): ExamToStart {
  return {
    id: card.challengeId,
    title: card.title,
    difficulty: card.difficulty,
    timeLimitMinutes: card.timeLimitMinutes,
  }
}

export function offerPendingMessage(): string {
  return i18n.t('offer.pending')
}

export async function getPendingOffer(sessionId: string): Promise<ExerciseOffer | null> {
  const offer = await GetPendingOffer(sessionId)
  if (!offer) return null
  return { id: offer.id, sessionId: offer.sessionId, messageId: offer.messageId }
}

// Emitted when an accepted offer finished: the challenge is linked to the
// session and the offer is gone. Accepting is a call that outlives the chat
// that made it, so a chat opened again meanwhile learns about the end here.
export interface ExerciseOfferResolvedEvent {
  sessionId: string
  offerId: string
}

// The caller must run the returned unsubscribe on unmount, and filter by session.
export function onExerciseOfferResolved(
  handler: (event: ExerciseOfferResolvedEvent) => void,
): () => void {
  return EventsOn('exercise:offer-resolved', (event: ExerciseOfferResolvedEvent) => handler(event))
}

// The offer is always a practice: it carries the goal the user wrote.
export async function acceptOffer(
  offerId: string,
  difficulty: ChallengeDifficulty,
  practiceGoal: string,
): Promise<void> {
  await AcceptOffer(offerId, difficulty, practiceGoal)
}

export function declineOffer(offerId: string): Promise<void> {
  return DeclineOffer(offerId)
}

export interface OfferProfile {
  // The difficulty the offer starts with, from the profile's experience level.
  difficulty: ChallengeDifficulty
}

// What the exercise offer takes from the profile: the preselected difficulty.
// Intermediate when it cannot be read. The card's language is the Lab's, which
// follows the profile (see src/i18n).
export async function getOfferProfile(): Promise<OfferProfile> {
  try {
    const profile = await GetProfile()
    return { difficulty: difficultyForExperience(profile.experienceLevel) }
  } catch {
    return { difficulty: 'INTERMEDIATE' }
  }
}
