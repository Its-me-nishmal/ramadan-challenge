import * as D from '@radix-ui/react-dialog'
import type { ReactNode } from 'react'
import { Icon } from './Icon'
import { cn } from './cn'
export interface DialogProps { open: boolean; onOpenChange: (o: boolean) => void; title: string; description?: string; closeLabel?: string; children: ReactNode; className?: string }
export function Dialog({ open, onOpenChange, title, description, closeLabel = 'Close', children, className }: DialogProps) {
  return (
    <D.Root open={open} onOpenChange={onOpenChange}>
      <D.Portal>
        <D.Overlay className="overlay fixed inset-0 z-40 bg-[var(--overlay)]" />
        <D.Content className={cn('dialog-content fixed left-1/2 top-1/2 z-50 w-[min(92vw,28rem)] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-border bg-surface p-5 shadow-pop outline-none', className)}>
          <div className="flex items-start justify-between gap-4">
            <D.Title className="text-lg font-semibold">{title}</D.Title>
            <D.Close className="grid min-h-12 min-w-12 place-items-center rounded-full text-muted hover:bg-surface-2" aria-label={closeLabel}><Icon name="x" /></D.Close>
          </div>
          {description ? <D.Description className="mt-1 text-sm text-muted">{description}</D.Description> : <D.Description className="sr-only">{title}</D.Description>}
          <div className="mt-4">{children}</div>
        </D.Content>
      </D.Portal>
    </D.Root>
  )
}
