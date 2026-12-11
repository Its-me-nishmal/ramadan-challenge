import { Link, Outlet, useRouterState } from '@tanstack/react-router'
import { Icon, Toaster, Button, toast } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { useTheme } from '@/lib/theme'
import { InstallButton, InstallGate, OfflineBanner } from '@/features/pwa/pwa'
import { hideSplash, useStandalone } from '@/lib/native'
import { useEffect } from 'react'
import { StaffChip } from '@/features/auth/StaffChip'
import { SoundToggle } from '@/features/pwa/SoundToggle'
import { LeaveMahal } from '@/features/buyer/LeaveMahal'

const STAFF = /^\/(volunteer|admin|super)(\/|$)/

export function Root() {
  const { t, lang, setLang } = useI18n()
  const { toggle } = useTheme()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const staff = STAFF.test(path)
  const standalone = useStandalone()
  useEffect(() => { hideSplash() }, [])
  useEffect(() => {
    try { if (localStorage.getItem('rc.updated')) { localStorage.removeItem('rc.updated'); toast({ title: t('pwa.updated'), icon: 'sparkle', duration: 2000 }) } } catch { /* ignore */ }
  }, []) // eslint-disable-line react-hooks/exhaustive-deps
  const w = staff ? 'max-w-2xl' : path === '/' ? 'max-w-5xl' : 'max-w-[30rem]'
  return (
    <div className="bg-grain app-bg flex min-h-dvh flex-col">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-2 focus:top-2 focus:z-[70] focus:rounded-md focus:bg-surface focus:p-3">Skip to content</a>
      <OfflineBanner />
      {!staff && <InstallGate />}
      <header className="no-print vt-header sticky top-0 z-20 pt-[env(safe-area-inset-top)] select-none">
        <div className={`mx-auto flex h-14 ${w} items-center justify-between gap-1 px-3 min-[360px]:px-4`}>
          <Link to="/" className="flex min-h-12 min-w-0 items-center gap-2 text-[1.0625rem] font-bold tracking-tight text-fg min-[360px]:gap-2.5 min-[360px]:text-lg"><Icon name="crescent" size={28} className="shrink-0 text-primary" strokeWidth={2} /><span className="truncate whitespace-nowrap">{t('app.name')}</span></Link>
          <div className="-mr-2 flex shrink-0 items-center">
            {!staff && <StaffChip />}
            <Button variant="ghost" className="gap-0.5 px-2.5 text-base font-bold text-fg min-[360px]:gap-1 min-[360px]:px-3" onClick={() => setLang(lang === 'ml' ? 'en' : 'ml')} aria-label={`${t('lang.label')}: ${lang === 'ml' ? 'English' : 'മലയാളം'}`}>{lang.toUpperCase()}<Icon name="chevron" size={18} /></Button>
            <Button variant="ghost" size="icon" className="text-fg" onClick={toggle} aria-label={t('theme.toggle')}><Icon name="sun" size={26} className="hidden [:root[data-theme=dark]_&]:block" /><Icon name="moon" size={26} className="[:root[data-theme=dark]_&]:hidden" /></Button>
          </div>
        </div>
      </header>
      <main id="main" className={`mx-auto w-full ${w} flex-1 px-4 pb-8 pt-1`}><Outlet /></main>
      {!staff && (
        <footer className="no-print pb-28 pt-2 text-center text-xs text-muted">
          <div className="flex flex-wrap items-center justify-center gap-2">
            <Link to="/legal/$doc" params={{ doc: 'refund' }} className="inline-flex min-h-11 items-center px-3 underline-offset-2 hover:underline">{t('legal.refund')}</Link>
            {!standalone && <InstallButton />}
            <SoundToggle />
          </div>
          {/^\/c\/[^/]+$/.test(path) && <div className="mt-1"><LeaveMahal /></div>}
          <p className="credit mt-2 flex flex-wrap items-center justify-center gap-x-1 gap-y-0 text-[0.6875rem] text-muted/80">
            <span>{t('dev.built')}</span>
            <a href="https://rayan-portal.vercel.app/#developer" target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-0.5 font-semibold text-primary underline-offset-2 hover:underline">{t('dev.name')}<Icon name="share" size={12} /></a>
            <span aria-hidden="true">·</span>
            <a href="https://rayan-portal.vercel.app/" target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center underline-offset-2 hover:underline">{t('dev.portfolio')}</a>
          </p>
        </footer>
      )}
      <Toaster closeLabel={t('common.close')} />
    </div>
  )
}
