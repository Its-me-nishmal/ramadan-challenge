import type { HTMLAttributes } from 'react'
import { cn } from './cn'
export function Card({ className, ...p }: HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('rounded-lg border border-border bg-surface p-4 shadow-card', className)} {...p} />
}
