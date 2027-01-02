import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { AlertCircle, CalendarRange, ChevronLeft, ChevronRight, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { StudyPlanTimeline } from '@/components/study-plan/study-plan-timeline'
import { TopicDetail } from '@/components/study-plan/topic-detail'
import { ErrorText } from '@/components/study-plan/shared'
import {
  CompletionDialog,
  DeletePlanDialog,
  NewTopicDialog,
} from '@/components/study-plan/study-plan-dialogs'
import {
  createStudyPlan,
  createStudyPlanTopic,
  deleteStudyPlan,
  getStudyPlan,
  studyPlanErrorMessage,
  updateStudyPlanTopic,
  type StudyPlan,
  type StudyPlanTopicInput,
} from '@/lib/study-plan'

type PlanState = { state: 'loading' | 'failed'; plan?: never } | { state: 'ready'; plan: StudyPlan }

// The Study Plan section: one year's plan as a twelve-month timeline of topics
// and, below it, the selected topic with its period, status, checklist and
// materials. Every rule (overdue, progress, order, the completion suggestion,
// link validation) lives in the backend; this screen renders it and calls the
// bindings, reading the plan again after each change. See
// specs/phases/phase-08-study-plan/02-study-plan-screen.md.
function StudyPlanScreen() {
  const { t } = useTranslation('studyPlan')
  const today = new Date()
  const [year, setYear] = useState(today.getFullYear())
  const [plan, setPlan] = useState<PlanState>({ state: 'loading' })
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [confirmDeletePlan, setConfirmDeletePlan] = useState(false)
  const [newTopicOpen, setNewTopicOpen] = useState(false)
  // The topic whose completed checklist suggests marking it as Done.
  const [completionId, setCompletionId] = useState<string | null>(null)
  // The year on screen, so a read that finishes after a year change is dropped.
  const yearRef = useRef(year)
  // Each read gets a number; only the latest one may touch the screen, so a
  // slow, older read never replaces the plan of a newer one.
  const readRef = useRef(0)
  // The latest read, for the ones it replaced to wait for.
  const latestReadRef = useRef<Promise<void>>(Promise.resolve())
  // Counts year changes, so leaving a year and coming back is a new visit.
  const visitRef = useRef(0)

  // Resolves once the newest plan is on screen: a read replaced by a newer one
  // waits for it, so nobody goes on with the plan from before their change.
  // Stryker disable ArrayDeclaration: refresh reads the year from the ref, so it never needs to change.
  const refresh = useCallback(() => {
    const shown = yearRef.current
    const read = ++readRef.current
    const current = () => readRef.current === read && yearRef.current === shown
    const load = async () => {
      try {
        const next = await getStudyPlan(shown)
        if (current()) setPlan({ state: 'ready', plan: next })
      } catch {
        if (current()) setPlan({ state: 'failed' })
      }
      if (readRef.current !== read) await latestReadRef.current
    }
    latestReadRef.current = load()
    return latestReadRef.current
  }, [])
  // Stryker restore ArrayDeclaration

  useEffect(() => {
    void refresh()
  }, [year, refresh])

  function changeYear(next: number) {
    yearRef.current = next
    visitRef.current++
    setYear(next)
    setPlan({ state: 'loading' })
    setSelectedId(null)
    setError(null)
  }

  function retry() {
    setPlan({ state: 'loading' })
    void refresh()
  }

  async function run(action: () => Promise<void>) {
    const visit = visitRef.current
    setError(null)
    try {
      await action()
    } catch (err) {
      // The user may have moved to another year meanwhile; its screen stays clean.
      if (visitRef.current === visit) setError(studyPlanErrorMessage(err))
      return
    }
    await refresh()
  }

  async function createTopic(input: StudyPlanTopicInput) {
    const id = await createStudyPlanTopic(year, input)
    setNewTopicOpen(false)
    setSelectedId(id)
    await refresh()
  }

  const ready = plan.plan
  // Stryker disable next-line ArrayDeclaration: without a plan nothing reads the topics.
  const topics = ready?.topics ?? []
  const selected = topics.find((topic) => topic.id === selectedId) ?? topics[0]
  const completionTopic = topics.find((topic) => topic.id === completionId)

  // The dialog closes itself through onNotNow.
  function markDone() {
    // Stryker disable next-line ConditionalExpression: the dialog is only open, and Mark as Done only clickable, while the topic exists.
    if (!completionTopic) return
    void run(() =>
      updateStudyPlanTopic(completionTopic.id, {
        title: completionTopic.title,
        startMonth: completionTopic.startMonth,
        endMonth: completionTopic.endMonth,
        status: 'DONE',
      }),
    )
  }

  const isCurrentYear = year === today.getFullYear()
  return (
    <div className="thin-scroll flex min-h-0 w-full min-w-0 flex-1 flex-col gap-6 overflow-y-auto pr-2">
      <header className="flex flex-wrap items-center gap-4 border-b border-border pb-5">
        <div className="flex size-13 items-center justify-center rounded-xl bg-muted">
          <CalendarRange className="size-6 text-primary" aria-hidden="true" />
        </div>
        <div className="min-w-60 flex-1">
          <h2 className="font-heading text-3xl font-bold text-foreground">{t('title')}</h2>
          <p className="text-sm text-muted-foreground">{t('subtitle')}</p>
        </div>
        <div
          role="group"
          aria-label={t('year.label')}
          className="flex items-center gap-1 rounded-xl border border-border px-1 py-1"
        >
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('year.previous')}
            onClick={() => changeYear(year - 1)}
          >
            <ChevronLeft aria-hidden="true" />
          </Button>
          <span className="font-heading min-w-14 text-center text-lg font-bold text-foreground">
            {year}
          </span>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('year.next')}
            onClick={() => changeYear(year + 1)}
          >
            <ChevronRight aria-hidden="true" />
          </Button>
        </div>
        {ready?.found && (
          <div className="flex gap-2">
            <Button variant="destructive" onClick={() => setConfirmDeletePlan(true)}>
              <Trash2 aria-hidden="true" />
              {t('deletePlan.button')}
            </Button>
            <Button onClick={() => setNewTopicOpen(true)}>{t('newTopic.button')}</Button>
          </div>
        )}
      </header>

      <ErrorText message={error} />

      {plan.state === 'loading' && <p className="text-sm text-muted-foreground">{t('loading')}</p>}

      {plan.state === 'failed' && (
        <div role="alert" className="flex flex-col items-start gap-3">
          <p className="flex items-center gap-2 text-sm text-destructive">
            <AlertCircle className="size-4" aria-hidden="true" />
            {t('loadFailed')}
          </p>
          <Button variant="outline" onClick={retry}>
            {t('retry')}
          </Button>
        </div>
      )}

      {ready && !ready.found && (
        <section className="m-auto flex max-w-md flex-col items-center gap-3 py-12 text-center">
          <CalendarRange className="size-8 text-muted-foreground" aria-hidden="true" />
          <h3 className="font-heading text-xl font-bold text-foreground">
            {t('empty.title', { year })}
          </h3>
          <p className="text-sm text-muted-foreground">{t('empty.description')}</p>
          <Button onClick={() => void run(() => createStudyPlan(year))}>
            {t('empty.create', { year })}
          </Button>
        </section>
      )}

      {ready?.found && (
        <>
          <StudyPlanTimeline
            year={year}
            topics={topics}
            selectedId={selected?.id ?? null}
            currentMonth={isCurrentYear ? today.getMonth() + 1 : null}
            onSelect={setSelectedId}
          />
          {selected && (
            <TopicDetail
              key={selected.id}
              topic={selected}
              onChanged={refresh}
              onSuggestCompletion={() => setCompletionId(selected.id)}
            />
          )}
        </>
      )}

      <DeletePlanDialog
        open={confirmDeletePlan}
        year={year}
        topicCount={topics.length}
        onCancel={() => setConfirmDeletePlan(false)}
        onConfirm={() => void run(() => deleteStudyPlan(year))}
      />
      <NewTopicDialog
        open={newTopicOpen}
        defaultMonth={isCurrentYear ? today.getMonth() + 1 : 1}
        onCancel={() => setNewTopicOpen(false)}
        onCreate={createTopic}
      />
      <CompletionDialog
        topicTitle={completionTopic?.title ?? null}
        onNotNow={() => setCompletionId(null)}
        onMarkDone={markDone}
      />
    </div>
  )
}

export default StudyPlanScreen
