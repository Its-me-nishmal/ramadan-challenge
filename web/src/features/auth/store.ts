import { useSyncExternalStore } from 'react'
import type { StaffRole } from '@/lib/authed-types'

export const DEV_AUTH = import.meta.env.VITE_DEV_AUTH === 'true'
export const FIREBASE_CONFIGURED = !!(import.meta.env.VITE_FIREBASE_API_KEY && import.meta.env.VITE_FIREBASE_PROJECT_ID)

export interface AuthState {
  status: 'loading' | 'out' | 'in'
  mode: 'firebase' | 'dev' | null
  token: string | null
  phone: string | null
  role: StaffRole | null
}

const DEV_KEY = 'rc.devauth'
const STAFF_KEY = 'rc.staff'
/** Set once someone signs in; lets public pages know whether to load auth (and show the dashboard chip) without pulling Firebase for every buyer. */
export const hasStaffFlag = (): boolean => { try { return localStorage.getItem(STAFF_KEY) === '1' } catch { return false } }
const markStaff = (on: boolean) => { try { on ? localStorage.setItem(STAFF_KEY, '1') : localStorage.removeItem(STAFF_KEY) } catch { /* ignore */ } }
let state: AuthState = { status: 'loading', mode: null, token: null, phone: null, role: null }
const subs = new Set<() => void>()
const set = (s: Partial<AuthState>) => { state = { ...state, ...s }; subs.forEach((f) => f()) }

export function normalizePhone10(raw: string): string {
  const digits = raw.replace(/\D/g, '')
  return digits.length >= 10 ? digits.slice(-10) : digits
}

let started = false
/** Idempotent. Dev phone (if saved) wins; otherwise lazily loads Firebase. */
export function initAuth(): void {
  if (started) return
  started = true
  if (DEV_AUTH) {
    try {
      const raw = localStorage.getItem(DEV_KEY)
      if (raw) {
        const parsed = JSON.parse(raw) as { phone?: string; role?: StaffRole | null }
        if (parsed?.phone) {
          set({ status: 'in', mode: 'dev', phone: normalizePhone10(parsed.phone), role: parsed.role ?? null })
          return
        }
      }
    } catch { /* ignore */ }
  }
  if (!FIREBASE_CONFIGURED) { set({ status: 'out' }); return }
  void import('./firebase').then(async (fb) => {
    await fb.watchFirebase(async (u) => {
      if (u) { markStaff(true); set({ status: 'in', mode: 'firebase', token: await u.getIdToken(), phone: u.phoneNumber }) }
      else if (state.mode !== 'dev') { markStaff(false); set({ status: 'out', mode: null, token: null, phone: null, role: null }) }
    })
  }).catch(() => set({ status: 'out' }))
}

export function signInDevPhone(phone: string, role?: StaffRole | null): void {
  const p = normalizePhone10(phone)
  const r = role ?? null
  try { localStorage.setItem(DEV_KEY, JSON.stringify({ phone: p, role: r })) } catch { /* ignore */ }
  markStaff(true)
  set({ status: 'in', mode: 'dev', phone: p, role: r, token: null })
}

export async function signOut(): Promise<void> {
  try { localStorage.removeItem(DEV_KEY) } catch { /* ignore */ }
  markStaff(false)
  if (state.mode === 'firebase') { const fb = await import('./firebase'); await fb.fbSignOut() }
  set({ status: 'out', mode: null, token: null, phone: null, role: null })
}

/** Credentials for one request. Firebase tokens auto-refresh near expiry; `force` skips the cache after a 401. */
export async function getAuthMaterial(force: boolean): Promise<{ token: string | null; headers?: Record<string, string> }> {
  if (state.mode === 'dev' && state.phone) {
    return { token: null, headers: { 'X-Dev-Phone': state.phone } }
  }
  if (state.mode === 'firebase') {
    const fb = await import('./firebase')
    const token = await fb.fbToken(force)
    if (token && token !== state.token) set({ token })
    return { token }
  }
  return { token: null }
}

const subscribe = (f: () => void) => { subs.add(f); return () => { subs.delete(f) } }
export function useAuth() {
  const s = useSyncExternalStore(subscribe, () => state)
  return { ...s, signOut, signInDevPhone }
}
