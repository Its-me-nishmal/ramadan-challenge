import { useCallback, useEffect, useState } from 'react'

/** Seconds a number must wait before another SMS is requested (each SMS beyond the free daily allowance is billed). */
export const RESEND_SECONDS = 60
/** After Firebase rate-limits a number/IP, retrying only extends the block. */
export const BLOCKED_SECONDS = 300

/** Maps Firebase phone-auth error codes to i18n keys (never show raw "Firebase: Error (auth/...)" text). */
export function otpErrorKey(e: unknown): string {
  const code = typeof e === 'object' && e && 'code' in e ? String((e as { code: unknown }).code) : ''
  switch (code) {
    case 'auth/too-many-requests': return 'otp.err.too_many'
    case 'auth/quota-exceeded': return 'otp.err.quota'
    case 'auth/invalid-phone-number':
    case 'auth/missing-phone-number': return 'otp.err.phone'
    case 'auth/invalid-verification-code':
    case 'auth/missing-verification-code': return 'st.otp_wrong'
    case 'auth/code-expired':
    case 'auth/session-expired': return 'otp.err.expired'
    case 'auth/network-request-failed': return 'otp.err.network'
    case 'auth/invalid-app-credential':
    case 'auth/captcha-check-failed': return 'otp.err.captcha'
    case 'auth/operation-not-allowed':
    case 'auth/billing-not-enabled': return 'otp.err.unavailable'
    default: return 'otp.err.generic'
  }
}

/** True when retrying soon is pointless (rate limited / quota). */
export const isOtpBlocked = (e: unknown): boolean => {
  const k = otpErrorKey(e)
  return k === 'otp.err.too_many' || k === 'otp.err.quota'
}

/** Per-phone resend cooldown. `left(key)` is the seconds remaining for that phone key (0 = free to send). */
export function useResendTimer() {
  const [until, setUntil] = useState<{ key: string; at: number } | null>(null)
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!until) return
    const id = setInterval(() => setNow(Date.now()), 500)
    return () => clearInterval(id)
  }, [until])
  const start = useCallback((key: string, seconds: number) => { setNow(Date.now()); setUntil({ key, at: Date.now() + seconds * 1000 }) }, [])
  const left = (key: string) => (until && until.key === key ? Math.max(0, Math.ceil((until.at - now) / 1000)) : 0)
  return { start, left }
}
