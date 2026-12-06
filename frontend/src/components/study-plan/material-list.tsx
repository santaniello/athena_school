import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ExternalLink, Pencil, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  MATERIAL_KINDS,
  addStudyPlanMaterial,
  deleteStudyPlanMaterial,
  openStudyPlanLink,
  studyPlanErrorMessage,
  updateStudyPlanMaterial,
  type MaterialKind,
  type StudyPlanMaterialInput,
  type StudyPlanTopic,
} from '@/lib/study-plan'
import { ErrorText } from './shared'
import { PlanSelect } from './plan-select'

const EMPTY_FORM: StudyPlanMaterialInput = { kind: 'COURSE', title: '', url: '' }

interface MaterialListProps {
  topic: StudyPlanTopic
  // Reads the plan again after a change.
  onChanged: () => Promise<void>
}

// The materials of a topic and one form that adds a material or, after Edit,
// saves the chosen one. The link is validated by the backend only: its error
// shows on the form and nothing is saved.
export function MaterialList({ topic, onChanged }: MaterialListProps) {
  const { t } = useTranslation('studyPlan')
  const [form, setForm] = useState<StudyPlanMaterialInput>(EMPTY_FORM)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  // A save is on its way: no second submit and no switching to another edit,
  // so its completion never clears a draft started meanwhile.
  const [saving, setSaving] = useState(false)

  function reset() {
    setForm(EMPTY_FORM)
    setEditingId(null)
    setError(null)
  }

  async function save(event: FormEvent) {
    event.preventDefault()
    if (saving) return
    setSaving(true)
    try {
      if (editingId) await updateStudyPlanMaterial(editingId, form)
      else await addStudyPlanMaterial(topic.id, form)
    } catch (err) {
      setError(studyPlanErrorMessage(err))
      return
    } finally {
      setSaving(false)
    }
    reset()
    await onChanged()
  }

  async function remove(materialId: string) {
    setError(null)
    try {
      await deleteStudyPlanMaterial(materialId)
    } catch (err) {
      setError(studyPlanErrorMessage(err))
      return
    }
    if (materialId === editingId) reset()
    await onChanged()
  }

  const formLabel = editingId ? t('materials.editLabel') : t('materials.addLabel')
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <h3 className="text-base font-extrabold text-foreground">{t('materials.title')}</h3>

      {topic.materials.length === 0 && (
        <p className="text-sm text-muted-foreground">{t('materials.empty')}</p>
      )}

      <ul className="flex flex-col gap-1.5">
        {topic.materials.map((material) => (
          <li
            key={material.id}
            className="flex items-center gap-2.5 rounded-lg border border-border px-2.5 py-2"
          >
            <span className="shrink-0 rounded-md bg-muted px-2 py-0.5 text-xs font-bold text-muted-foreground">
              {t(`materials.kinds.${material.kind}`)}
            </span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-sm font-bold text-foreground">{material.title}</span>
              {material.url ? (
                <button
                  type="button"
                  onClick={() => openStudyPlanLink(material.url)}
                  className="flex cursor-pointer items-center gap-1 truncate text-left text-xs text-primary hover:underline"
                >
                  <span className="truncate">{material.url}</span>
                  <ExternalLink className="size-3 shrink-0" aria-hidden="true" />
                </button>
              ) : (
                <span className="text-xs text-muted-foreground">{t('materials.noLink')}</span>
              )}
            </span>
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={t('materials.editLabel')}
              disabled={saving}
              onClick={() => {
                setEditingId(material.id)
                setForm({ kind: material.kind, title: material.title, url: material.url })
                setError(null)
              }}
            >
              <Pencil aria-hidden="true" />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={t('materials.removeLabel')}
              onClick={() => void remove(material.id)}
            >
              <Trash2 aria-hidden="true" />
            </Button>
          </li>
        ))}
      </ul>

      <form
        aria-label={formLabel}
        onSubmit={(event) => void save(event)}
        className="flex flex-col gap-2.5 rounded-xl border border-dashed border-border p-3"
      >
        <div className="flex flex-wrap gap-2.5">
          <PlanSelect<MaterialKind>
            label={t('materials.kind')}
            value={form.kind}
            options={MATERIAL_KINDS.map((kind) => [kind, t(`materials.kinds.${kind}`)])}
            onChange={(kind) => setForm({ ...form, kind })}
          />
          <label className="flex min-w-40 flex-1 flex-col gap-1 text-xs font-bold text-muted-foreground">
            {t('materials.name')}
            <Input
              value={form.title}
              onChange={(event) => setForm({ ...form, title: event.target.value })}
            />
          </label>
        </div>
        <label className="flex flex-col gap-1 text-xs font-bold text-muted-foreground">
          {t('materials.link')}
          {/* A plain text input: the backend, not the browser, validates the link. */}
          <Input
            type="text"
            inputMode="url"
            placeholder="https://"
            value={form.url}
            onChange={(event) => setForm({ ...form, url: event.target.value })}
          />
        </label>
        <ErrorText message={error} />
        <div className="flex justify-end gap-2">
          {editingId && (
            <Button type="button" variant="ghost" onClick={reset}>
              {t('materials.cancel')}
            </Button>
          )}
          <Button type="submit" variant="outline" disabled={saving}>
            {editingId ? t('materials.save') : t('materials.add')}
          </Button>
        </div>
      </form>
    </div>
  )
}
