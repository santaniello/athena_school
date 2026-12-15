import { useState } from 'react'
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
import { Alert, AlertDescription } from '@/components/ui/alert'

type ResetScope = 'content' | 'factory'

interface ResetLocalDataDialogProps {
  open: boolean
  pending: boolean
  // error is the last failed reset's message, shown inside the dialog next to
  // the actions so it is not hidden behind the overlay.
  error?: string
  onCancel: () => void
  onConfirm: (scope: ResetScope) => void
}

interface ResetOption {
  scope: ResetScope
  title: string
  deletes: string
  keeps: string
  warning?: string
  confirmLabel: string
}

const OPTIONS: ResetOption[] = [
  {
    scope: 'content',
    title: 'Reset local data',
    deletes:
      'Deletes every study session, every folder you created, your entire knowledge base and every Architecture Lab challenge with its attempts and results.',
    keeps: 'Keeps your OpenRouter key, your profile and your usage history.',
    confirmLabel: 'Yes, reset local data',
  },
  {
    scope: 'factory',
    title: 'Factory reset',
    deletes:
      'Deletes everything above, plus your OpenRouter key, your profile and your usage history.',
    keeps: 'Keeps your models, passing score and logging settings.',
    warning:
      'Athena returns to its first launch: you will have to enter a new OpenRouter key and go through onboarding again.',
    confirmLabel: 'Yes, factory reset',
  },
]

// Lets the Settings screen's Danger zone offer both resets and confirms the
// chosen one before it runs. Nothing is preselected and the choice is
// forgotten on close, so a destructive option never carries over. See
// specs/phases/phase-01-desktop-mvp/13-reset-local-data.md and
// 16-factory-reset.md — both are irreversible.
function ResetLocalDataDialog({
  open,
  pending,
  error,
  onCancel,
  onConfirm,
}: ResetLocalDataDialogProps) {
  const [scope, setScope] = useState<ResetScope | null>(null)
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    // Adjust state during render, not in an effect, when the dialog opens or closes.
    setWasOpen(open)
    setScope(null)
  }
  const chosen = OPTIONS.find((option) => option.scope === scope)

  return (
    <AlertDialog open={open} onOpenChange={(next) => !next && !pending && onCancel()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Choose a reset</AlertDialogTitle>
          <AlertDialogDescription>
            Both resets are permanent and cannot be undone. Pick one to see the button that runs it.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <div role="radiogroup" aria-label="Reset type" className="flex flex-col gap-3">
          {OPTIONS.map((option) => (
            <label
              key={option.scope}
              className="flex cursor-pointer items-start gap-3 rounded-md border border-border p-3 has-[:checked]:border-destructive has-[:disabled]:cursor-not-allowed has-[:disabled]:opacity-60"
            >
              <input
                type="radio"
                name="reset-scope"
                aria-label={option.title}
                className="mt-1"
                checked={scope === option.scope}
                disabled={pending}
                onChange={() => setScope(option.scope)}
              />
              <span className="flex flex-col gap-1 text-sm">
                <span className="font-semibold text-foreground">{option.title}</span>
                <span className="text-muted-foreground">{option.deletes}</span>
                <span className="text-muted-foreground">{option.keeps}</span>
                {option.warning && (
                  <span className="font-medium text-destructive">{option.warning}</span>
                )}
              </span>
            </label>
          ))}
        </div>
        {error && (
          <Alert variant="destructive">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={pending}>Cancel</AlertDialogCancel>
          <AlertDialogAction
            // AlertDialogAction is Radix's DialogPrimitive.Close under the
            // hood — it closes the dialog on click unconditionally unless
            // the click is prevented first. Reset stays open through
            // "pending" and a possible inline error, so closing is left
            // entirely to onCancel/the page reload after a real success.
            onClick={(event) => {
              event.preventDefault()
              if (scope) onConfirm(scope)
            }}
            disabled={pending || !chosen}
          >
            {pending ? 'Resetting...' : (chosen?.confirmLabel ?? 'Select an option')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

export { ResetLocalDataDialog }
export type { ResetScope }
