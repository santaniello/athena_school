import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { SafeMarkdown } from '@/components/safe-markdown'
import { LEARNING_SUMMARY_NAMESPACE } from '@/i18n'
import {
  cancelLearningSummaryGeneration,
  formatLearningSummaryDate,
  generateLearningSummary,
  getLearningSummary,
  learningSummaryErrorMessage,
  onLearningSummaryFinished,
  type LearningSummaryState,
} from '@/lib/learning-summary'

interface LearningSummaryDialogProps {
  open: boolean
  sessionId: string
  // True while a tutor reply is streaming: generating waits for it, and the
  // state is read again when it goes back to false.
  isStreaming?: boolean
  onClose: () => void
}

// Mounted only while the dialog is open, so every opening reads the current
// state and a closed dialog holds none.
function LearningSummaryBody({
  sessionId,
  isStreaming,
}: {
  sessionId: string
  isStreaming: boolean
}) {
  const { t } = useTranslation(LEARNING_SUMMARY_NAMESPACE)
  const [current, setCurrent] = useState<LearningSummaryState | null>(null)
  const [loadFailed, setLoadFailed] = useState(false)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [reloads, setReloads] = useState(0)

  useEffect(() => {
    let cancelled = false
    getLearningSummary(sessionId)
      .then((next) => {
        if (cancelled) return
        setCurrent(next)
        setLoadFailed(false)
      })
      .catch(() => {
        if (!cancelled) setLoadFailed(true)
      })
    return () => {
      cancelled = true
    }
  }, [sessionId, isStreaming, reloads])

  // A generation outlives the dialog that started it, so a dialog opened again
  // meanwhile learns about its end here.
  useEffect(
    () =>
      onLearningSummaryFinished((event) => {
        if (event.sessionId === sessionId) setReloads((count) => count + 1)
      }),
    [sessionId],
  )

  function reload() {
    setLoadFailed(false)
    setReloads((count) => count + 1)
  }

  async function generate() {
    setPending(true)
    setError(null)
    try {
      setCurrent(await generateLearningSummary(sessionId))
    } catch (err) {
      setError(learningSummaryErrorMessage(err))
    } finally {
      setPending(false)
    }
  }

  const loadFailure = (
    <div className="flex items-center justify-between gap-3 border-b pb-3 text-sm">
      <p className="text-destructive">{t('loadFailed')}</p>
      <Button size="sm" variant="outline" className="shrink-0" onClick={reload}>
        {t('retry')}
      </Button>
    </div>
  )

  if (!current) {
    return loadFailed ? (
      loadFailure
    ) : (
      <p className="text-sm text-muted-foreground">{t('loading')}</p>
    )
  }

  const generating = pending || current.generating
  const summary = current.summary
  const actionLabel = error ? 'retry' : summary ? 'regenerate' : 'generate'

  return (
    <div className="space-y-3 text-sm">
      {/* A failed read leaves current behind, so its generating flag may
          belong to a generation that has already ended. */}
      {loadFailed && !pending ? (
        loadFailure
      ) : generating ? (
        <div className="flex items-center justify-between gap-3 rounded-lg border bg-card p-3">
          <span className="text-muted-foreground">{t('generating')}</span>
          <Button
            variant="outline"
            size="sm"
            onClick={() => void cancelLearningSummaryGeneration()}
          >
            {t('cancel')}
          </Button>
        </div>
      ) : (
        <div className="flex items-center justify-between gap-3 border-b pb-3">
          <div className="min-w-0 space-y-1">
            {summary && (
              <p className="text-xs text-muted-foreground">
                {t('generatedAt', {
                  date: formatLearningSummaryDate(summary.createdAt),
                  model: summary.model,
                })}
              </p>
            )}
            {error && <p className="text-destructive">{error}</p>}
            {!error && summary && current.stale && (
              <p className="text-amber-600 dark:text-amber-400">{t('stale')}</p>
            )}
            {!error && !summary && <p className="text-muted-foreground">{t('empty')}</p>}
            {isStreaming && <p className="text-xs text-muted-foreground">{t('waitForReply')}</p>}
          </div>
          <Button
            size="sm"
            className="shrink-0"
            disabled={isStreaming}
            onClick={() => void generate()}
          >
            {t(actionLabel)}
          </Button>
        </div>
      )}
      {summary && (
        <div className="thin-scroll max-h-[60vh] space-y-2 overflow-y-auto pr-2 [&_h2]:mt-3 [&_h2]:font-semibold [&_h2]:first:mt-0 [&_ul]:list-disc [&_ul]:pl-5">
          <SafeMarkdown content={summary.content} />
        </div>
      )}
    </div>
  )
}

// What the user learned in the session so far, written by the model on demand
// and stored one per session. See
// specs/phases/phase-04-tutor/08-learning-summary-dialog.md.
function LearningSummaryDialog({
  open,
  sessionId,
  isStreaming = false,
  onClose,
}: LearningSummaryDialogProps) {
  const { t } = useTranslation(LEARNING_SUMMARY_NAMESPACE)
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-3xl" closeLabel={t('close')}>
        <DialogHeader>
          <DialogTitle>{t('title')}</DialogTitle>
          <DialogDescription>{t('description')}</DialogDescription>
        </DialogHeader>
        <LearningSummaryBody sessionId={sessionId} isStreaming={isStreaming} />
      </DialogContent>
    </Dialog>
  )
}

export { LearningSummaryDialog }
