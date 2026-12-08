import type { HTMLAttributes } from 'react'
import { cn } from './cn'
export type BadgeTone = 'neutral' | 'primary' | 'accent' | 'success' | 'warn' | 'danger'
const T: Record<BadgeTone, string> = {
  neutral: 'bg-surface-2 text-muted', primary: 'bg-primary-soft text-primary', accent: 'bg-highlight-soft text-highlight',
  success: 'bg-success-soft text-success', warn: 'bg-warn-soft text-warn', danger: 'bg-danger-soft text-danger',
}
/** Always pair colour with text/icon: colour is never the only signal. */
export function Badge({ tone = 'neutral', className, ...p }: HTMLAttributes<HTMLSpanElement> & { tone?: BadgeTone }) {
  return <span className={cn('inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-medium', T[tone], className)} {...p} />
}
