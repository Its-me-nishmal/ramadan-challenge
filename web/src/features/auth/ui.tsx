import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { useLocation, useNavigate } from '@tanstack/react-router'
import { Button, Card, Field, Icon, Input, Skeleton, cn } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { useTheme } from '@/lib/theme'
import { haptic } from '@/lib/haptic'
import { ApiError } from '@/lib/api'
import { authed } from '@/lib/authed-api'
import type { SSEMode } from '@/lib/sse'
import type { StaffRole } from '@/lib/authed-types'
import { DEV_AUTH, FIREBASE_CONFIGURED, initAuth, normalizePhone10, signInDevPhone, useAuth } from './store'
import { Glyph } from './icons'
import { Menu } from './Menu'
import { useWebOtp } from './webotp'
import { BLOCKED_SECONDS, RESEND_SECONDS, isOtpBlocked, otpErrorKey, useResendTimer } from './otp'

/** Spread for Field render-prop args onto Input/Select without leaking unknown DOM props. */
export const fp = (p: { id: string; describedBy: string | undefined; invalid: boolean }) => ({ id: p.id, 'aria-describedby': p.describedBy, 'aria-invalid': p.invalid || undefined })

/** Connection dot: connecting / live / polling. Colour plus sr text. */
export function LiveDot({ mode }: { mode: SSEMode }) {
  const { t } = useI18n()
  const label = mode === 'sse' ? t('net.live') : mode === 'poll' ? t('st.mode_polling') : mode === 'closed' ? t('st.mode_off') : t('st.mode_connecting')
  const color = mode === 'sse' ? 'bg-success' : mode === 'poll' ? 'bg-warn' : 'bg-muted'
  return (
    <span className="inline-flex items-center" role="status" aria-label={label} title={label}>
      <span className={cn('size-2 rounded-full', color, mode === 'connecting' && 'animate-pulse')} aria-hidden="true" />
    </span>
  )
}

/** Sub-route helper inside an area mounted at /base and /base/*. Returns the first segment after base ('' = home). */
export function useSubRoute(base: string): { seg: string; rest: string[]; go: (to: string) => void } {
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const parts = pathname.slice(base.length).split('/').filter(Boolean)
  return { seg: parts[0] ?? '', rest: parts.slice(1), go: (to) => void navigate({ to: to as never }) }
}

/** Staff areas hide the buyer chrome from Root (header, footer, main padding) and use the shell below. */
const HIDE_ROOT = 'html[data-staff] #root > div > header,html[data-staff] #root > div > footer{display:none}html[data-staff] #main{max-width:none;padding:0}'
function StaffChrome() {
  useEffect(() => { document.documentElement.dataset.staff = '1'; return () => { delete document.documentElement.dataset.staff } }, [])
  return <style>{HIDE_ROOT}</style>
}

/** per-tab scroll positions, so switching tabs restores where you were (like native tab bars) */
const tabScroll = new Map<string, number>()

export interface ShellTab { seg: string; label: string; icon: ReactNode }

/** Slim top bar (mark, title, live dot, language, theme, account menu), top tabs on desktop, bottom tab bar on mobile. */
export function StaffShell({ title, mode, tabs, current = '', go, wide, children }: { title: string; mode?: SSEMode; tabs?: ShellTab[]; current?: string; go?: (to: string) => void; wide?: boolean; children: ReactNode }) {
  const { t, lang, setLang } = useI18n()
  const { toggle } = useTheme()
  const a = useAuth()
  const base = '/' + (typeof location !== 'undefined' ? location.pathname.split('/')[1] ?? '' : '')
  const width = wide ? 'max-w-6xl' : 'max-w-[30rem]'
  const link = (tb: ShellTab) => (tb.seg ? `${base}/${tb.seg}` : base)
  const nav = (tb: ShellTab) => (e: React.MouseEvent) => { if (e.metaKey || e.ctrlKey || e.shiftKey || !go) return; e.preventDefault(); if (tb.seg === current) { window.scrollTo({ top: 0, behavior: 'smooth' }); return } tabScroll.set(`${base}/${current}`, window.scrollY); haptic.light(); go(link(tb)) }
  useLayoutEffect(() => {
    const y = tabScroll.get(`${base}/${current}`)
    if (y == null) return
    const id = requestAnimationFrame(() => requestAnimationFrame(() => window.scrollTo(0, y)))
    return () => cancelAnimationFrame(id)
  }, [base, current])
  const barRef = useRef<HTMLDivElement>(null)
  useEffect(() => { barRef.current?.querySelector<HTMLElement>('[aria-current=page]')?.scrollIntoView({ inline: 'center', block: 'nearest' }) }, [current])
  const side = !!(wide && tabs)
  const [slim, setSlim] = useState(() => { try { return localStorage.getItem('rc.side') === '1' } catch { return false } })
  const toggleSlim = () => setSlim((v) => { try { localStorage.setItem('rc.side', v ? '0' : '1') } catch { /* ignore */ } return !v })
  const iconBtn = '!min-h-11 !min-w-11 !rounded-full !px-0 text-muted hover:text-fg'
  return (
    <div className={cn('min-h-dvh', tabs && 'pb-[calc(4rem+env(safe-area-inset-bottom))] sm:pb-0')}>
      <StaffChrome />
      <header className="no-print vt-header sticky top-0 z-20 border-b border-border bg-bg/85 pt-[env(safe-area-inset-top)] backdrop-blur">
        <div className={cn('mx-auto flex h-14 items-center gap-2 px-3 min-[400px]:gap-3 min-[400px]:px-4', width, side && 'lg:max-w-none')}>
          <span className="grid size-8 shrink-0 place-items-center rounded-md bg-primary text-primary-fg" aria-hidden="true"><Icon name="moon" size={18} /></span>
          <h1 className="truncate text-base font-semibold">{title}</h1>
          {mode && <LiveDot mode={mode} />}
          {a.mode === 'dev' && <span className="rounded-sm border border-border px-1.5 text-[10px] font-bold uppercase tracking-wide text-muted">dev</span>}
          {tabs && (
            <nav aria-label={title} className={cn('ml-4 hidden min-w-0 gap-1 overflow-x-auto [scrollbar-width:none] sm:flex [&::-webkit-scrollbar]:hidden', side && 'lg:hidden')}>
              {tabs.map((tb) => (
                <a key={tb.seg} href={link(tb)} onClick={nav(tb)} aria-current={tb.seg === current ? 'page' : undefined}
                  className={cn('shrink-0 whitespace-nowrap rounded-full px-3.5 py-1.5 text-sm font-medium transition-colors', tb.seg === current ? 'bg-surface-2 text-fg' : 'text-muted hover:text-fg')}>{tb.label}</a>
              ))}
            </nav>
          )}
          <div className="ml-auto flex items-center">
            <Button variant="ghost" size="icon" className={iconBtn} onClick={() => setLang(lang === 'ml' ? 'en' : 'ml')} aria-label={t('lang.label')} title={t('lang.toggle')}><Icon name="globe" size={18} /></Button>
            <Button variant="ghost" size="icon" className={iconBtn} onClick={toggle} aria-label={t('theme.toggle')}>
              <Icon name="sun" size={18} className="hidden [:root[data-theme=dark]_&]:block" /><Icon name="moon" size={18} className="[:root[data-theme=dark]_&]:hidden" />
            </Button>
            {a.status === 'in' && <Menu label={t('st.account')} trigger={<Glyph name="user" size={18} />} items={[{ key: 'out', label: <><Glyph name="logout" size={16} />{t('st.sign_out')}</>, onSelect: () => void a.signOut() }]} />}
          </div>
        </div>
      </header>
      <div className={cn(side && 'lg:flex')}>
        {side && (
          <aside className={cn('no-print sticky top-14 hidden h-[calc(100dvh-3.5rem)] shrink-0 flex-col gap-1 overflow-y-auto border-r border-border bg-surface/60 p-2 transition-[width] duration-200 lg:flex', slim ? 'w-[4.5rem]' : 'w-56')}>
            <nav aria-label={title} className="flex flex-1 flex-col gap-1">
              {tabs!.map((tb) => (
                <a key={tb.seg} href={link(tb)} onClick={nav(tb)} title={tb.label} aria-current={tb.seg === current ? 'page' : undefined}
                  className={cn('flex min-h-11 items-center gap-3 rounded-xl px-3 text-sm font-medium transition-colors', slim && 'justify-center px-0', tb.seg === current ? 'bg-primary-soft text-primary' : 'text-muted hover:bg-surface-2 hover:text-fg')}>
                  <span className="shrink-0">{tb.icon}</span>{!slim && <span className="truncate">{tb.label}</span>}<span className="sr-only">{slim ? tb.label : ''}</span>
                </a>
              ))}
            </nav>
            <button type="button" onClick={toggleSlim} aria-label={slim ? 'Expand sidebar' : 'Collapse sidebar'} aria-pressed={slim}
              className="flex min-h-11 items-center justify-center gap-2 rounded-xl text-xs font-medium text-muted transition-colors hover:bg-surface-2 hover:text-fg">
              <Icon name="chevron" size={18} className={slim ? '-rotate-90' : 'rotate-90'} />{!slim && <span>{lang === 'ml' ? 'ചുരുക്കുക' : 'Collapse'}</span>}
            </button>
          </aside>
        )}
        <div className="min-w-0 flex-1"><div className={cn('mx-auto px-4 py-5 lg:px-6', width)}>{children}</div></div>
      </div>
      {tabs && (
        <nav aria-label={title} className="no-print vt-tabbar fixed inset-x-0 bottom-0 z-20 select-none border-t border-border bg-surface/95 pt-1 backdrop-blur sm:hidden" style={{ paddingBottom: 'max(6px, env(safe-area-inset-bottom))' }}>
          <div ref={barRef} className="relative mx-auto flex max-w-[30rem] overflow-x-auto overscroll-x-contain [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
            {tabs.map((tb) => (
              <a key={tb.seg} href={link(tb)} onClick={nav(tb)} aria-current={tb.seg === current ? 'page' : undefined}
                className={cn('tab press relative flex min-h-12 min-w-[4.5rem] flex-[1_0_auto] flex-col items-center justify-center gap-0.5 whitespace-nowrap px-1.5 text-[11px] font-medium transition-[color,scale] duration-150 before:absolute before:inset-x-[22%] before:-top-1 before:h-0.5 before:rounded-full before:bg-primary before:opacity-0 before:transition-opacity', tb.seg === current ? 'text-primary before:opacity-100' : 'text-muted')}>
                {tb.icon}{tb.label}
              </a>
            ))}
          </div>
        </nav>
      )}
    </div>
  )
}

/** Compact error with retry; 403 shows the "wrong role" message. */
export function ErrorBox({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const { t } = useI18n()
  const a = useAuth()
  const forbidden = error instanceof ApiError && (error.status === 403)
  return (
    <div role="alert" className="flex flex-wrap items-center justify-center gap-3 rounded-md border border-border bg-surface p-4 text-sm">
      <Icon name="alert" size={18} className="text-danger" />
      <span className="font-medium">{forbidden ? t('st.forbidden') : t('common.error')}</span>
      {onRetry && !forbidden && <Button variant="secondary" size="icon" className="!min-h-11 !min-w-11" onClick={onRetry} aria-label={t('common.retry')}><Icon name="refresh" size={16} /></Button>}
      {forbidden && <Button variant="secondary" className="!min-h-11 !px-3 text-sm" onClick={() => void a.signOut()}>{t('st.sign_out')}</Button>}
    </div>
  )
}

export const ListSkeleton = ({ rows = 4 }: { rows?: number }) => (
  <div className="space-y-2" aria-hidden="true">{Array.from({ length: rows }, (_, i) => <Skeleton key={i} className="h-14 w-full !rounded-md" />)}</div>
)
export function Empty({ icon = 'package', text }: { icon?: 'package' | 'check' | 'users' | 'receipt'; text: string }) {
  return <p className="flex items-center justify-center gap-2 py-10 text-sm text-muted"><Icon name={icon} size={18} />{text}</p>
}

const ROLE_TITLE = { volunteer: 'st.vol_title', mahal_admin: 'st.admin_title', super: 'st.super_title' } as const

/** Gate: loads auth, shows login when signed out. Children render only when signed in (and role matches in dev mode). */
export function AuthGate({ role, children }: { role: StaffRole; children: ReactNode }) {
  const { t } = useI18n()
  const a = useAuth()
  useEffect(() => { initAuth() }, [])
  const title = t(ROLE_TITLE[role])
  if (a.status === 'loading') return <StaffShell title={title}><ListSkeleton rows={3} /></StaffShell>
  if (a.status === 'out') return <StaffShell title={title}><LoginPanel role={role} /></StaffShell>
  if (a.mode === 'dev' && a.role && a.role !== role) {
    return (
      <StaffShell title={title}>
        <Card className="mx-auto mt-8 max-w-sm space-y-3 text-center">
          <p className="text-sm font-medium">{t('st.dev_role_mismatch', { have: a.role, need: role })}</p>
          <Button variant="secondary" onClick={() => void a.signOut()}>{t('st.sign_out')}</Button>
        </Card>
      </StaffShell>
    )
  }
  return <>{children}</>
}

export function LoginPanel({ role }: { role: StaffRole }) {
  const { t } = useI18n()
  return (
    <div className="bg-pattern mx-auto max-w-sm space-y-3 rounded-lg p-3 pt-6">
      {(DEV_AUTH || FIREBASE_CONFIGURED)
        ? <PhoneOtp title={t(ROLE_TITLE[role])} />
        : <p className="py-10 text-center text-sm text-muted">{t('st.login_unconfigured')}</p>}
    </div>
  )
}

function PhoneOtp({ title }: { title: string }) {
  const { t } = useI18n()
  const [phone, setPhone] = useState('')
  const [code, setCode] = useState('')
  const [step, setStep] = useState<'phone' | 'code'>('phone')
  const [devOtp, setDevOtp] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [box, setBox] = useState<HTMLDivElement | null>(null)
  const timer = useResendTimer()
  const codeRef = useRef<HTMLInputElement>(null)
  const busyRef = useRef(false)

  // Move focus to the code box as soon as it appears (after the slide-in settles).
  useEffect(() => { if (step === 'code') { const id = setTimeout(() => codeRef.current?.focus(), 60); return () => clearTimeout(id) } }, [step])
  // Auto-read the SMS (WebOTP) and submit.
  useWebOtp(step === 'code' && !DEV_AUTH, (c) => { setCode(c); void verify(c) })

  const send = async () => {
    const digits = normalizePhone10(phone)
    if (digits.length !== 10) { setErr(t('co.err.phone')); return }
    const wait = timer.left(digits)
    if (wait > 0) { setErr(t('otp.wait', { s: wait })); return }
    setBusy(true); setErr('')
    try {
      if (DEV_AUTH) {
        const res = await authed.auth.sendOtp(digits)
        setDevOtp(res.dev_otp ?? '123456')
        setStep('code')
      } else {
        if (!box) return
        const fb = await import('./firebase')
        await fb.sendOtp(phone, box)
        timer.start(digits, RESEND_SECONDS)
        setStep('code')
      }
    } catch (e) {
      if (!DEV_AUTH) { if (isOtpBlocked(e)) timer.start(digits, BLOCKED_SECONDS); setErr(t(otpErrorKey(e) as never)) }
      else setErr(e instanceof Error ? e.message : t('common.error'))
    } finally {
      setBusy(false)
    }
  }

  const verify = async (value = code) => {
    const c = value.replace(/\D/g, '')
    if (busyRef.current || c.length !== 6) return
    busyRef.current = true
    setBusy(true); setErr('')
    try {
      if (DEV_AUTH) {
        const digits = normalizePhone10(phone)
        const res = await authed.auth.verifyOtp(digits, c)
        signInDevPhone(res.phone || digits, res.role ?? null)
      } else {
        const fb = await import('./firebase')
        await fb.confirmOtp(c)
      }
    } catch (e) {
      setErr(e instanceof ApiError && e.status >= 400 && e.status < 500 ? t('st.otp_wrong') : t(otpErrorKey(e) as never))
      setCode('')
      setTimeout(() => codeRef.current?.focus(), 0)
    } finally {
      busyRef.current = false
      setBusy(false)
    }
  }

  return (
    <Card className="space-y-4">
      <h2 className="text-lg font-semibold">{title}</h2>
      <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void (step === 'phone' ? send() : verify()) }}>
        {step === 'phone' ? (
          <Field label={t('st.phone')} error={err}>
            {(p) => <Input {...fp(p)} type="tel" inputMode="tel" autoComplete="tel" autoFocus value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="98470 00000" required />}
          </Field>
        ) : (
          <div className="space-y-2">
            {DEV_AUTH && devOtp && (
              <p className="rounded-sm bg-surface-2 px-3 py-1.5 text-center text-xs text-muted">
                Dev OTP: <span className="font-mono font-semibold text-fg">{devOtp}</span>
              </p>
            )}
            <Field label={t('st.otp')} error={err}>
              {(p) => <Input {...fp(p)} ref={codeRef} type="text" inputMode="numeric" pattern="[0-9]*" autoComplete="one-time-code" enterKeyHint="done" maxLength={6} value={code} onChange={(e) => { const v = e.target.value.replace(/\D/g, '').slice(0, 6); setCode(v); if (err) setErr(''); if (v.length === 6) void verify(v) }} className="num otp-box text-center text-2xl tracking-[0.4em]" required />}
            </Field>
          </div>
        )}
        <Button type="submit" size="lg" className="w-full" loading={busy}>{step === 'phone' ? t('st.send_otp') : t('st.verify_otp')}</Button>
        {step === 'code' && (() => { const w = timer.left(normalizePhone10(phone)); return <Button type="button" variant="secondary" className="w-full" disabled={w > 0 || busy} onClick={() => void send()}>{w > 0 ? t('otp.resend_in', { s: w }) : t('otp.resend')}</Button> })()}
        {step === 'code' && <Button type="button" variant="ghost" className="w-full" onClick={() => { setStep('phone'); setCode(''); setErr(''); setDevOtp('') }}>{t('st.change_phone')}</Button>}
      </form>
      <div ref={setBox} />
    </Card>
  )
}
