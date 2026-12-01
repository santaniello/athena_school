import { useState, type FormEvent } from 'react'
import { Loader2 } from 'lucide-react'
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
import { Label } from '@/components/ui/label'
import {
  CHALLENGE_DIFFICULTIES,
  difficultyLabel,
  exerciseErrorCode,
  exerciseErrorField,
  exerciseErrorMessage,
  registerCanonicalProblem,
  type ChallengeDifficulty,
} from '@/lib/exercise'
import { useTranslation } from 'react-i18next'

interface RegisterCanonicalProblemDialogProps {
  open: boolean
  onClose: () => void
  // The problem was stored: the screen reads the list again.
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
  const [level, setLevel] = useState<ChallengeDifficulty>('INTERMEDIATE')
  const [core, setCore] = useState<string[]>(Array(CORE_LINES).fill(''))
  const [scaleBeginner, setScaleBeginner] = useState('')
  const [scaleIntermediate, setScaleIntermediate] = useState('')
  const [scaleAdvanced, setScaleAdvanced] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<FormError | null>(null)

  const invalid = (...fields: string[]) =>
    error && fields.includes(error.field) ? true : undefined

  function toFormError(err: unknown): FormError {
    const field = exerciseErrorField(err)
    if (exerciseErrorCode(err) === 'invalid_canonical_problem' && FIELD_ERRORS.includes(field)) {
      return { message: t(`canonical.form.fieldErrors.${field}`), field }
    }
    return { message: exerciseErrorMessage(err), field }
  }

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setSaving(true)
    try {
      await registerCanonicalProblem({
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
      onRegistered()
    } catch (err) {
      setError(toFormError(err))
      setSaving(false)
    }
  }

  return (
    <Dialog open onOpenChange={(nextOpen) => !nextOpen && onClose()}>
      <DialogContent
        closeLabel={t('common.close')}
        className="max-h-[90vh] overflow-y-auto sm:max-w-xl"
      >
        <DialogHeader>
          <DialogTitle>{t('canonical.form.title')}</DialogTitle>
          <DialogDescription>{t('canonical.form.description')}</DialogDescription>
        </DialogHeader>

        <form
          id="register-canonical-problem"
          onSubmit={(event) => void handleSubmit(event)}
          className="space-y-3"
        >
          <TextField
            id="problem-name-en"
            label={t('canonical.form.nameEn')}
            value={nameEn}
            onChange={setNameEn}
            invalid={invalid('name')}
          />
          <TextField
            id="problem-name-pt"
            label={t('canonical.form.namePt')}
            value={namePt}
            onChange={setNamePt}
            invalid={invalid('name')}
          />
          <TextField
            id="problem-summary-en"
            label={t('canonical.form.summaryEn')}
            value={summaryEn}
            onChange={setSummaryEn}
            invalid={invalid('summary')}
          />
          <TextField
            id="problem-summary-pt"
            label={t('canonical.form.summaryPt')}
            value={summaryPt}
            onChange={setSummaryPt}
            invalid={invalid('summary')}
          />

          <div className="space-y-1.5">
            <Label htmlFor="problem-level">{t('canonical.form.level')}</Label>
            <select
              id="problem-level"
              value={level}
              aria-invalid={invalid('level')}
              onChange={(event) => setLevel(event.target.value as ChallengeDifficulty)}
              className="h-8 w-full rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 aria-invalid:border-destructive dark:bg-input/30"
            >
              {CHALLENGE_DIFFICULTIES.map((value) => (
                <option key={value} value={value}>
                  {difficultyLabel(value)}
                </option>
              ))}
            </select>
          </div>

          <fieldset className="space-y-1.5">
            <legend className="text-sm font-medium">{t('canonical.form.core')}</legend>
            <p className="text-xs text-muted-foreground">{t('canonical.form.coreHint')}</p>
            {core.map((line, index) => (
              <Input
                key={index}
                aria-label={t('canonical.form.coreLine', { n: index + 1 })}
                aria-invalid={invalid('core')}
                value={line}
                onChange={(event) =>
                  setCore(core.map((current, at) => (at === index ? event.target.value : current)))
                }
              />
            ))}
          </fieldset>

          <TextField
            id="problem-scale-beginner"
            label={t('canonical.form.scaleBeginner')}
            value={scaleBeginner}
            onChange={setScaleBeginner}
            invalid={invalid('scale')}
          />
          <TextField
            id="problem-scale-intermediate"
            label={t('canonical.form.scaleIntermediate')}
            value={scaleIntermediate}
            onChange={setScaleIntermediate}
            invalid={invalid('scale')}
          />
          <TextField
            id="problem-scale-advanced"
            label={t('canonical.form.scaleAdvanced')}
            value={scaleAdvanced}
            onChange={setScaleAdvanced}
            invalid={invalid('scale')}
          />
        </form>

        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error.message}
          </p>
        )}

        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="register-canonical-problem" disabled={saving}>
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
}

function TextField({ id, label, value, onChange, invalid }: TextFieldProps) {
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        value={value}
        aria-invalid={invalid}
        onChange={(event) => onChange(event.target.value)}
      />
    </div>
  )
}
