import { useEffect } from 'react'

/** Auto-read the SMS code where the browser allows it (Chrome/Android WebOTP). iOS/Safari fills via autocomplete="one-time-code". Silent no-op elsewhere. */
export function useWebOtp(active: boolean, onCode: (code: string) => void) {
  useEffect(() => {
    if (!active || typeof window === 'undefined' || !('OTPCredential' in window) || !navigator.credentials) return
    const ac = new AbortController()
    const opts = { otp: { transport: ['sms'] }, signal: ac.signal } as unknown as CredentialRequestOptions
    navigator.credentials.get(opts).then((c) => {
      const code = (c as unknown as { code?: string } | null)?.code?.replace(/\D/g, '').slice(0, 6)
      if (code && code.length === 6) onCode(code)
    }).catch(() => { /* denied, timed out or aborted */ })
    return () => ac.abort()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active])
}
