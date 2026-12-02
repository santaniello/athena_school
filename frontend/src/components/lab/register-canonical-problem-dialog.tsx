import { useRef, useState, type FormEvent } from 'react'
import { Loader2, Sparkles } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Label } from '@/components/ui/label'
import {
  CHALLENGE_DIFFICULTIES,
  cancelChallengeGeneration,
  draftCanonicalProblem,
  difficultyLabel,
  exerciseErrorCode,
  exerciseErrorField,
  exerciseErrorMessage,
  generateCanonicalChallenge,
  registerCanonicalProblem,
  type ChallengeDifficulty,
} from '@/lib/exercise'
import { useTranslation } from 'react-i18next'

interface RegisterCanonicalProblemDialogProps {
  open: boolean
  // Closes a dialog whose problem was not stored.
  onClose: () => void
  // The problem was stored and the dialog is done (with or without its challenge):
  // the screen closes it and reads the list again.
  onRegistered: () => void
}

const CORE_LINES = 4
// The form fields the backend can name in a rule that broke.
const FIELD_ERRORS = ['name', 'summary', 'level', 'core', 'scale']

interface FormError {
  message: string
  // The form field the error is about; '' for an error about none.
  field: string
}

// The registration form of a canonical problem. Nothing is validated here: the
// backend owns every rule and names the field that broke one. See
// specs/phases/phase-07-improve-arch-lab/04-registered-canonical-problems.md.
// Once the problem is stored, the challenge at its own level is generated right
// away, with the dialog open and a Cancel (spec 7.6). The problem stays whatever
// the generation does.
export function RegisterCanonicalProblemDialog({
  open,
  ...rest
}: RegisterCanonicalProblemDialogProps) {
  return open ? <RegisterContent {...rest} /> : null
}

function RegisterContent({
  onClose,
  onRegistered,
}: Omit<RegisterCanonicalProblemDialogProps, 'open'>) {
  const { t } = useTranslation()
  const [nameEn, setNameEn] = useState('')
  const [namePt, setNamePt] = useState('')
  const [summaryEn, setSummaryEn] = useState('')
  const [summaryPt, setSummaryPt] = useState('')
  const [level, setLevel] = useState<ChallengeDifficulty | ''>('INTERMEDIATE')
  const [core, setCore] = useState<string[]>(Array(CORE_LINES).fill(''))
  const [scaleBeginner, setScaleBeginner] = useState('')
  const [scaleIntermediate, setScaleIntermediate] = useState('')
  const [scaleAdvanced, setScaleAdvanced] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<FormError | null>(null)
  // True once the problem is stored: the form is closed to edits from then on.
  const [saved, setSaved] = useState(false)
  // True while the challenge of the stored problem is being generated.
  const [generating, setGenerating] = useState(false)
  // The generation did not run because another one holds the slot.
  const [generationSkipped, setGenerationSkipped] = useState(false)
  const [referenceName, setReferenceName] = useState('')
  const [referenceUrl, setReferenceUrl] = useState('')
  const [filling, setFilling] = useState(false)
  // Set when Cancel is clicked: the answer of that fill must not replace the fields,
  // even if it arrives before the backend noticed the cancellation.
  const fillCancelled = useRef(false)
  // Set when the dialog is closed before the problem was stored.
  const closed = useRef(false)
  const [referenceUnread, setReferenceUnread] = useState(false)

  const invalid = (...fields: string[]) =>
    error && fields.includes(error.field) ? true : undefined

  function toFormError(err: unknown): FormError {
    const field = exerciseErrorField(err)
    if (exerciseErrorCode(err) === 'invalid_canonical_problem' && FIELD_ERRORS.includes(field)) {
      return { message: t(`canonical.form.fieldErrors.${field}`), field }
    }
    return { message: exerciseErrorMessage(err), field }
  }

  // Fills every field from the model's draft. The user reviews and edits all of
  // it before saving; a cancelled fill leaves what was typed untouched.
  async function handleFill() {
    setError(null)
    setReferenceUnread(false)
    fillCancelled.current = false
    setFilling(true)
    try {
      const draft = await draftCanonicalProblem(referenceName, referenceUrl)
      if (fillCancelled.current) return
      setNameEn(draft.nameEn)
      setNamePt(draft.namePt)
      setSummaryEn(draft.summaryEn)
      setSummaryPt(draft.summaryPt)
      // An invalid level stays empty for the user to choose (spec 7.5 decision 3).
      setLevel(draft.level)
      setCore(
        Array.from(
          { length: Math.max(CORE_LINES, draft.core.length) },
          (_, i) => draft.core[i] ?? '',
        ),
      )
      setScaleBeginner(draft.scaleBeginner)
      setScaleIntermediate(draft.scaleIntermediate)
      setScaleAdvanced(draft.scaleAdvanced)
      setReferenceUnread(draft.referenceUnread)
    } catch (err) {
      if (!fillCancelled.current && exerciseErrorCode(err) !== 'cancelled')
        setError({ message: exerciseErrorMessage(err), field: '' })
    } finally {
      setFilling(false)
    }
  }

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setSaving(true)
    let id: string
    try {
      id = await registerCanonicalProblem({
        nameEn,
        namePt,
        summaryEn,
        summaryPt,
        level,
        core: core.filter((line) => line.trim() !== ''),
        scaleBeginner,
        scaleIntermediate,
        scaleAdvanced,
      })
    } catch (err) {
      setError(toFormError(err))
      setSaving(false)
      return
    }
    if (closed.current) {
      // The problem is stored; the screen only has to read the list again.
      onRegistered()
      return
    }
    setSaving(false)
    setSaved(true)
    setGenerating(true)
    try {
      // The backend refuses an empty level, so a stored problem has a valid one.
      await generateCanonicalChallenge(id, level as ChallengeDifficulty)
      onRegistered()
    } catch (err) {
      setGenerating(false)
      const code = exerciseErrorCode(err)
      if (code === 'cancelled') onRegistered()
      else if (code === 'generation_in_progress') setGenerationSkipped(true)
      else setError({ message: exerciseErrorMessage(err), field: '' })
    }
  }

  // Once the problem is stored every way out leaves it in the list; closing while
  // its challenge is generating stops only that generation.
  function handleClose() {
    if (!saved) {
      // Closed while the problem is still being stored: it will be stored anyway, but
      // its generation must not start with no dialog to show or stop it.
      closed.current = true
      onClose()
      return
    }
    if (generating) void cancelChallengeGeneration()
    onRegistered()
  }

  return (
    <Dialog open onOpenChange={(nextOpen) => !nextOpen && handleClose()}>
      <DialogContent
        closeLabel={t('common.close')}
        className="max-h-[90vh] overflow-y-auto sm:max-w-4xl"
      >
        <DialogHeader>
          <DialogTitle>{t('canonical.form.title')}</DialogTitle>
          <DialogDescription>{t('canonical.form.description')}</DialogDescription>
        </DialogHeader>

        <section
          aria-label={t('canonical.form.assist.title')}
          className="space-y-2 rounded-lg border p-3"
        >
          <p className="text-xs text-muted-foreground">{t('canonical.form.assist.hint')}</p>
          <TextField
            id="problem-reference-name"
            label={t('canonical.form.assist.name')}
            hint={t('canonical.form.hints.assistName')}
            value={referenceName}
            onChange={setReferenceName}
            invalid={undefined}
          />
          <TextField
            id="problem-reference-url"
            label={t('canonical.form.assist.url')}
            hint={t('canonical.form.hints.assistUrl')}
            value={referenceUrl}
            onChange={setReferenceUrl}
            invalid={undefined}
          />
          {filling ? (
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                fillCancelled.current = true
                void cancelChallengeGeneration()
              }}
            >
              <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              {t('canonical.form.assist.cancel')}
            </Button>
          ) : (
            <Button
              type="button"
              variant="outline"
              disabled={saving || saved || referenceName.trim() === ''}
              onClick={() => void handleFill()}
            >
              <Sparkles className="size-4" aria-hidden="true" />
              {t('canonical.form.assist.fill')}
            </Button>
          )}
          {referenceUnread && (
            <p role="status" className="text-xs text-muted-foreground">
              {t('canonical.form.assist.unread')}
            </p>
          )}
        </section>

        <form
          id="register-canonical-problem"
          onSubmit={(event) => void handleSubmit(event)}
          className="grid gap-3 sm:grid-cols-2"
        >
          <fieldset disabled={saved} className="contents">
            <TextField
              id="problem-name-en"
              label={t('canonical.form.nameEn')}
              hint={t('canonical.form.hints.nameEn')}
              value={nameEn}
              onChange={setNameEn}
              invalid={invalid('name')}
            />
            <TextField
              id="problem-name-pt"
              label={t('canonical.form.namePt')}
              hint={t('canonical.form.hints.namePt')}
              value={namePt}
              onChange={setNamePt}
              invalid={invalid('name')}
            />
            <TextField
              id="problem-summary-en"
              label={t('canonical.form.summaryEn')}
              hint={t('canonical.form.hints.summaryEn')}
              value={summaryEn}
              onChange={setSummaryEn}
              invalid={invalid('summary')}
            />
            <TextField
              id="problem-summary-pt"
              label={t('canonical.form.summaryPt')}
              hint={t('canonical.form.hints.summaryPt')}
              value={summaryPt}
              onChange={setSummaryPt}
              invalid={invalid('summary')}
            />

            <div className="space-y-1.5">
              <Label htmlFor="problem-level">{t('canonical.form.level')}</Label>
              <Select
                value={level}
                onValueChange={(value) => setLevel(value as ChallengeDifficulty)}
              >
                <SelectTrigger
                  id="problem-level"
                  aria-label={t('canonical.form.level')}
                  aria-invalid={invalid('level')}
                  className="w-full"
                >
                  <SelectValue placeholder={t('canonical.form.levelPlaceholder')} />
                </SelectTrigger>
                <SelectContent>
                  {CHALLENGE_DIFFICULTIES.map((value) => (
                    <SelectItem key={value} value={value}>
                      {difficultyLabel(value)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <p className="text-xs text-muted-foreground">{t('canonical.form.hints.level')}</p>
            </div>

            <fieldset className="space-y-1.5 sm:col-span-2">
              <legend className="text-sm font-medium">{t('canonical.form.core')}</legend>
              <p className="text-xs text-muted-foreground">{t('canonical.form.coreHint')}</p>
              {core.map((line, index) => (
                <Input
                  key={index}
                  aria-label={t('canonical.form.coreLine', { n: index + 1 })}
                  aria-invalid={invalid('core')}
                  value={line}
                  onChange={(event) =>
                    setCore(
                      core.map((current, at) => (at === index ? event.target.value : current)),
                    )
                  }
                />
              ))}
            </fieldset>

            <div className="grid gap-3 sm:col-span-2 sm:grid-cols-3">
              <TextField
                id="problem-scale-beginner"
                label={t('canonical.form.scaleBeginner')}
                hint={t('canonical.form.hints.scaleBeginner')}
                value={scaleBeginner}
                onChange={setScaleBeginner}
                invalid={invalid('scale')}
              />
              <TextField
                id="problem-scale-intermediate"
                label={t('canonical.form.scaleIntermediate')}
                hint={t('canonical.form.hints.scaleIntermediate')}
                value={scaleIntermediate}
                onChange={setScaleIntermediate}
                invalid={invalid('scale')}
              />
              <TextField
                id="problem-scale-advanced"
                label={t('canonical.form.scaleAdvanced')}
                hint={t('canonical.form.hints.scaleAdvanced')}
                value={scaleAdvanced}
                onChange={setScaleAdvanced}
                invalid={invalid('scale')}
              />
            </div>
          </fieldset>
        </form>

        {saved && (
          <div role="status" className="space-y-2 rounded-lg border p-3 text-sm">
            <p>
              {generating
                ? t('canonical.form.generate.saved', {
                    level: difficultyLabel(level as ChallengeDifficulty),
                  })
                : generationSkipped
                  ? t('canonical.form.generate.skipped')
                  : t('canonical.form.generate.savedNotGenerated')}
            </p>
            {generating && (
              <Button
                type="button"
                variant="outline"
                onClick={() => void cancelChallengeGeneration()}
              >
                <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                {t('canonical.form.generate.cancel')}
              </Button>
            )}
          </div>
        )}

        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error.message}
          </p>
        )}

        <DialogFooter>
          {!generating && (
            <Button type="button" variant="outline" onClick={handleClose}>
              {saved ? t('common.close') : t('common.cancel')}
            </Button>
          )}
          <Button
            type="submit"
            form="register-canonical-problem"
            disabled={saving || saved || filling}
          >
            {saving && <Loader2 className="size-4 animate-spin" aria-hidden="true" />}
            {t('canonical.form.submit')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

interface TextFieldProps {
  id: string
  label: string
  value: string
  onChange: (value: string) => void
  invalid: true | undefined
  // An example of how to fill the field, shown under it.
  hint?: string
}

function TextField({ id, label, value, onChange, invalid, hint }: TextFieldProps) {
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        value={value}
        aria-invalid={invalid}
        aria-describedby={hint ? `${id}-hint` : undefined}
        onChange={(event) => onChange(event.target.value)}
      />
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  )
}
