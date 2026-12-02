import { useCallback, useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { FilterSelect } from '@/components/lab/filter-select'
import { CanonicalProblemRow } from '@/components/lab/canonical-problem-row'
import { StartCanonicalDialog } from '@/components/lab/start-canonical-dialog'
import { RegisterCanonicalProblemDialog } from '@/components/lab/register-canonical-problem-dialog'
import { DeleteCanonicalProblemDialog } from '@/components/lab/delete-canonical-problem-dialog'
import { ImportProblemsReportDialog } from '@/components/lab/import-problems-report-dialog'
import {
  CHALLENGE_STATUSES,
  difficultyForExperience,
  statusLabel,
  listCanonicalProblems,
  exportCanonicalProblems,
  importCanonicalProblems,
  exerciseErrorMessage,
  type CanonicalProblem,
  type ChallengeStatus,
  type DifficultyState,
  type ExamToStart,
  type ImportReport,
} from '@/lib/exercise'
import { useTranslation } from 'react-i18next'

interface CanonicalInterviewTabProps {
  // The profile's experience level, which preselects the difficulty.
  experienceLevel?: string
  // The challenge is ready: the screen shows the exam rules.
  onReady: (exam: ExamToStart) => void
  // History was clicked on a problem.
  onHistory: (problem: CanonicalProblem) => void
  // Bumped by the screen to read the list again. The screen owns it because a
  // generation can finish after this tab was unmounted (the user switched to
  // Practice) and mounted again: the new tab must still see it.
  refreshToken?: number
  // A generation finished after its dialog, or this whole tab, was closed.
  onGeneratedAfterClose: () => void
  // A problem was registered or deleted. The screen owns the refresh for the
  // same reason as refreshToken: the operation can finish after this tab was
  // unmounted, and the tab mounted again must still read the new list.
  onProblemsChanged: () => void
}

// A difficulty that was never generated has not been started either.
function effectiveStatus(state: DifficultyState): ChallengeStatus {
  return state.generated ? (state.status as ChallengeStatus) : 'NOT_STARTED'
}

// One status per problem for the summary counts, so a problem is never counted
// twice: any difficulty in progress makes it in progress, else any completed
// one makes it completed.
function problemStatus(problem: CanonicalProblem): ChallengeStatus | undefined {
  const statuses = problem.difficulties.map(effectiveStatus)
  if (statuses.includes('IN_PROGRESS')) return 'IN_PROGRESS'
  if (statuses.includes('COMPLETED')) return 'COMPLETED'
  return undefined
}

// The Interview tab: the canonical problems the user registered, read with no
// model call and no generation, with the actions to register and delete one.
// See specs/phases/phase-07-improve-arch-lab/03-canonical-interviews.md and
// 04-registered-canonical-problems.md.
function CanonicalInterviewTab({
  experienceLevel,
  onReady,
  onHistory,
  refreshToken = 0,
  onGeneratedAfterClose,
  onProblemsChanged,
}: CanonicalInterviewTabProps) {
  const { t, i18n } = useTranslation()
  // The backend writes names and summaries in the profile's language, which
  // the UI language follows: a language change reloads the list.
  const language = i18n.language
  const [problems, setProblems] = useState<CanonicalProblem[] | null>(null)
  const [failed, setFailed] = useState(false)
  const [reloadToken, setReloadToken] = useState(0)
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState<ChallengeStatus | ''>('')
  const [starting, setStarting] = useState<CanonicalProblem | null>(null)
  // The number of the registration dialog being shown, so that a registration
  // that finishes late closes only the dialog that started it.
  const [registering, setRegistering] = useState<number | null>(null)
  const openings = useRef(0)
  const [deleting, setDeleting] = useState<CanonicalProblem | null>(null)
  const [importReport, setImportReport] = useState<ImportReport | null>(null)
  // The outcome of the last export or import attempt, shown under the header.
  const [exported, setExported] = useState('')
  const [transferError, setTransferError] = useState('')

  // Stryker disable BooleanLiteral,BlockStatement: the flag only keeps a late answer from updating an unmounted tab.
  useEffect(() => {
    let stale = false
    listCanonicalProblems()
      .then((list) => {
        if (stale) return
        setProblems(list)
        setFailed(false)
      })
      .catch(() => {
        if (!stale) setFailed(true)
      })
    return () => {
      stale = true
    }
  }, [reloadToken, refreshToken, language])
  // Stryker restore BooleanLiteral,BlockStatement

  const reload = useCallback(() => setReloadToken((token) => token + 1), [])

  function openRegistration() {
    openings.current += 1
    setRegistering(openings.current)
  }

  async function exportProblems() {
    setExported('')
    setTransferError('')
    try {
      setExported(await exportCanonicalProblems())
    } catch (err) {
      setTransferError(exerciseErrorMessage(err))
    }
  }

  async function importProblems() {
    setExported('')
    setTransferError('')
    try {
      const report = await importCanonicalProblems()
      if (report.cancelled) return
      setImportReport(report)
      if (report.imported > 0) onProblemsChanged()
    } catch (err) {
      setTransferError(exerciseErrorMessage(err))
      // A storage failure can come after some problems were already stored.
      onProblemsChanged()
    }
  }

  const hasStatus = (problem: CanonicalProblem, wanted: ChallengeStatus) =>
    problem.difficulties.some((state) => effectiveStatus(state) === wanted)
  const needle = query.trim().toLowerCase()
  const visible = (problems ?? []).filter(
    (problem) =>
      (needle === '' ||
        problem.name.toLowerCase().includes(needle) ||
        problem.summary.toLowerCase().includes(needle)) &&
      (status === '' || hasStatus(problem, status)),
  )
  const filtersActive = needle !== '' || status !== ''

  return (
    <>
      <div className="flex items-center justify-between gap-4">
        {problems ? (
          <p className="flex gap-4 text-sm text-muted-foreground">
            <span>{t('canonical.problems', { count: problems.length })}</span>
            <span>
              {t('catalog.completed', {
                count: problems.filter((problem) => problemStatus(problem) === 'COMPLETED').length,
              })}
            </span>
            <span>
              {t('catalog.inProgress', {
                count: problems.filter((problem) => problemStatus(problem) === 'IN_PROGRESS')
                  .length,
              })}
            </span>
          </p>
        ) : (
          <span />
        )}
        <div className="flex items-center gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={!problems || problems.length === 0}
            onClick={exportProblems}
          >
            {t('canonical.export')}
          </Button>
          <Button type="button" size="sm" variant="outline" onClick={importProblems}>
            {t('canonical.import.button')}
          </Button>
          <Button type="button" size="sm" onClick={openRegistration}>
            {t('canonical.newProblem')}
          </Button>
        </div>
      </div>
      {exported && (
        <p role="status" className="text-sm text-muted-foreground">
          {t('canonical.exported', { path: exported })}
        </p>
      )}
      {transferError && (
        <p role="alert" className="text-sm text-destructive">
          {transferError}
        </p>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <Input
          type="search"
          aria-label={t('canonical.searchLabel')}
          placeholder={t('catalog.searchPlaceholder')}
          className="max-w-64"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
        <FilterSelect
          label={t('catalog.status')}
          allLabel={t('catalog.allStatuses')}
          value={status}
          options={CHALLENGE_STATUSES.map((value): [ChallengeStatus, string] => [
            value,
            statusLabel(value),
          ])}
          onChange={setStatus}
        />
      </div>

      <div className="thin-scroll min-h-0 flex-1 overflow-y-auto">
        {failed ? (
          <div role="alert" className="flex items-center gap-3 text-sm">
            <span className="text-destructive">{t('canonical.loadFailed')}</span>
            <Button type="button" variant="outline" size="sm" onClick={reload}>
              {t('common.retry')}
            </Button>
          </div>
        ) : !problems ? (
          <p className="text-sm text-muted-foreground">{t('canonical.loading')}</p>
        ) : problems.length === 0 ? (
          <div className="flex flex-col items-center gap-2 py-10 text-center">
            <p className="text-sm font-semibold text-foreground">{t('canonical.emptyTitle')}</p>
            <p className="text-sm text-muted-foreground">{t('canonical.emptyBody')}</p>
            <Button type="button" onClick={openRegistration}>
              {t('canonical.registerFirst')}
            </Button>
          </div>
        ) : visible.length > 0 ? (
          <ul className="divide-y divide-border rounded-lg border border-border">
            {visible.map((problem) => (
              <CanonicalProblemRow
                key={problem.id}
                problem={problem}
                onStart={setStarting}
                onHistory={onHistory}
                onDelete={setDeleting}
              />
            ))}
          </ul>
        ) : (
          <div className="flex flex-col items-center gap-2 py-10 text-center">
            <p className="text-sm text-muted-foreground">{t('catalog.noMatch')}</p>
            {filtersActive && (
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  setQuery('')
                  setStatus('')
                }}
              >
                {t('catalog.clearFilters')}
              </Button>
            )}
          </div>
        )}
      </div>

      <RegisterCanonicalProblemDialog
        open={registering !== null}
        onClose={() => setRegistering(null)}
        onRegistered={() => {
          const opening = registering
          setRegistering((current) => (current === opening ? null : current))
          onProblemsChanged()
        }}
      />

      <DeleteCanonicalProblemDialog
        problem={deleting}
        onClose={() => setDeleting(null)}
        onDeleted={(id) => {
          setDeleting((current) => (current?.id === id ? null : current))
          onProblemsChanged()
        }}
      />

      <ImportProblemsReportDialog report={importReport} onClose={() => setImportReport(null)} />

      <StartCanonicalDialog
        problem={starting}
        defaultDifficulty={difficultyForExperience(experienceLevel)}
        onClose={() => setStarting(null)}
        onReady={(exam) => {
          setStarting(null)
          reload()
          onReady(exam)
        }}
        onGeneratedAfterClose={onGeneratedAfterClose}
      />
    </>
  )
}

export { CanonicalInterviewTab }
