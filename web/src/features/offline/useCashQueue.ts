import { useEffect, useSyncExternalStore } from 'react'
import { authed } from '@/lib/authed-api'
import { useAuth } from '@/features/auth/store'
import { CashQueue, idbStore, type CashBody } from './queue'

let q: CashQueue | null = null
export function getCashQueue(): CashQueue {
  q ??= new CashQueue(idbStore(), (b, k) => authed.volunteer.cashOrder(b, k))
  return q
}

/** Registers a one-off Background Sync (Chromium). The SW snippet only pings open tabs; flushing happens in the page. */
export async function registerBackgroundSync(): Promise<void> {
  try {
    const reg = await navigator.serviceWorker?.ready
    const sync = (reg as unknown as { sync?: { register(tag: string): Promise<void> } } | undefined)?.sync
    await sync?.register('cash-sync')
  } catch { /* unsupported or denied: online/focus flush still works */ }
}

export function useCashQueue() {
  const queue = getCashQueue()
  const items = useSyncExternalStore(queue.subscribe, queue.snapshot)
  const { status } = useAuth()
  useEffect(() => {
    if (status !== 'in') return
    const go = () => { if (navigator.onLine) void queue.flush() }
    const vis = () => { if (!document.hidden) go() }
    const onMsg = (e: MessageEvent) => { if (e.data?.type === 'rc-cash-sync') go() }
    go()
    window.addEventListener('online', go)
    window.addEventListener('focus', go)
    document.addEventListener('visibilitychange', vis)
    navigator.serviceWorker?.addEventListener('message', onMsg)
    return () => {
      window.removeEventListener('online', go); window.removeEventListener('focus', go)
      document.removeEventListener('visibilitychange', vis); navigator.serviceWorker?.removeEventListener('message', onMsg)
    }
  }, [status, queue])
  return {
    items: [...items].reverse(),
    pending: queue.pending(items),
    add: async (body: CashBody, label: string) => {
      const it = await queue.enqueue(body, label)
      void registerBackgroundSync()
      if (navigator.onLine) void queue.flush()
      return it
    },
    retry: (k: string) => queue.retry(k),
    remove: (k: string) => queue.remove(k),
    flush: () => queue.flush(),
  }
}
