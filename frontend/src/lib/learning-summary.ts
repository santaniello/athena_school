import {
  CancelLearningSummaryGeneration,
  GenerateLearningSummary,
  GetLearningSummary,
} from '../../wailsjs/go/desktop/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import i18n, { LEARNING_SUMMARY_NAMESPACE } from '@/i18n'

// The Learning summary of a study session. The backend generates, stores,
// validates and flags it as stale; this module only wraps its bindings. See
// specs/phases/phase-04-tutor/08-learning-summary-dialog.md.

// A stored Learning summary. content is untrusted Markdown written by the
// model; createdAt is an ISO timestamp.
export interface LearningSummary {
  content: string
  model: string
  language: string
  createdAt: string
}

// What the dialog shows: the stored summary (null when none was generated),
// whether the session moved on since, and whether one is being generated.
export interface LearningSummaryState {
  summary: LearningSummary | null
  stale: boolean
  generating: boolean
}

function toState(state: {
  summary?: LearningSummary | null
  stale: boolean
  generating: boolean
}): LearningSummaryState {
  return {
    summary: state.summary ?? null,
    stale: state.stale,
    generating: state.generating,
  }
}

export async function getLearningSummary(sessionId: string): Promise<LearningSummaryState> {
  return toState(await GetLearningSummary(sessionId))
}

// Takes as long as a model call. It rejects with a coded error; see
// learningSummaryErrorCode.
export async function generateLearningSummary(sessionId: string): Promise<LearningSummaryState> {
  return toState(await GenerateLearningSummary(sessionId))
}

export async function cancelLearningSummaryGeneration(): Promise<void> {
  return CancelLearningSummaryGeneration()
}

// Emitted when a generation ends, with or without success, so a dialog opened
// again meanwhile reads the state again.
export interface LearningSummaryFinishedEvent {
  sessionId: string
}

// The caller must run the returned unsubscribe on unmount, and filter by session.
export function onLearningSummaryFinished(
  handler: (event: LearningSummaryFinishedEvent) => void,
): () => void {
  return EventsOn('learning-summary:finished', (event: LearningSummaryFinishedEvent) =>
    handler(event),
  )
}

// Wails rejects with the Go error's text, as a string or wrapped in an Error;
// for the learning summary bindings it is {"code": "...", "message": "..."}.
export function learningSummaryErrorCode(err: unknown): string {
  const raw = err instanceof Error ? err.message : typeof err === 'string' ? err : ''
  try {
    // JSON null throws here, like a text that is not JSON.
    const parsed = JSON.parse(raw) as { code?: unknown }
    return typeof parsed.code === 'string' ? parsed.code : ''
  } catch {
    // not JSON: not a coded error
    return ''
  }
}

// A code with its own message reads it; any other one, the generic message.
export function learningSummaryErrorMessage(err: unknown): string {
  return i18n.t([`errors.${learningSummaryErrorCode(err)}`, 'errors.generic'], {
    ns: LEARNING_SUMMARY_NAMESPACE,
  })
}

// When a summary was written, in the profile's assistant language.
export function formatLearningSummaryDate(iso: string): string {
  const locale = i18n.language === 'pt' ? 'pt-BR' : 'en-US'
  return new Date(iso).toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' })
}
