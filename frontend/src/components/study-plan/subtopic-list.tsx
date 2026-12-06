import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ArrowDown, ArrowUp, Pause, Pencil, Play, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  addStudyPlanSubtopic,
  deleteStudyPlanSubtopic,
  moveStudyPlanSubtopic,
  renameStudyPlanSubtopic,
  startStudyPlanSubtopic,
  stopStudyPlanSubtopic,
  studyPlanErrorMessage,
  toggleStudyPlanSubtopic,
  type StudyPlanTopic,
  type SubtopicStatus,
} from '@/lib/study-plan'
import { ErrorText } from './shared'

// Stryker disable all: pure styling of a done or in-progress item, checked by
// eye; data-status carries the state the tests assert.
function labelClass(status: SubtopicStatus): string {
  if (status === 'DONE') return 'flex-1 text-sm text-muted-foreground line-through'
  if (status === 'IN_PROGRESS') return 'flex-1 text-sm font-extrabold text-foreground'
  return 'flex-1 text-sm text-foreground'
}

function itemClass(status: SubtopicStatus): string {
  return status === 'IN_PROGRESS'
    ? 'flex items-center gap-2 rounded-lg border border-primary bg-primary/10 px-2.5 py-1.5'
    : 'flex items-center gap-2 rounded-lg border border-border px-2.5 py-1.5'
}
// Stryker restore all

interface SubtopicListProps {
  topic: StudyPlanTopic
  // Reads the plan again after a change.
  onChanged: () => Promise<void>
  // The backend says the check completed the checklist of a topic not yet Done.
  onSuggestCompletion: () => void
}

// The topic's checklist, in the user's order: check, start or stop (one in
// progress per topic), move, rename, remove and add at the end. The order, the
// single in-progress rule and the completion suggestion come from the backend.
export function SubtopicList({ topic, onChanged, onSuggestCompletion }: SubtopicListProps) {
  const { t } = useTranslation('studyPlan')
  const [newTitle, setNewTitle] = useState('')
  const [editing, setEditing] = useState<{ id: string; title: string } | null>(null)
  const [error, setError] = useState<string | null>(null)

  async function run(action: () => Promise<void>): Promise<boolean> {
    setError(null)
    try {
      await action()
      await onChanged()
      return true
    } catch (err) {
      setError(studyPlanErrorMessage(err))
      return false
    }
  }

  async function toggle(subtopicId: string) {
    setError(null)
    try {
      const { suggestCompletion } = await toggleStudyPlanSubtopic(topic.id, subtopicId)
      await onChanged()
      if (suggestCompletion) onSuggestCompletion()
    } catch (err) {
      setError(studyPlanErrorMessage(err))
    }
  }

  async function add(event: FormEvent) {
    event.preventDefault()
    const submitted = newTitle
    // Clear only the title that was sent, never one typed while it was saving.
    if (await run(() => addStudyPlanSubtopic(topic.id, submitted)))
      setNewTitle((typed) => (typed === submitted ? '' : typed))
  }

  async function rename(event: FormEvent) {
    event.preventDefault()
    // Stryker disable next-line ConditionalExpression: the rename form only exists while a subtopic is being edited.
    if (!editing) return
    const saved = editing
    // Close only the edit that was saved, never one opened or changed while it
    // was saving: every keystroke or Rename click makes a new editing object.
    if (await run(() => renameStudyPlanSubtopic(topic.id, saved.id, saved.title)))
      setEditing((open) => (open === saved ? null : open))
  }

  const last = topic.subtopics.length - 1
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <div className="flex items-baseline justify-between gap-3">
        <h3 className="text-base font-extrabold text-foreground">{t('subtopics.title')}</h3>
        <span className="text-xs text-muted-foreground">
          {t('subtopics.progress', { done: topic.done, total: topic.total })}
        </span>
      </div>

      {topic.subtopics.length === 0 && (
        <p className="text-sm text-muted-foreground">{t('subtopics.empty')}</p>
      )}

      <ol className="flex flex-col gap-1.5">
        {topic.subtopics.map((subtopic, index) => (
          <li
            key={subtopic.id}
            data-status={subtopic.status}
            // Stryker disable next-line all: styling only; data-status carries the state.
            className={itemClass(subtopic.status)}
          >
            <input
              type="checkbox"
              id={`subtopic-${subtopic.id}`}
              checked={subtopic.status === 'DONE'}
              onChange={() => void toggle(subtopic.id)}
              // The label gives way to the rename form while editing; keep the name.
              aria-label={subtopic.title}
              className="app-checkbox size-4 shrink-0"
            />
            {editing?.id === subtopic.id ? (
              <form onSubmit={(event) => void rename(event)} className="flex flex-1 gap-2">
                <Input
                  aria-label={t('subtopics.rename')}
                  value={editing.title}
                  onChange={(event) => setEditing({ id: subtopic.id, title: event.target.value })}
                  autoFocus
                />
                <Button type="submit" size="sm">
                  {t('subtopics.save')}
                </Button>
              </form>
            ) : (
              <label htmlFor={`subtopic-${subtopic.id}`} className={labelClass(subtopic.status)}>
                {subtopic.title}
              </label>
            )}
            {subtopic.status === 'IN_PROGRESS' && (
              <>
                <span className="shrink-0 rounded-full bg-primary px-2 py-0.5 text-xs font-extrabold text-primary-foreground">
                  {t('subtopics.inProgress')}
                </span>
                <Button
                  type="button"
                  variant="outline"
                  size="xs"
                  aria-label={t('subtopics.stopLabel', { title: subtopic.title })}
                  onClick={() => void run(() => stopStudyPlanSubtopic(topic.id, subtopic.id))}
                >
                  <Pause aria-hidden="true" />
                  {t('subtopics.stop')}
                </Button>
              </>
            )}
            {subtopic.status === 'PENDING' && (
              <Button
                type="button"
                variant="ghost"
                size="xs"
                aria-label={t('subtopics.startLabel', { title: subtopic.title })}
                onClick={() => void run(() => startStudyPlanSubtopic(topic.id, subtopic.id))}
              >
                <Play aria-hidden="true" />
                {t('subtopics.start')}
              </Button>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={t('subtopics.up')}
              disabled={index === 0}
              onClick={() => void run(() => moveStudyPlanSubtopic(topic.id, subtopic.id, 'UP'))}
            >
              <ArrowUp aria-hidden="true" />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={t('subtopics.down')}
              disabled={index === last}
              onClick={() => void run(() => moveStudyPlanSubtopic(topic.id, subtopic.id, 'DOWN'))}
            >
              <ArrowDown aria-hidden="true" />
            </Button>
            {editing?.id !== subtopic.id && (
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={t('subtopics.rename')}
                onClick={() => setEditing({ id: subtopic.id, title: subtopic.title })}
              >
                <Pencil aria-hidden="true" />
              </Button>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={t('subtopics.remove')}
              onClick={() => void run(() => deleteStudyPlanSubtopic(topic.id, subtopic.id))}
            >
              <X aria-hidden="true" />
            </Button>
          </li>
        ))}
      </ol>

      <form onSubmit={(event) => void add(event)} className="flex gap-2">
        <Input
          aria-label={t('subtopics.newLabel')}
          placeholder={t('subtopics.newPlaceholder')}
          value={newTitle}
          onChange={(event) => setNewTitle(event.target.value)}
        />
        <Button type="submit" variant="outline" aria-label={t('subtopics.addLabel')}>
          {t('subtopics.add')}
        </Button>
      </form>
      <ErrorText message={error} />
    </div>
  )
}
