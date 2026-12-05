import type { StudyPlanStatus } from '@/lib/study-plan'

export const MONTHS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]

// The pill and bar colors of each status, from the approved mockup.
export const STATUS_PILL: Record<StudyPlanStatus, string> = {
  NOT_STARTED: 'bg-muted text-muted-foreground',
  IN_PROGRESS: 'bg-primary/15 text-primary',
  DONE: 'bg-[#5fbf8f]/15 text-[#7fd3a8]',
  DROPPED: 'bg-muted text-muted-foreground line-through',
}
