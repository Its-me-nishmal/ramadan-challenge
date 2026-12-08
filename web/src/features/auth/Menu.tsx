import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { cn } from '@/ui'

export interface MenuItem { key: string; label: ReactNode; onSelect?: () => void; href?: string; danger?: boolean }

/** Small popover menu (kebab / account). Portaled to body so overflow-x-auto tables never clip it. */
export function Menu({ label, trigger, items, align = 'right', className }: { label: string; trigger: ReactNode; items: MenuItem[]; align?: 'left' | 'right'; className?: string }) {
  const [open, setOpen] = useState(false)
  const [pos, setPos] = useState<{ top: number; left?: number; right?: number } | null>(null)
  const root = useRef<HTMLDivElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)
  const btn = useRef<HTMLButtonElement>(null)
  const id = useId()
  useLayoutEffect(() => {
    if (!open || !btn.current) { setPos(null); return }
    const place = () => {
      if (!btn.current) return
      const r = btn.current.getBoundingClientRect()
      setPos(align === 'right' ? { top: r.bottom + 4, right: Math.max(8, window.innerWidth - r.right) } : { top: r.bottom + 4, left: Math.max(8, r.left) })
    }
    place()
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => { window.removeEventListener('resize', place); window.removeEventListener('scroll', place, true) }
  }, [open, align])
  useEffect(() => {
    if (!open) return
    const down = (e: MouseEvent) => {
      const t = e.target as Node
      if (!root.current?.contains(t) && !menuRef.current?.contains(t)) setOpen(false)
    }
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { setOpen(false); btn.current?.focus() }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        const els = [...(menuRef.current?.querySelectorAll<HTMLElement>('[role=menuitem]') ?? [])]
        const i = els.indexOf(document.activeElement as HTMLElement)
        els[(i + (e.key === 'ArrowDown' ? 1 : -1) + els.length) % els.length]?.focus()
      }
    }
    document.addEventListener('mousedown', down); document.addEventListener('keydown', key)
    menuRef.current?.querySelector<HTMLElement>('[role=menuitem]')?.focus()
    return () => { document.removeEventListener('mousedown', down); document.removeEventListener('keydown', key) }
  }, [open, pos])
  const cls = cn('flex min-h-11 w-full items-center gap-2 rounded-sm px-3 text-left text-sm font-medium hover:bg-surface-2', 'focus-visible:bg-surface-2')
  return (
    <div ref={root} className={cn('relative', className)}>
      <button ref={btn} type="button" aria-label={label} aria-haspopup="menu" aria-expanded={open} aria-controls={open ? id : undefined} onClick={() => setOpen((o) => !o)}
        className="grid min-h-10 min-w-10 place-items-center rounded-full text-muted transition-colors hover:bg-surface-2 hover:text-fg">{trigger}</button>
      {open && pos && createPortal(
        <div ref={menuRef} id={id} role="menu" aria-label={label} style={{ top: pos.top, left: pos.left, right: pos.right }}
          className="fixed z-50 min-w-44 rounded-md border border-border bg-surface p-1 shadow-pop">
          {items.map((i) => i.href
            ? <a key={i.key} role="menuitem" href={i.href} className={cn(cls, i.danger && 'text-danger')} onClick={() => setOpen(false)}>{i.label}</a>
            : <button key={i.key} type="button" role="menuitem" className={cn(cls, i.danger && 'text-danger')} onClick={() => { setOpen(false); i.onSelect?.() }}>{i.label}</button>)}
        </div>,
        document.body,
      )}
    </div>
  )
}
