/** PayU Bolt: in-page checkout overlay (no full redirect), so a PWA keeps its own page and state.
 *  Loaded only when checkout pays. Falls back to the hosted-page redirect when Bolt is unavailable. */
import type { CreateOrderResult } from './types'

type BoltResult = { response?: Record<string, unknown> & { txnStatus?: string; status?: string } }
interface BoltSDK { launch: (data: Record<string, string>, h: { responseHandler: (r: BoltResult) => void; catchException: (e: unknown) => void }) => void }
declare global { interface Window { bolt?: BoltSDK } }

export type BoltOutcome = 'success' | 'failed' | 'cancel'

/** Bolt only exists for real PayU hosts; the dev simulator page keeps the redirect. */
export const boltSupported = (p: CreateOrderResult['payu']) => /payu\.in/.test(p.action_url)

const scriptUrl = (p: CreateOrderResult['payu']) => (/test\.payu\.in/.test(p.action_url) ? 'https://jssdk-uat.payu.in/bolt/bolt.min.js' : 'https://jssdk.payu.in/bolt/bolt.min.js')

let loading: Promise<BoltSDK> | null = null
function loadBolt(url: string): Promise<BoltSDK> {
  if (window.bolt) return Promise.resolve(window.bolt)
  loading ??= new Promise<BoltSDK>((res, rej) => {
    const s = document.createElement('script')
    s.src = url; s.async = true
    s.onload = () => (window.bolt ? res(window.bolt) : rej(new Error('bolt_missing')))
    s.onerror = () => { loading = null; rej(new Error('bolt_load')) }
    document.head.appendChild(s)
  })
  return loading
}

/** Opens the overlay. Resolves with the outcome once the buyer finishes or closes it; rejects if Bolt cannot start (caller redirects). */
export async function payWithBolt(p: CreateOrderResult['payu']): Promise<BoltOutcome> {
  const bolt = await Promise.race([loadBolt(scriptUrl(p)), new Promise<never>((_, rej) => setTimeout(() => rej(new Error('bolt_timeout')), 8000))])
  return new Promise<BoltOutcome>((res, rej) => {
    bolt.launch({ ...p.fields }, {
      responseHandler: (r) => {
        forwardToWebhook(r.response)
        const st = String(r.response?.txnStatus ?? r.response?.status ?? '').toUpperCase()
        res(st === 'SUCCESS' ? 'success' : st === 'CANCEL' || st === 'USER_CANCELLED' ? 'cancel' : 'failed')
      },
      catchException: (e) => rej(e instanceof Error ? e : new Error('bolt_error')),
    })
  })
}

/** The overlay hands the browser PayU's signed response (same fields + hash as the server webhook). Relay it to the backend webhook,
 *  which re-verifies the hash, so the order settles immediately even when PayU cannot reach the server (local dev, firewall).
 *  Idempotent and tamper-proof: a forged body fails the hash check. Fire and forget. */
function forwardToWebhook(resp?: Record<string, unknown>) {
  if (!resp || typeof resp.hash !== 'string' || typeof resp.txnid !== 'string') return
  const body = new URLSearchParams()
  for (const [k, v] of Object.entries(resp)) if (typeof v === 'string' || typeof v === 'number') body.set(k, String(v))
  void fetch('/v1/webhooks/payu', { method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body, keepalive: true }).catch(() => undefined)
}
