import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

interface PlanSelectProps<T extends string> {
  label: string
  value: T
  options: [T, string][]
  onChange: (value: T) => void
  disabled?: boolean
}

// A labelled dropdown of the Study Plan screen (months, status, material kind),
// on the app's own Select so its list follows the dark theme instead of the
// system's native popup.
export function PlanSelect<T extends string>({
  label,
  value,
  options,
  onChange,
  disabled,
}: PlanSelectProps<T>) {
  return (
    <div className="flex flex-col gap-1 text-xs font-bold text-muted-foreground">
      <span aria-hidden="true">{label}</span>
      <Select value={value} onValueChange={(next) => onChange(next as T)} disabled={disabled}>
        <SelectTrigger aria-label={label} className="min-w-28">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {options.map(([optionValue, optionLabel]) => (
            <SelectItem key={optionValue} value={optionValue}>
              {optionLabel}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  )
}
