import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import type { StudyPlanStatus } from '@/lib/study-plan'
import { STATUS_PILL } from './styles'

// Stryker disable all: pure styling of the pill, checked by eye.
function pillClass(status: StudyPlanStatus): string {
  return cn(
    'inline-flex shrink-0 items-center rounded-full px-2.5 py-0.5 text-xs font-extrabold whitespace-nowrap',
    STATUS_PILL[status],
  )
}
// Stryker restore all

export function StatusPill({ status }: { status: StudyPlanStatus }) {
  const { t } = useTranslation('studyPlan')
  return <span className={pillClass(status)}>{t(`status.${status}`)}</span>
}

export function ErrorText({ message }: { message: string | null }) {
  if (!message) return null
  return (
    <p role="alert" className="text-sm text-destructive">
      {message}
    </p>
  )
}
