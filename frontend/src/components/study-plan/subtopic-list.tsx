import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ArrowDown, ArrowUp, Pencil, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  addStudyPlanSubtopic,
  deleteStudyPlanSubtopic,
  moveStudyPlanSubtopic,
  renameStudyPlanSubtopic,
  studyPlanErrorMessage,
  toggleStudyPlanSubtopic,
  type StudyPlanTopic,
} from '@/lib/study-plan'
import { ErrorText } from './shared'

// Stryker disable all: pure styling of a done item, checked by eye.
function labelClass(done: boolean): string {
  return done
    ? 'flex-1 text-sm text-muted-foreground line-through'
    : 'flex-1 text-sm text-foreground'
}
// Stryker restore all

interface SubtopicListProps {
  topic: StudyPlanTopic
  // Reads the plan again after a change.
  onChanged: () => Promise<void>
  // The backend says the check completed the checklist of a topic not yet Done.
  onSuggestCompletion: () => void
}

// The topic's checklist, in the user's order: check, move, rename, remove and
// add at the end. The order and the completion suggestion come from the backend.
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
    if (await run(() => addStudyPlanSubtopic(topic.id, newTitle))) setNewTitle('')
  }

  async function rename(event: FormEvent) {
    event.preventDefault()
    // Stryker disable next-line ConditionalExpression: the rename form only exists while a subtopic is being edited.
    if (!editing) return
    const { id, title } = editing
    if (await run(() => renameStudyPlanSubtopic(topic.id, id, title))) setEditing(null)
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
            className="flex items-center gap-2 rounded-lg border border-border px-2.5 py-1.5"
          >
            <input
              type="checkbox"
              id={`subtopic-${subtopic.id}`}
              checked={subtopic.done}
              onChange={() => void toggle(subtopic.id)}
              className="size-4 shrink-0 accent-primary"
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
              <label htmlFor={`subtopic-${subtopic.id}`} className={labelClass(subtopic.done)}>
                {subtopic.title}
              </label>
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
