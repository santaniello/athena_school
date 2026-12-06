import { useRef, useState } from 'react'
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
import { MONTHS } from './styles'
import { PlanSelect } from './plan-select'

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
  // A save is on its way: the editors wait for it and the refreshed topic, so
  // no update is built from a topic the previous one already changed.
  const [saving, setSaving] = useState(false)
  const savingRef = useRef(false)

  const current: StudyPlanTopicInput = {
    title: topic.title,
    startMonth: topic.startMonth,
    endMonth: topic.endMonth,
    status: topic.status,
  }

  // The title sent is always the one on screen, so a status or month change
  // never brings back a title the user has just replaced.
  async function update(change: Partial<StudyPlanTopicInput> = {}): Promise<boolean> {
    if (savingRef.current) return false
    savingRef.current = true
    setSaving(true)
    setError(null)
    try {
      await updateStudyPlanTopic(topic.id, { ...current, title: title.trim(), ...change })
      await onChanged()
      return true
    } catch (err) {
      setError(studyPlanErrorMessage(err))
      return false
    } finally {
      savingRef.current = false
      setSaving(false)
    }
  }

  // The backend trims the title, so compare and show it trimmed: a trailing
  // space never makes every later blur save again. Text typed while it saved
  // stays as typed.
  async function saveTitle() {
    const sent = title
    const trimmed = sent.trim()
    if (trimmed === topic.title) return
    if (await update()) setTitle((typed) => (typed === sent ? trimmed : typed))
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

  const months: [string, string][] = MONTHS.map((month) => [String(month), t(`months.${month}`)])
  const monthSelect = (label: string, value: number, key: 'startMonth' | 'endMonth') => (
    <PlanSelect
      label={label}
      value={String(value)}
      options={months}
      onChange={(next) => void update({ [key]: Number(next) })}
      disabled={saving}
    />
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
            onBlur={() => void saveTitle()}
            onKeyDown={(event) => {
              if (event.key === 'Enter') void saveTitle()
            }}
            className="font-heading h-10 text-xl font-bold text-foreground normal-case"
          />
        </label>
        {monthSelect(t('detail.start'), topic.startMonth, 'startMonth')}
        {monthSelect(t('detail.end'), topic.endMonth, 'endMonth')}
        <PlanSelect<StudyPlanStatus>
          label={t('detail.status')}
          value={topic.status}
          options={STUDY_PLAN_STATUSES.map((status) => [status, t(`status.${status}`)])}
          onChange={(status) => void update({ status })}
          disabled={saving}
        />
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
