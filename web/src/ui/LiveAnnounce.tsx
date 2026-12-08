import { useEffect, useRef, useState } from 'react'
/** Screen-reader live region that applies updates at most once per `ms` (default 10 s). */
export function LiveAnnounce({ text, ms = 10_000 }: { text: string; ms?: number }) {
  const [shown, setShown] = useState(text)
  const last = useRef(0)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => {
    const wait = last.current + ms - Date.now()
    if (wait <= 0) { last.current = Date.now(); setShown(text) }
    else { clearTimeout(timer.current); timer.current = setTimeout(() => { last.current = Date.now(); setShown(text) }, wait) }
    return () => clearTimeout(timer.current)
  }, [text, ms])
  return <p className="sr-only" role="status" aria-live="polite" aria-atomic="true">{shown}</p>
}
