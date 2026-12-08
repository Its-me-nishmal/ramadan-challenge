/** Lazy Firebase wrapper. Only imported dynamically from the staff auth store, so the buyer bundle never pulls it. */
import type { Auth, ConfirmationResult, RecaptchaVerifier, User } from 'firebase/auth'

let authP: Promise<{ auth: Auth; mod: typeof import('firebase/auth') }> | null = null
export function loadFirebase() {
  authP ??= (async () => {
    const [{ initializeApp }, mod] = await Promise.all([import('firebase/app'), import('firebase/auth')])
    const app = initializeApp({
      apiKey: import.meta.env.VITE_FIREBASE_API_KEY, authDomain: import.meta.env.VITE_FIREBASE_AUTH_DOMAIN,
      projectId: import.meta.env.VITE_FIREBASE_PROJECT_ID, appId: import.meta.env.VITE_FIREBASE_APP_ID,
    })
    return { auth: mod.getAuth(app), mod }
  })()
  return authP
}

let verifier: RecaptchaVerifier | null = null
let confirmation: ConfirmationResult | null = null

/** E.164: 10 digit Indian numbers get +91. */
export function normalizePhone(raw: string): string {
  const d = raw.replace(/[^\d+]/g, '')
  if (d.startsWith('+')) return d
  if (d.length === 10) return `+91${d}`
  if (d.length === 12 && d.startsWith('91')) return `+${d}`
  return d
}

export async function sendOtp(phone: string, container: HTMLElement): Promise<void> {
  const { auth, mod } = await loadFirebase()
  verifier?.clear()
  verifier = new mod.RecaptchaVerifier(auth, container, { size: 'invisible' })
  try { confirmation = await mod.signInWithPhoneNumber(auth, normalizePhone(phone), verifier) }
  catch (e) { verifier.clear(); verifier = null; throw e }
}
export async function confirmOtp(code: string): Promise<User> {
  if (!confirmation) throw new Error('no_otp_pending')
  return (await confirmation.confirm(code)).user
}
export function resetOtp() { confirmation = null; verifier?.clear(); verifier = null }
export async function fbSignOut(): Promise<void> { const { auth, mod } = await loadFirebase(); await mod.signOut(auth) }
export async function fbToken(force: boolean): Promise<string | null> { const { auth } = await loadFirebase(); return (await auth.currentUser?.getIdToken(force)) ?? null }
export async function watchFirebase(cb: (u: User | null) => void): Promise<() => void> {
  const { auth, mod } = await loadFirebase()
  return mod.onIdTokenChanged(auth, cb)
}
