import { lazy, Suspense, useEffect, useState, useSyncExternalStore } from 'react'
import { Icon } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { dismissInstall, hasSuccess, installDismissed, isIosSafari, isStandalone, useStandalone, visits } from '@/lib/native'

const subOnline = (f: () => void) => { addEventListener('online', f); addEventListener('offline', f); return () => { removeEventListener('online', f); removeEventListener('offline', f) } }
export function useOnline(): boolean { return useSyncExternalStore(subOnline, () => navigator.onLine, () => true) }

/** Non-blocking: floats under the header, never shifts layout, ignores touches. */
export function OfflineBanner() {
  const { t } = useI18n()
  const online = useOnline()
  if (online) return null
  return (
    <div role="status" className="pointer-events-none fixed inset-x-0 z-30 flex justify-center px-4" style={{ top: 'calc(env(safe-area-inset-top) + 3.75rem)' }}>
      <span className="flex items-center gap-2 rounded-full border border-border bg-surface px-3.5 py-1.5 text-sm font-medium text-warn shadow-pop"><Icon name="wifioff" size={16} />{t('net.offline')}</span>
    </div>
  )
}

export interface BIPEvent extends Event { prompt: () => Promise<void>; userChoice: Promise<{ outcome: string }> }
let deferred: BIPEvent | null = null
const bipSubs = new Set<() => void>()
if (typeof window !== 'undefined') {
  addEventListener('beforeinstallprompt', (e) => { e.preventDefault(); deferred = e as BIPEvent; bipSubs.forEach((f) => f()) })
  addEventListener('appinstalled', () => { deferred = null; bipSubs.forEach((f) => f()) })
}
export const getDeferredPrompt = () => deferred
const subBip = (f: () => void) => { bipSubs.add(f); return () => { bipSubs.delete(f) } }
const subSuccess = (f: () => void) => { addEventListener('rc:success', f); return () => removeEventListener('rc:success', f) }

const InstallSheet = lazy(() => import('./InstallSheet'))

/** Install UX: Android native prompt / iOS "Add to Home Screen" sheet, only after a first success or a second visit, never when installed. */
export function InstallGate() {
  const standalone = useStandalone()
  const bip = useSyncExternalStore(subBip, getDeferredPrompt, () => null)
  const success = useSyncExternalStore(subSuccess, hasSuccess, () => false)
  const [show, setShow] = useState(false)
  const kind: 'android' | 'ios' | null = standalone || isStandalone() || installDismissed() ? null
    : bip && (success || visits() >= 2) ? 'android'
    : isIosSafari() && success ? 'ios' : null
  useEffect(() => {
    if (!kind) { setShow(false); return }
    const id = setTimeout(() => setShow(true), success ? 1500 : 4000)
    return () => clearTimeout(id)
  }, [kind, success])
  if (!kind || !show) return null
  return <Suspense fallback={null}><InstallSheet kind={kind} onClose={() => { dismissInstall(); setShow(false) }} /></Suspense>
}

/** Quiet "Install app" button when installable (Android BIP or iOS Safari), never shown in standalone. */
export function InstallButton() {
  const { t } = useI18n()
  const standalone = useStandalone()
  const bip = useSyncExternalStore(subBip, getDeferredPrompt, () => null)
  const [iosSheet, setIosSheet] = useState(false)
  const canInstall = !standalone && !isStandalone() && (!!bip || isIosSafari())
  if (!canInstall) return null
  const onClick = async () => {
    const ev = getDeferredPrompt()
    if (ev) {
      await ev.prompt()
      await ev.userChoice.catch(() => null)
    } else if (isIosSafari()) {
      setIosSheet(true)
    }
  }
  return (
    <>
      <button
        type="button"
        onClick={() => void onClick()}
        className="inline-flex min-h-11 items-center gap-1.5 px-3 text-xs text-muted underline-offset-2 hover:text-fg hover:underline"
      >
        <Icon name="download" size={14} />
        {t('pwa.install')}
      </button>
      {iosSheet && <Suspense fallback={null}><InstallSheet kind="ios" onClose={() => setIosSheet(false)} /></Suspense>}
    </>
  )
}
