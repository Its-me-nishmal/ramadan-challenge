import * as D from '@radix-ui/react-dialog'
import { useEffect, useRef, type PointerEvent as RPE, type ReactNode } from 'react'
import { Icon } from './Icon'
import { cn } from './cn'

export interface SheetProps {
  open: boolean
  onOpenChange: (o: boolean) => void
  title: string
  description?: string
  closeLabel?: string
  children: ReactNode
  /** pinned footer (e.g. pay button) */
  footer?: ReactNode
  className?: string
}

/** While a sheet is open, one history entry is owned so the hardware / gesture Back closes it instead of leaving the page.
 *  Module-level bookkeeping keeps it correct under React StrictMode's mount/unmount/mount and stacked sheets. */
let entry = false
let openCount = 0
function useBackToClose(open: boolean, close: () => void) {
  const closeRef = useRef(close)
  closeRef.current = close
  useEffect(() => {
    if (!open) return
    openCount++
    if (!entry) { try { history.pushState({ ...(history.state ?? {}), rcSheet: 1 }, ''); entry = true } catch { /* ignore */ } }
    const onPop = () => { entry = false; closeRef.current() }
    addEventListener('popstate', onPop, { once: true })
    return () => {
      removeEventListener('popstate', onPop)
      openCount--
      setTimeout(() => { if (entry && openCount === 0) { entry = false; if ((history.state as { rcSheet?: number } | null)?.rcSheet) history.back() } }, 0)
    }
  }, [open])
}

/** Bottom sheet (mobile drawer). Radix Dialog gives focus trap, Esc, aria. Drag the handle/header down to dismiss (velocity aware). */
export function Sheet({ open, onOpenChange, title, description, closeLabel = 'Close', children, footer, className }: SheetProps) {
  const content = useRef<HTMLDivElement>(null)
  const overlay = useRef<HTMLDivElement>(null)
  const drag = useRef<{ y0: number; ly: number; lt: number; v: number } | null>(null)
  useBackToClose(open, () => onOpenChange(false))

  const paint = (dy: number, animate: boolean) => {
    const c = content.current, o = overlay.current
    if (!c) return
    c.style.transition = animate ? 'transform 220ms cubic-bezier(0.22,1,0.36,1)' : 'none'
    c.style.transform = dy ? `translateY(${dy}px)` : ''
    if (o) { o.style.transition = animate ? 'opacity 220ms ease-out' : 'none'; o.style.opacity = dy ? String(Math.max(0, 1 - dy / (c.offsetHeight || 400))) : '' }
  }
  const down = (e: RPE) => {
    if ((e.target as HTMLElement).closest('button')) return
    drag.current = { y0: e.clientY, ly: e.clientY, lt: e.timeStamp, v: 0 }
    e.currentTarget.setPointerCapture(e.pointerId)
  }
  const move = (e: RPE) => {
    const d = drag.current; if (!d) return
    const dt = e.timeStamp - d.lt
    if (dt > 0) { d.v = 0.6 * ((e.clientY - d.ly) / dt) + 0.4 * d.v; d.ly = e.clientY; d.lt = e.timeStamp }
    const dy = e.clientY - d.y0
    paint(dy > 0 ? dy : dy / 6, false) // rubber-band when dragging up
  }
  const up = (e: RPE) => {
    const d = drag.current; if (!d) return
    drag.current = null
    const dy = e.clientY - d.y0
    const h = content.current?.offsetHeight ?? 400
    if (dy > 110 || (d.v > 0.6 && dy > 24)) {
      if (content.current) content.current.style.animation = 'none'
      paint(h, true)
      setTimeout(() => onOpenChange(false), 200)
    } else paint(0, true)
  }

  return (
    <D.Root open={open} onOpenChange={onOpenChange}>
      <D.Portal>
        <D.Overlay ref={overlay} className="overlay fixed inset-0 z-40 bg-[var(--overlay)]" />
        <D.Content ref={content} aria-describedby={description ? undefined : undefined} onOpenAutoFocus={(e) => { e.preventDefault(); content.current?.focus({ preventScroll: true }) }}
          style={{ bottom: 'var(--kb, 0px)', maxHeight: 'calc(min(92dvh, 100dvh - var(--kb, 0px)) - env(safe-area-inset-top))' }}
          className={cn('sheet-content fixed inset-x-0 z-50 mx-auto flex w-full max-w-lg flex-col rounded-t-[2rem] bg-bg shadow-pop outline-none', className)}>
          <div className="touch-none select-none" onPointerDown={down} onPointerMove={move} onPointerUp={up} onPointerCancel={up}>
            <div className="mx-auto h-1.5 w-10 translate-y-3 rounded-full bg-border" aria-hidden="true" />
            <div className="flex items-center justify-between gap-4 px-5 pt-3.5">
              <div>
                <D.Title className="text-xl font-bold">{title}</D.Title>
                {description ? <D.Description className="text-sm text-muted">{description}</D.Description> : <D.Description className="sr-only">{title}</D.Description>}
              </div>
              <D.Close className="grid min-h-12 min-w-12 place-items-center rounded-full text-muted transition-colors hover:bg-surface-2" aria-label={closeLabel}><Icon name="x" /></D.Close>
            </div>
          </div>
          <div className="overflow-y-auto overscroll-contain px-5 pb-4 pt-1">{children}</div>
          {footer && <div className="safe-b border-t border-border bg-surface/70 px-5 pt-3">{footer}</div>}
        </D.Content>
      </D.Portal>
    </D.Root>
  )
}
