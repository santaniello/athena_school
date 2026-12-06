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
import { buttonVariants } from '@/components/ui/button-variants'

interface ConfirmDialogProps {
  open: boolean
  title: string
  description: string
  cancel: string
  confirm: string
  // Styles the confirm button as a destructive action.
  destructive?: boolean
  onCancel: () => void
  onConfirm: () => void
}

// A yes/no question of the Study Plan screen: deleting the plan or a topic,
// and the suggestion to mark a topic as Done. The texts come translated.
// Either button closes it through onCancel (Radix's action is a close button
// too), so onConfirm only does the action.
export function ConfirmDialog({
  open,
  title,
  description,
  cancel,
  confirm,
  // Stryker disable next-line BooleanLiteral: only styles the confirm button.
  destructive = false,
  onCancel,
  onConfirm,
}: ConfirmDialogProps) {
  return (
    <AlertDialog open={open} onOpenChange={(next) => !next && onCancel()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{cancel}</AlertDialogCancel>
          <AlertDialogAction
            // Stryker disable next-line all: styling of the destructive action, checked by eye.
            className={destructive ? buttonVariants({ variant: 'destructive' }) : undefined}
            onClick={onConfirm}
          >
            {confirm}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
