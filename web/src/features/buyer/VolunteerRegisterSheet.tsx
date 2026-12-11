import { useEffect, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { Button, Field, Icon, Input, Sheet } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { ApiError } from '@/lib/api'
import { authed } from '@/lib/authed-api'
import { DEV_AUTH, FIREBASE_CONFIGURED, normalizePhone10, signInDevPhone } from '@/features/auth/store'
import { fp } from '@/features/auth/ui'
import { BLOCKED_SECONDS, RESEND_SECONDS, isOtpBlocked, otpErrorKey, useResendTimer } from '@/features/auth/otp'

export interface VolunteerRegisterSheetProps {
  open: boolean
  onOpenChange: (o: boolean) => void
  campaignSlug: string
  campaignTitle: string
}

export function VolunteerRegisterSheet({ open, onOpenChange, campaignSlug, campaignTitle }: VolunteerRegisterSheetProps) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [step, setStep] = useState<'form' | 'otp' | 'done'>('form')
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [code, setCode] = useState('')
  const [devOtp, setDevOtp] = useState('')
  const [status, setStatus] = useState<'pending' | 'active'>('pending')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [box, setBox] = useState<HTMLDivElement | null>(null)
  const timer = useResendTimer()
  const qc = useQueryClient()

  useEffect(() => {
    if (open) {
      setStep('form')
      setCode('')
      setDevOtp('')
      setErr('')
    }
  }, [open])

  const sendOtp = async () => {
    if (name.trim().length < 2) { setErr(t('co.err.name')); return }
    const digits = normalizePhone10(phone)
    if (digits.length !== 10) { setErr(t('co.err.phone')); return }
    const wait = timer.left(digits)
    if (wait > 0) { setErr(t('otp.wait', { s: wait })); return }
    setBusy(true); setErr('')
    try {
      if (DEV_AUTH) {
        const res = await authed.auth.sendOtp(digits)
        setDevOtp(res.dev_otp ?? '123456')
        setStep('otp')
      } else if (FIREBASE_CONFIGURED) {
        if (!box) return
        const fb = await import('@/features/auth/firebase')
        await fb.sendOtp(phone, box)
        timer.start(digits, RESEND_SECONDS)
        setStep('otp')
      } else {
        setErr(t('st.login_unconfigured'))
      }
    } catch (e) {
      if (!DEV_AUTH) { if (isOtpBlocked(e)) timer.start(digits, BLOCKED_SECONDS); setErr(t(otpErrorKey(e) as never)) }
      else setErr(e instanceof Error ? e.message : t('common.error'))
    } finally {
      setBusy(false)
    }
  }

  const verifyAndRegister = async () => {
    setBusy(true); setErr('')
    try {
      const digits = normalizePhone10(phone)
      if (DEV_AUTH) {
        const res = await authed.auth.verifyOtp(digits, code.trim())
        signInDevPhone(res.phone || digits, res.role ?? 'volunteer')
        const vol = await authed.volunteer.register(campaignSlug, name.trim(), res.phone || digits)
        setStatus(vol.status === 'active' ? 'active' : 'pending')
        void qc.invalidateQueries({ queryKey: ['staff-me'] })
        setStep('done')
      } else {
        const fb = await import('@/features/auth/firebase')
        await fb.confirmOtp(code.trim())
        const vol = await authed.volunteer.register(campaignSlug, name.trim())
        setStatus(vol.status === 'active' ? 'active' : 'pending')
        void qc.invalidateQueries({ queryKey: ['staff-me'] })
        setStep('done')
      }
    } catch (e) {
      if (e instanceof ApiError && e.code === 'reg_closed') setErr(t('camp.vol_reg_closed'))
      else if (e instanceof ApiError && e.status === 400) setErr(t('st.otp_wrong'))
      else setErr(t(otpErrorKey(e) as never))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange} title={t('camp.vol_reg_title')} description={campaignTitle}>
      {step === 'form' && (
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void sendOtp() }}>
          <Field label={t('st.your_name')}>
            {(p) => <Input {...fp(p)} value={name} onChange={(e) => setName(e.target.value)} maxLength={60} autoComplete="name" required />}
          </Field>
          <Field label={t('st.phone')} error={err}>
            {(p) => <Input {...fp(p)} type="tel" inputMode="tel" autoComplete="tel" value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="98470 00000" required />}
          </Field>
          <Button type="submit" size="lg" className="w-full" loading={busy}>{t('st.send_otp')}</Button>
        </form>
      )}
      {step === 'otp' && (
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void verifyAndRegister() }}>
          {DEV_AUTH && devOtp && (
            <p className="rounded-sm bg-surface-2 px-3 py-1.5 text-center text-xs text-muted">
              Dev OTP: <span className="font-mono font-semibold text-fg">{devOtp}</span>
            </p>
          )}
          <Field label={t('st.otp')} error={err}>
            {(p) => <Input {...fp(p)} inputMode="numeric" autoComplete="one-time-code" maxLength={6} value={code} onChange={(e) => setCode(e.target.value)} className="num text-center text-2xl tracking-[0.4em]" required />}
          </Field>
          <Button type="submit" size="lg" className="w-full" loading={busy}>{t('camp.vol_reg_submit')}</Button>
          {(() => { const w = timer.left(normalizePhone10(phone)); return <Button type="button" variant="secondary" className="w-full" disabled={w > 0 || busy} onClick={() => void sendOtp()}>{w > 0 ? t('otp.resend_in', { s: w }) : t('otp.resend')}</Button> })()}
          <Button type="button" variant="ghost" className="w-full" onClick={() => { setStep('form'); setCode(''); setErr('') }}>{t('st.change_phone')}</Button>
        </form>
      )}
      {step === 'done' && (
        <div className="space-y-4 py-2 text-center">
          <div className={`mx-auto grid size-12 place-items-center rounded-full ${status === 'active' ? 'bg-success/15 text-success' : 'bg-warn/15 text-warn'}`} aria-hidden="true">
            <Icon name={status === 'active' ? 'check' : 'clock'} size={24} />
          </div>
          <div className="space-y-1">
            <h3 className="text-base font-semibold">
              {status === 'active' ? t('camp.vol_reg_active_title') : t('camp.vol_reg_pending_title')}
            </h3>
            <p className="text-sm text-muted">
              {status === 'active' ? t('camp.vol_reg_active_body') : t('camp.vol_reg_pending_body')}
            </p>
          </div>
          {status === 'active' ? (
            <Button size="lg" className="w-full" onClick={() => { onOpenChange(false); void navigate({ to: '/volunteer' as never }) }}>
              {t('camp.vol_reg_open_dashboard')}
            </Button>
          ) : (
            <Button variant="secondary" size="lg" className="w-full" onClick={() => onOpenChange(false)}>
              {t('common.close')}
            </Button>
          )}
        </div>
      )}
      <div ref={setBox} />
    </Sheet>
  )
}
