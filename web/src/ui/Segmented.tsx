import { useRef } from 'react'
import { cn } from './cn'

export interface SegmentedProps<T extends string> {
  value: T
  onChange: (v: T) => void
  options: { value: T; label: string }[]
  label: string
  className?: string
}

/** Radiogroup segmented control: roving tabindex, arrows/Home/End, 44px targets. */
export function Segmented<T extends string>({ value, onChange, options, label, className }: SegmentedProps<T>) {
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const move = (i: number) => { const n = (i + options.length) % options.length; onChange(options[n]!.value); refs.current[n]?.focus() }
  const idx = Math.max(0, options.findIndex((o) => o.value === value))
  return (
    <div role="radiogroup" aria-label={label} className={cn('flex gap-1 rounded-full bg-surface-2 p-1', className)}
      onKeyDown={(e) => {
        const k = e.key
        if (k === 'ArrowRight' || k === 'ArrowDown') { e.preventDefault(); move(idx + 1) }
        else if (k === 'ArrowLeft' || k === 'ArrowUp') { e.preventDefault(); move(idx - 1) }
        else if (k === 'Home') { e.preventDefault(); move(0) }
        else if (k === 'End') { e.preventDefault(); move(options.length - 1) }
      }}>
      {options.map((o, i) => (
        <button key={o.value} ref={(el) => { refs.current[i] = el }} type="button" role="radio" aria-checked={o.value === value} tabIndex={o.value === value ? 0 : -1}
          onClick={() => onChange(o.value)}
          className="min-h-11 flex-1 whitespace-nowrap rounded-full px-3 text-sm font-medium text-muted transition-[background,color] aria-checked:bg-primary-soft aria-checked:text-primary">
          {o.label}
        </button>
      ))}
    </div>
  )
}
