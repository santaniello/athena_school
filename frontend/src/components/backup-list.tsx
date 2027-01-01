import type { ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { formatBackupDate, formatBackupSize, isSafetyBackup, type BackupItem } from '@/lib/backup'

interface BackupListProps {
  // label names the list for screen readers.
  label: string
  items: BackupItem[]
  // place ends the accessible name of the actions, so the same backup in two
  // lists can be told apart.
  place?: string
  // disabled blocks the actions while the list may be about to change.
  disabled?: boolean
  onRestore: (item: BackupItem) => void
  onDelete: (item: BackupItem) => void
  extraAction?: (item: BackupItem) => ReactNode
}

// The stored backups of one place, with their actions.
function BackupList({
  label,
  items,
  place = '',
  disabled = false,
  onRestore,
  onDelete,
  extraAction,
}: BackupListProps) {
  return (
    <ul aria-label={label} className="flex flex-col gap-2">
      {items.map((item) => (
        <li
          key={item.name}
          className="flex items-center justify-between gap-3 rounded-md border border-border p-3"
        >
          <div className="flex flex-col gap-0.5 text-sm">
            <span className="font-medium text-foreground">
              {formatBackupDate(item.createdAt)}
              {isSafetyBackup(item.name) && (
                <span className="ml-2 text-xs font-normal text-muted-foreground">
                  Safety backup before a restore
                </span>
              )}
            </span>
            <span className="text-muted-foreground">{formatBackupSize(item.sizeBytes)}</span>
            <span className="text-muted-foreground">Athena {item.appVersion}</span>
          </div>
          <div className="flex gap-2">
            {extraAction?.(item)}
            <Button
              type="button"
              variant="outline"
              aria-label={`Restore backup ${item.name}${place}`}
              disabled={disabled}
              onClick={() => onRestore(item)}
            >
              Restore
            </Button>
            <Button
              type="button"
              variant="outline"
              aria-label={`Delete backup ${item.name}${place}`}
              disabled={disabled}
              onClick={() => onDelete(item)}
            >
              Delete
            </Button>
          </div>
        </li>
      ))}
    </ul>
  )
}

export { BackupList }
