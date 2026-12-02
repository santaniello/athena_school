import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { type ImportReport } from '@/lib/exercise'
import { useTranslation } from 'react-i18next'

interface ImportProblemsReportDialogProps {
  // The result of an import; null keeps the dialog closed.
  report: ImportReport | null
  onClose: () => void
}

// Says what happened to each problem of an import file. See
// specs/phases/phase-07-improve-arch-lab/07-problem-export-import.md.
export function ImportProblemsReportDialog({ report, onClose }: ImportProblemsReportDialogProps) {
  const { t } = useTranslation()
  return (
    <Dialog open={report !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent closeLabel={t('common.close')}>
        <DialogHeader>
          <DialogTitle>{t('canonical.import.title')}</DialogTitle>
          <DialogDescription>
            {t('canonical.import.summary', {
              imported: report?.imported ?? 0,
              skipped: report?.skipped ?? 0,
              invalid: report?.invalid ?? 0,
            })}
          </DialogDescription>
        </DialogHeader>
        <ul className="thin-scroll max-h-64 divide-y divide-border overflow-y-auto text-sm">
          {report?.items.map((item, index) => (
            <li key={index} className="flex flex-col py-2">
              <span className="font-medium text-foreground">{item.name}</span>
              <span className="text-muted-foreground">
                {item.status === 'invalid'
                  ? item.reason
                  : t(`canonical.import.status.${item.status}`)}
              </span>
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  )
}
