import type { StudyPlanStatus } from '@/lib/study-plan'

export const MONTHS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]

// The pill and bar colors of each status, from the approved mockup.
export const STATUS_PILL: Record<StudyPlanStatus, string> = {
  NOT_STARTED: 'bg-muted text-muted-foreground',
  IN_PROGRESS: 'bg-primary/15 text-primary',
  DONE: 'bg-[#5fbf8f]/15 text-[#7fd3a8]',
  DROPPED: 'bg-muted text-muted-foreground line-through',
}

// A native select styled like the app's inputs: the months and statuses are
// short fixed lists, and a native control keeps the keyboard behavior.
export const SELECT_CLASS =
  'h-8 rounded-lg border border-input bg-background px-2 text-sm text-foreground outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 dark:bg-input/30'
