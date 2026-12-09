import { forwardRef, useId, type InputHTMLAttributes, type ReactNode, type SelectHTMLAttributes } from 'react'
import { cn } from './cn'
import { Icon } from './Icon'
import { haptic } from '@/lib/haptic'

const ctl = 'w-full min-h-12 min-[400px]:min-h-14 rounded-2xl border border-border bg-surface px-4 text-base text-fg placeholder:text-muted/70 transition-[border-color,box-shadow] focus-visible:border-ring focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring/20 aria-[invalid=true]:border-danger'
export interface FieldProps { label: string; hint?: string; error?: string; optionalLabel?: string; children: (a: { id: string; describedBy: string | undefined; invalid: boolean }) => ReactNode }
/** Label + control + hint/error wired with aria-describedby / aria-invalid. */
export function Field({ label, hint, error, optionalLabel, children }: FieldProps) {
  const id = useId()
  const hid = hint ? `${id}-h` : undefined
  const eid = error ? `${id}-e` : undefined
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-sm font-semibold text-fg">{label}{optionalLabel && <span className="ml-2 font-normal text-muted">({optionalLabel})</span>}</label>
      {children({ id, describedBy: [hid, eid].filter(Boolean).join(' ') || undefined, invalid: !!error })}
      {hint && !error && <p id={hid} className="text-xs text-muted">{hint}</p>}
      {error && <p id={eid} role="alert" className="flex items-center gap-1 text-sm font-medium text-danger"><Icon name="alert" size={16} />{error}</p>}
    </div>
  )
}
export const Input = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(function Input({ className, ...p }, ref) { return <input ref={ref} className={cn(ctl, className)} {...p} /> })
export const Select = forwardRef<HTMLSelectElement, SelectHTMLAttributes<HTMLSelectElement>>(function Select({ className, ...p }, ref) { return <select ref={ref} className={cn(ctl, 'appearance-none bg-[length:1.25rem] pr-10', className)} {...p} /> })

export function Switch({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button type="button" role="switch" aria-checked={checked} onClick={() => { haptic.tick(); onChange(!checked) }} className="flex min-h-12 w-full items-center justify-between gap-4 text-left">
      <span className="text-sm">{label}</span>
      <span className={cn('relative h-7 w-12 shrink-0 rounded-full transition-colors', checked ? 'bg-primary' : 'bg-border')} aria-hidden="true">
        <span className={cn('absolute top-0.5 size-6 rounded-full bg-white shadow-card transition-all duration-200', checked ? 'left-[22px]' : 'left-0.5')} />
      </span>
    </button>
  )
}
export function Stepper({ value, onChange, min = 1, max = 10, label, decLabel, incLabel }: { value: number; onChange: (n: number) => void; min?: number; max?: number; label: string; decLabel: string; incLabel: string }) {
  return (
    <div role="group" aria-label={label} className="inline-flex items-center gap-1 rounded-full bg-surface-2 p-1">
      <button type="button" aria-label={decLabel} disabled={value <= min} onClick={() => { haptic.tick(); onChange(value - 1) }} className="grid size-11 place-items-center rounded-full bg-surface shadow-card transition-[scale] duration-150 active:scale-90 disabled:opacity-35"><Icon name="minus" size={18} /></button>
      <output aria-live="polite" className="num min-w-9 text-center text-base font-semibold">{value}</output>
      <button type="button" aria-label={incLabel} disabled={value >= max} onClick={() => { haptic.tick(); onChange(value + 1) }} className="grid size-11 place-items-center rounded-full bg-surface shadow-card transition-[scale] duration-150 active:scale-90 disabled:opacity-35"><Icon name="plus" size={18} /></button>
    </div>
  )
}
