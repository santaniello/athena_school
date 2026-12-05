import { useTranslation } from 'react-i18next'
import { AlertTriangle, Play } from 'lucide-react'
import { cn } from '@/lib/utils'
import type { StudyPlanStatus, StudyPlanTopic } from '@/lib/study-plan'
import { StatusPill } from './shared'
import { MONTHS } from './styles'

// Stryker disable all: pure styling, checked by eye; aria-current, aria-pressed,
// data-status and data-overdue carry the state the tests assert.
const BAR_STYLE: Record<StudyPlanStatus, string> = {
  NOT_STARTED: 'bg-muted-foreground/40',
  IN_PROGRESS: 'bg-primary/80',
  DONE: 'bg-[#5fbf8f]/80',
  DROPPED:
    'bg-[repeating-linear-gradient(45deg,rgba(255,255,255,0.18)_0_6px,transparent_6px_12px)] bg-muted',
}

function monthClass(current: boolean): string {
  return cn(
    'rounded-md py-1 text-center text-xs font-bold',
    current ? 'bg-primary/15 text-primary' : 'text-muted-foreground',
  )
}

function rowClass(selected: boolean): string {
  return cn(
    'flex min-w-0 cursor-pointer flex-col gap-1 rounded-xl border px-3 py-2 text-left transition-colors',
    selected ? 'border-primary bg-primary/10' : 'border-border hover:bg-accent',
  )
}

// Hatched when dropped (BAR_STYLE), outlined when overdue.
function barClass(topic: StudyPlanTopic): string {
  return cn(
    'flex h-7 min-w-0 items-center overflow-hidden rounded-md px-2',
    BAR_STYLE[topic.status],
    topic.overdue && 'ring-2 ring-[#e8875a] ring-offset-1 ring-offset-card',
  )
}
// Stryker restore all

interface StudyPlanTimelineProps {
  year: number
  topics: StudyPlanTopic[]
  selectedId: string | null
  // The month to highlight, 1-12, or null when the shown year is not the current one.
  currentMonth: number | null
  onSelect: (topicId: string) => void
}

// The twelve months of the plan's year with one row per topic: its label and a
// bar over its months, labelled with the subtopic in progress. Overdue,
// progress and the current subtopic come from the backend.
export function StudyPlanTimeline({
  year,
  topics,
  selectedId,
  currentMonth,
  onSelect,
}: StudyPlanTimelineProps) {
  const { t } = useTranslation('studyPlan')
  const month = (value: number) => t(`months.${value}`)
  const barLabel = (topic: StudyPlanTopic) => {
    const period = `${topic.title}: ${month(topic.startMonth)} – ${month(topic.endMonth)}`
    const current = topic.currentSubtopic
    return current ? `${period}. ${t('timeline.current', { title: current.title })}` : period
  }
  return (
    <section
      aria-label={t('timeline.title')}
      className="flex flex-col gap-4 rounded-2xl border border-border bg-card p-5"
    >
      <h2 className="text-lg font-extrabold text-foreground">{t('timeline.title')}</h2>
      <div className="thin-scroll overflow-x-auto">
        <div className="flex min-w-[860px] flex-col gap-2">
          <div className="grid grid-cols-[240px_1fr] items-end gap-3">
            <div className="text-xs font-bold text-muted-foreground uppercase">
              {t('timeline.topic')}
            </div>
            <div className="grid grid-cols-12 gap-1">
              {MONTHS.map((value) => (
                <div
                  key={value}
                  data-testid={`month-${value}`}
                  aria-current={value === currentMonth ? 'date' : undefined}
                  // Stryker disable next-line all: styling only; aria-current carries the highlight.
                  className={monthClass(value === currentMonth)}
                >
                  {month(value)}
                </div>
              ))}
            </div>
          </div>

          {topics.map((topic) => (
            <div key={topic.id} className="grid grid-cols-[240px_1fr] items-center gap-3">
              <button
                type="button"
                aria-pressed={topic.id === selectedId}
                onClick={() => onSelect(topic.id)}
                // Stryker disable next-line all: styling only; aria-pressed carries the selection.
                className={rowClass(topic.id === selectedId)}
              >
                <span className="truncate text-sm font-extrabold text-foreground">
                  {topic.title}
                </span>
                <span className="flex flex-wrap items-center gap-1.5">
                  <StatusPill status={topic.status} />
                  <span className="text-xs text-muted-foreground">
                    {topic.done}/{topic.total}
                  </span>
                  {topic.overdue && (
                    <span className="inline-flex items-center gap-1 rounded-full bg-[#e8875a]/15 px-2 py-0.5 text-xs font-extrabold text-[#f3a57f]">
                      <AlertTriangle className="size-3" aria-hidden="true" />
                      {t('timeline.overdue')}
                    </span>
                  )}
                </span>
              </button>
              <div className="grid h-full grid-cols-12 items-center gap-1 rounded-lg bg-muted/30 py-2">
                <div
                  role="img"
                  aria-label={barLabel(topic)}
                  title={topic.currentSubtopic?.title}
                  data-status={topic.status}
                  data-overdue={topic.overdue}
                  style={{ gridColumn: `${topic.startMonth} / ${topic.endMonth + 1}` }}
                  className={barClass(topic)}
                >
                  {topic.currentSubtopic && (
                    <span
                      data-testid="bar-current"
                      className="flex min-w-0 items-center gap-1 text-xs font-bold text-foreground [text-shadow:0_1px_2px_rgba(0,0,0,0.6)]"
                    >
                      <Play className="size-3 shrink-0 fill-current" aria-hidden="true" />
                      <span className="truncate">{topic.currentSubtopic.title}</span>
                    </span>
                  )}
                </div>
              </div>
            </div>
          ))}

          {topics.length === 0 && (
            <p className="py-6 text-center text-sm text-muted-foreground">
              {t('timeline.noTopics', { year })}
            </p>
          )}
        </div>
      </div>
    </section>
  )
}
