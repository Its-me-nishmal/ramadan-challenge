import { useEffect, useState } from 'react'
/** Keeps an element mounted for `ms` after `show` turns false so a CSS exit animation (data-state=closed) can play. */
export function usePresence(show: boolean, ms = 200): { mounted: boolean; state: 'open' | 'closed' } {
  const [mounted, setMounted] = useState(show)
  useEffect(() => {
    if (show) { setMounted(true); return }
    const id = setTimeout(() => setMounted(false), ms)
    return () => clearTimeout(id)
  }, [show, ms])
  return { mounted: show || mounted, state: show ? 'open' : 'closed' }
}
