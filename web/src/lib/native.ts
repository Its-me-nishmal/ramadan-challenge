import { useEffect, useState, useSyncExternalStore } from 'react'

/** True when launched from the home screen (Android/desktop display-mode or iOS navigator.standalone). */
export function isStandalone(): boolean {
  if (typeof window === 'undefined') return false
  return (window.matchMedia?.('(display-mode: standalone)').matches ?? false) || (navigator as Navigator & { standalone?: boolean }).standalone === true
}
const subStandalone = (f: () => void) => { const m = matchMedia('(display-mode: standalone)'); m.addEventListener('change', f); return () => m.removeEventListener('change', f) }
export function useStandalone(): boolean { return useSyncExternalStore(subStandalone, isStandalone, () => false) }

export function isIosSafari(): boolean {
  const ua = navigator.userAgent
  const ios = /iPad|iPhone|iPod/.test(ua) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
  return ios && /Safari/.test(ua) && !/(CriOS|FxiOS|EdgiOS|OPiOS|GSA)/.test(ua)
}

const lsGet = (k: string) => { try { return localStorage.getItem(k) } catch { return null } }
const lsSet = (k: string, v: string) => { try { localStorage.setItem(k, v) } catch { /* ignore */ } }
/** Count one visit per browser session. */
export function countVisit(): number {
  try {
    if (!sessionStorage.getItem('rc.visitCounted')) { sessionStorage.setItem('rc.visitCounted', '1'); lsSet('rc.visits', String(Number(lsGet('rc.visits') ?? 0) + 1)) }
  } catch { /* ignore */ }
  return Number(lsGet('rc.visits') ?? 0)
}
/** Call after a successful order: unlocks the install prompt. */
export function markSuccess() { lsSet('rc.success', '1'); try { dispatchEvent(new Event('rc:success')) } catch { /* ignore */ } }
export const hasSuccess = () => lsGet('rc.success') === '1'
export const visits = () => Number(lsGet('rc.visits') ?? 0)
export function installDismissed(): boolean { const t = Number(lsGet('rc.install.dismissed') ?? 0); return !!t && Date.now() - t < 14 * 864e5 }
export function dismissInstall() { lsSet('rc.install.dismissed', String(Date.now())) }

/** Sync <meta name=theme-color> with a manual theme choice; null restores the media-query defaults. */
export function syncThemeColor(theme: 'light' | 'dark' | null) {
  const metas = document.querySelectorAll<HTMLMetaElement>('meta[name=theme-color]')
  metas.forEach((m) => {
    const med = m.getAttribute('media') ?? ''
    m.content = theme ? (theme === 'dark' ? '#000000' : '#ffffff') : /dark/.test(med) ? '#000000' : '#ffffff'
  })
}

/** Remove the inline launch splash once the app has painted. */
export function hideSplash() {
  const el = document.getElementById('splash')
  if (!el) return
  requestAnimationFrame(() => requestAnimationFrame(() => { el.classList.add('out'); setTimeout(() => el.remove(), 260) }))
}

/** Keep focused inputs visible above the on-screen keyboard (iOS resizes only the visual viewport). */
export function initKeyboardAssist() {
  const vv = window.visualViewport
  const upd = () => {
    const inset = vv ? Math.max(0, window.innerHeight - vv.height - vv.offsetTop) : 0
    document.documentElement.style.setProperty('--kb', `${Math.round(inset)}px`)
  }
  vv?.addEventListener('resize', upd); vv?.addEventListener('scroll', upd)
  addEventListener('focusin', (e) => {
    const el = e.target
    if (!(el instanceof HTMLElement) || !el.matches('input:not([type=checkbox]):not([type=radio]),textarea,select')) return
    const go = () => { try { el.scrollIntoView({ block: 'center', behavior: 'smooth' }) } catch { /* ignore */ } }
    setTimeout(go, 120); setTimeout(go, 380)
  })
}

export function useVisible(): boolean {
  const [v, setV] = useState(() => document.visibilityState === 'visible')
  useEffect(() => { const f = () => setV(document.visibilityState === 'visible'); document.addEventListener('visibilitychange', f); return () => document.removeEventListener('visibilitychange', f) }, [])
  return v
}
