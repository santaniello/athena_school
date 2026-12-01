import { useEffect, useState } from 'react'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {
  canonicalProblemDeletionImpact,
  deleteCanonicalProblem,
  exerciseErrorMessage,
  type DeletionImpact,
} from '@/lib/exercise'
import { useTranslation } from 'react-i18next'

interface DeleteCanonicalProblemDialogProps {
  // The problem to delete; null keeps the dialog closed.
  problem: { id: string; name: string } | null
  onClose: () => void
  // The problem is gone: the screen reads the list again.
  onDeleted: (id: string) => void
}

// Confirms the deletion of a problem and says what goes with it: its
// challenges and attempts, which cannot be brought back. See
// specs/phases/phase-07-improve-arch-lab/04-registered-canonical-problems.md.
export function DeleteCanonicalProblemDialog({
  problem,
  ...rest
}: DeleteCanonicalProblemDialogProps) {
  return problem ? <DeleteContent problem={problem} {...rest} /> : null
}

function DeleteContent({
  problem,
  onClose,
  onDeleted,
}: Omit<DeleteCanonicalProblemDialogProps, 'problem'> & { problem: { id: string; name: string } }) {
  const { t } = useTranslation()
  const [impact, setImpact] = useState<DeletionImpact | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState(false)

  // Stryker disable BooleanLiteral,BlockStatement: the flag only keeps a late answer from updating a closed dialog.
  useEffect(() => {
    let stale = false
    canonicalProblemDeletionImpact(problem.id)
      .then((counts) => {
        if (!stale) setImpact(counts)
      })
      .catch((err: unknown) => {
        if (!stale) setError(exerciseErrorMessage(err))
      })
    return () => {
      stale = true
    }
  }, [problem.id])
  // Stryker restore BooleanLiteral,BlockStatement

  async function confirmDelete() {
    setError(null)
    setDeleting(true)
    try {
      await deleteCanonicalProblem(problem.id)
      onDeleted(problem.id)
    } catch (err) {
      setError(exerciseErrorMessage(err))
      setDeleting(false)
    }
  }

  return (
    <AlertDialog open onOpenChange={(nextOpen) => !nextOpen && onClose()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('canonical.deleteTitle', { name: problem.name })}</AlertDialogTitle>
          <AlertDialogDescription>
            {impact
              ? t('canonical.deleteDescription', {
                  impact: t('canonical.deleteImpact', {
                    challenges: t('canonical.challengeCount', { count: impact.challenges }),
                    attempts: t('canonical.attemptCount', { count: impact.attempts }),
                  }),
                })
              : t('canonical.deleteLoading')}
          </AlertDialogDescription>
        </AlertDialogHeader>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
          <AlertDialogAction
            disabled={!impact || deleting}
            // The action closes the dialog on click unless prevented; the
            // screen closes it once the deletion succeeded.
            onClick={(event) => {
              event.preventDefault()
              void confirmDelete()
            }}
          >
            {t('canonical.delete')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
