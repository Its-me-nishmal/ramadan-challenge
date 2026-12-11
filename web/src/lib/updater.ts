/** Health-check driven update: /healthz exposes the deployed build; when it changes, ask the service worker to fetch the new build right away. */
let base = ''
let busy = false

async function version(): Promise<string> {
  try {
    const r = await fetch('/healthz', { cache: 'no-store' })
    if (!r.ok) return ''
    const j = (await r.json()) as { version?: string }
    return j.version && j.version !== 'dev' ? j.version : ''
  } catch { return '' }
}

export function watchDeploys(reg: ServiceWorkerRegistration) {
  let last = 0
  const check = async () => {
    if (busy || !navigator.onLine || Date.now() - last < 30_000) return
    busy = true; last = Date.now()
    try {
      const v = await version()
      if (!v) return
      if (!base) { base = v; return }
      if (v !== base) { base = v; await reg.update().catch(() => {}) }
    } finally { busy = false }
  }
  void check()
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') void check() })
  window.addEventListener('online', () => void check())
  setInterval(() => void check(), 5 * 60_000)
}
