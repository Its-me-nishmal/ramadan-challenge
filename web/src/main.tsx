import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider } from '@tanstack/react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { registerSW } from 'virtual:pwa-register'
import './styles/index.css'
import { router } from './router'
import { I18nProvider } from './lib/i18n'
import { watchDeploys } from './lib/updater'
import { countVisit, initKeyboardAssist } from './lib/native'

const qc = new QueryClient({ defaultOptions: { queries: { refetchOnWindowFocus: false, networkMode: 'offlineFirst' } } })
countVisit()
initKeyboardAssist()

// SW update flow: a new build is applied silently as soon as it is safe (no open sheet / focused field), or when the app goes to the background.
const busy = () => !!document.querySelector('[role=dialog]') || !!document.activeElement?.matches?.('input,textarea,select')
const updateSW = registerSW({
  immediate: true,
  onNeedRefresh() {
    const apply = () => { try { localStorage.setItem('rc.updated', '1') } catch { /* ignore */ } void updateSW(true) }
    if (!busy()) { apply(); return }
    const iv = setInterval(() => { if (!busy()) { clearInterval(iv); apply() } }, 4000)
    document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'hidden') { clearInterval(iv); apply() } }, { once: true })
  },
  onRegisteredSW(_url, reg) {
    if (!reg) return
    watchDeploys(reg)
    let last = Date.now()
    document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible' && Date.now() - last > 60_000) { last = Date.now(); void reg.update().catch(() => {}) } })
    setInterval(() => void reg.update().catch(() => {}), 30 * 60_000)
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={qc}>
      <I18nProvider><RouterProvider router={router} /></I18nProvider>
    </QueryClientProvider>
  </StrictMode>,
)
