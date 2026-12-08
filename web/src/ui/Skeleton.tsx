import type { HTMLAttributes } from 'react'
import { cn } from './cn'
export function Skeleton({ className, ...p }: HTMLAttributes<HTMLDivElement>) {
  return <div aria-hidden="true" className={cn('skeleton rounded-lg', className)} {...p} />
}
