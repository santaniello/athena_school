import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { studyPlanErrorMessage, type StudyPlanTopicInput } from '@/lib/study-plan'
import { ConfirmDialog } from './confirm-dialog'
import { ErrorText } from './shared'
import { MONTHS } from './styles'
import { PlanSelect } from './plan-select'

// Asks whether to mark the topic as Done once the backend says its checklist
// was just completed. Not now changes nothing.
export function CompletionDialog({
  topicTitle,
  onNotNow,
  onMarkDone,
}: {
  topicTitle: string | null
  onNotNow: () => void
  onMarkDone: () => void
}) {
  const { t } = useTranslation('studyPlan')
  return (
    <ConfirmDialog
      open={topicTitle !== null}
      title={t('completion.title')}
      // Stryker disable next-line StringLiteral: the dialog is only open while there is a title.
      description={t('completion.description', { topic: topicTitle ?? '' })}
      cancel={t('completion.notNow')}
      confirm={t('completion.confirm')}
      onCancel={onNotNow}
      onConfirm={onMarkDone}
    />
  )
}

// Confirms deleting the whole plan of the year, naming how many topics go.
export function DeletePlanDialog({
  open,
  year,
  topicCount,
  onCancel,
  onConfirm,
}: {
  open: boolean
  year: number
  topicCount: number
  onCancel: () => void
  onConfirm: () => void
}) {
  const { t } = useTranslation('studyPlan')
  return (
    <ConfirmDialog
      open={open}
      title={t('deletePlan.title', { year })}
      description={t('deletePlan.description', { year, count: topicCount })}
      cancel={t('deletePlan.cancel')}
      confirm={t('deletePlan.confirm')}
      destructive
      onCancel={onCancel}
      onConfirm={onConfirm}
    />
  )
}

// The title and months of a new topic; it starts Not started. The dialog stays
// open with the backend's error when the topic is refused.
export function NewTopicDialog({
  open,
  defaultMonth,
  onCancel,
  onCreate,
}: {
  open: boolean
  defaultMonth: number
  onCancel: () => void
  // Rejects with the backend's error when the topic is refused.
  onCreate: (input: StudyPlanTopicInput) => Promise<void>
}) {
  const { t } = useTranslation('studyPlan')
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onCancel()}>
      <DialogContent closeLabel={t('newTopic.close')}>
        <DialogHeader>
          <DialogTitle>{t('newTopic.title')}</DialogTitle>
        </DialogHeader>
        {open && (
          <NewTopicForm defaultMonth={defaultMonth} onCancel={onCancel} onCreate={onCreate} />
        )}
      </DialogContent>
    </Dialog>
  )
}

function NewTopicForm({
  defaultMonth,
  onCancel,
  onCreate,
}: {
  defaultMonth: number
  onCancel: () => void
  onCreate: (input: StudyPlanTopicInput) => Promise<void>
}) {
  const { t } = useTranslation('studyPlan')
  const [title, setTitle] = useState('')
  const [startMonth, setStartMonth] = useState(defaultMonth)
  const [endMonth, setEndMonth] = useState(defaultMonth)
  const [error, setError] = useState<string | null>(null)
  // Creating is on its way: a second click or Enter never creates a twin.
  const [creating, setCreating] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (creating) return
    setCreating(true)
    try {
      await onCreate({ title, startMonth, endMonth, status: 'NOT_STARTED' })
    } catch (err) {
      setError(studyPlanErrorMessage(err))
    } finally {
      setCreating(false)
    }
  }

  const months: [string, string][] = MONTHS.map((month) => [String(month), t(`months.${month}`)])
  const monthSelect = (label: string, value: number, onPick: (month: number) => void) => (
    <PlanSelect
      label={label}
      value={String(value)}
      options={months}
      onChange={(next) => onPick(Number(next))}
    />
  )

  return (
    <form onSubmit={(event) => void submit(event)} className="flex flex-col gap-4">
      <label className="flex flex-col gap-1 text-xs font-bold text-muted-foreground">
        {t('newTopic.name')}
        <Input value={title} onChange={(event) => setTitle(event.target.value)} autoFocus />
      </label>
      <div className="flex gap-3">
        {monthSelect(t('detail.start'), startMonth, setStartMonth)}
        {monthSelect(t('detail.end'), endMonth, setEndMonth)}
      </div>
      <ErrorText message={error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('newTopic.cancel')}
        </Button>
        <Button type="submit" disabled={creating}>
          {t('newTopic.create')}
        </Button>
      </DialogFooter>
    </form>
  )
}
