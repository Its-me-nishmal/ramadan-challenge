import { useEffect, useRef } from 'react'
import { Icon } from './Icon'
import { haptic } from '@/lib/haptic'

const THRESHOLD = 72
/** Custom pull-to-refresh (the browser's is disabled via overscroll-behavior). Window-level, touch only, only when scrolled to top. */
export function PullToRefresh({ onRefresh, label = 'Refresh' }: { onRefresh: () => Promise<unknown> | void; label?: string }) {
  const el = useRef<HTMLDivElement>(null)
  const cb = useRef(onRefresh)
  cb.current = onRefresh
  useEffect(() => {
    const ind = el.current
    if (!ind || !matchMedia('(pointer: coarse)').matches) return
    let y0 = 0, pulling = false, busy = false, armed = false
    const set = (dy: number, anim: boolean) => {
      ind.style.transition = anim ? 'transform 260ms cubic-bezier(0.22,1,0.36,1), opacity 200ms' : 'none'
      ind.style.opacity = dy > 6 ? '1' : '0'
      ind.style.transform = `translateY(${dy}px) rotate(${dy * 4}deg)`
    }
    const start = (e: TouchEvent) => {
      if (busy || window.scrollY > 0 || document.querySelector('[role=dialog]') || e.touches.length !== 1) return
      y0 = e.touches[0]!.clientY; pulling = true; armed = false
    }
    const move = (e: TouchEvent) => {
      if (!pulling) return
      const dy = e.touches[0]!.clientY - y0
      if (dy <= 0 || window.scrollY > 0) { if (dy <= 0) { pulling = false; set(0, true) } return }
      const eased = Math.min(110, dy * 0.5)
      set(eased, false)
      const a = eased >= THRESHOLD * 0.6
      if (a && !armed) haptic.tick()
      armed = a
    }
    const end = async () => {
      if (!pulling) return
      pulling = false
      if (!armed) { set(0, true); return }
      busy = true; set(48, true)
      ind.firstElementChild?.classList.add('animate-spin')
      try { await cb.current() } catch { /* ignore */ }
      ind.firstElementChild?.classList.remove('animate-spin')
      busy = false; set(0, true)
    }
    addEventListener('touchstart', start, { passive: true }); addEventListener('touchmove', move, { passive: true })
    addEventListener('touchend', end); addEventListener('touchcancel', end)
    return () => { removeEventListener('touchstart', start); removeEventListener('touchmove', move); removeEventListener('touchend', end); removeEventListener('touchcancel', end) }
  }, [])
  return <div ref={el} className="ptr no-print" style={{ top: 'calc(env(safe-area-inset-top) + 8px)', opacity: 0, transform: 'translateY(0)' }} role="presentation" aria-label={label}><Icon name="refresh" size={18} /></div>
}
