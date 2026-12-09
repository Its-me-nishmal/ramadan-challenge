import * as T from '@radix-ui/react-toast'
import { useSyncExternalStore } from 'react'
import { Icon } from './Icon'
import { dismissToast, getToasts, subToasts } from './toastStore'
import { cn } from './cn'

const TONE = { neutral: 'border-border', success: 'border-border', accent: 'border-border', danger: 'border-danger' }
export function Toaster({ closeLabel = 'Close' }: { closeLabel?: string }) {
  const list = useSyncExternalStore(subToasts, getToasts, getToasts)
  return (
    <T.Provider swipeDirection="down" duration={4500} label="Notifications">
      {list.map((i) => (
        <T.Root key={i.id} duration={i.duration} onOpenChange={(o) => { if (!o) dismissToast(i.id) }}
          className={cn('toast flex items-center gap-3 rounded-full border bg-surface px-4 py-2.5 shadow-pop', TONE[i.tone ?? 'neutral'])}>
          {i.icon && <span className="text-primary"><Icon name={i.icon} /></span>}
          <div className="flex-1">
            <T.Title className="text-sm font-medium">{i.title}</T.Title>
            {i.description && <T.Description className="text-sm text-muted">{i.description}</T.Description>}
          </div>
          <T.Close aria-label={closeLabel} className="grid min-h-10 min-w-10 place-items-center rounded-full text-muted hover:bg-surface-2"><Icon name="x" size={16} /></T.Close>
        </T.Root>
      ))}
      <T.Viewport className="fixed inset-x-0 bottom-0 z-[60] mx-auto flex w-full max-w-md flex-col gap-2 p-4 pb-[max(1rem,env(safe-area-inset-bottom))] outline-none" />
    </T.Provider>
  )
}
