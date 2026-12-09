import { forwardRef, type ButtonHTMLAttributes } from 'react'
import { cn } from './cn'

export type ButtonVariant = 'primary' | 'accent' | 'secondary' | 'ghost' | 'danger'
export type ButtonSize = 'md' | 'lg' | 'icon'
const V: Record<ButtonVariant, string> = {
  primary: 'bg-primary text-primary-fg hover:bg-primary-hover',
  accent: 'bg-accent text-accent-fg hover:bg-primary-hover',
  secondary: 'bg-surface text-fg border border-border hover:bg-surface-2',
  ghost: 'bg-transparent text-fg hover:bg-surface-2',
  danger: 'bg-danger text-primary-fg hover:brightness-110',
}
const S: Record<ButtonSize, string> = {
  md: 'min-h-12 px-4 text-[0.9375rem] min-[400px]:px-5',
  lg: 'min-h-12 px-5 text-[0.9375rem] min-[400px]:min-h-14 min-[400px]:px-7 min-[400px]:text-base',
  icon: 'min-h-12 min-w-12 p-0',
}
export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> { variant?: ButtonVariant; size?: ButtonSize; loading?: boolean }
export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button({ variant = 'primary', size = 'md', loading, className, children, disabled, type = 'button', ...p }, ref) {
  return (
    <button ref={ref} type={type} disabled={disabled || loading} aria-busy={loading || undefined}
      className={cn('inline-flex items-center justify-center gap-2 rounded-full font-semibold transition-[background,filter,scale] duration-150 active:scale-[0.97] select-none disabled:opacity-50 disabled:pointer-events-none', V[variant], S[size], className)} {...p}>
      {loading && <span className="size-4 rounded-full border-2 border-current border-t-transparent animate-spin" aria-hidden="true" />}
      {children}
    </button>
  )
})
