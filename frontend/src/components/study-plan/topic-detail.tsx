import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { AlertTriangle, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  STUDY_PLAN_STATUSES,
  deleteStudyPlanTopic,
  studyPlanErrorMessage,
  updateStudyPlanTopic,
  type StudyPlanStatus,
  type StudyPlanTopic,
  type StudyPlanTopicInput,
} from '@/lib/study-plan'
import { ConfirmDialog } from './confirm-dialog'
import { MaterialList } from './material-list'
import { SubtopicList } from './subtopic-list'
import { ErrorText } from './shared'
import { MONTHS, SELECT_CLASS } from './styles'

interface TopicDetailProps {
  topic: StudyPlanTopic
  // Reads the plan again after a change.
  onChanged: () => Promise<void>
  onSuggestCompletion: () => void
}

// The selected topic: its title, months (of the shown year only), status,
// delete, the overdue notice, its checklist and its materials. Remount it per
// topic (key) so the title being typed never leaks into another topic.
export function TopicDetail({ topic, onChanged, onSuggestCompletion }: TopicDetailProps) {
  const { t } = useTranslation('studyPlan')
  const [title, setTitle] = useState(topic.title)
  const [error, setError] = useState<string | null>(null)
  const [confirmDelete, setConfirmDelete] = useState(false)

  const current: StudyPlanTopicInput = {
    title: topic.title,
    startMonth: topic.startMonth,
    endMonth: topic.endMonth,
    status: topic.status,
  }

  async function update(change: Partial<StudyPlanTopicInput>) {
    setError(null)
    try {
      await updateStudyPlanTopic(topic.id, { ...current, ...change })
    } catch (err) {
      setError(studyPlanErrorMessage(err))
      return
    }
    await onChanged()
  }

  function saveTitle() {
    if (title !== topic.title) void update({ title })
  }

  async function remove() {
    setError(null)
    try {
      await deleteStudyPlanTopic(topic.id)
    } catch (err) {
      setError(studyPlanErrorMessage(err))
      return
    }
    await onChanged()
  }

  const monthSelect = (label: string, value: number, key: 'startMonth' | 'endMonth') => (
    <label className="flex flex-col gap-1 text-xs font-bold text-muted-foreground">
      {label}
      <select
        className={SELECT_CLASS}
        value={value}
        onChange={(event) => void update({ [key]: Number(event.target.value) })}
      >
        {MONTHS.map((month) => (
          <option key={month} value={month}>
            {t(`months.${month}`)}
          </option>
        ))}
      </select>
    </label>
  )

  return (
    <section
      aria-label={t('detail.label')}
      className="flex flex-col gap-5 rounded-2xl border border-border bg-card p-5"
    >
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-56 flex-1 flex-col gap-1 text-xs font-bold text-muted-foreground uppercase">
          {t('detail.topic')}
          <Input
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            onBlur={saveTitle}
            onKeyDown={(event) => {
              if (event.key === 'Enter') saveTitle()
            }}
            className="font-heading h-10 text-xl font-bold text-foreground normal-case"
          />
        </label>
        {monthSelect(t('detail.start'), topic.startMonth, 'startMonth')}
        {monthSelect(t('detail.end'), topic.endMonth, 'endMonth')}
        <label className="flex flex-col gap-1 text-xs font-bold text-muted-foreground">
          {t('detail.status')}
          <select
            className={SELECT_CLASS}
            value={topic.status}
            onChange={(event) => void update({ status: event.target.value as StudyPlanStatus })}
          >
            {STUDY_PLAN_STATUSES.map((status) => (
              <option key={status} value={status}>
                {t(`status.${status}`)}
              </option>
            ))}
          </select>
        </label>
        <Button
          type="button"
          variant="destructive"
          aria-label={t('detail.deleteLabel')}
          onClick={() => setConfirmDelete(true)}
        >
          <Trash2 aria-hidden="true" />
          {t('detail.delete')}
        </Button>
      </div>

      <ErrorText message={error} />

      {topic.overdue && (
        <p className="flex items-center gap-2 rounded-lg bg-[#e8875a]/10 px-3 py-2 text-sm text-[#f3a57f]">
          <AlertTriangle className="size-4 shrink-0" aria-hidden="true" />
          {t('detail.overdue', { month: t(`months.${topic.endMonth}`) })}
        </p>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <SubtopicList
          topic={topic}
          onChanged={onChanged}
          onSuggestCompletion={onSuggestCompletion}
        />
        <MaterialList key={topic.id} topic={topic} onChanged={onChanged} />
      </div>

      <ConfirmDialog
        open={confirmDelete}
        title={t('detail.deleteTitle', { topic: topic.title })}
        description={t('detail.deleteDescription')}
        cancel={t('detail.deleteCancel')}
        confirm={t('detail.deleteConfirm')}
        destructive
        onCancel={() => setConfirmDelete(false)}
        onConfirm={() => void remove()}
      />
    </section>
  )
}
