import type { LeaderPage, BoardFlags, CampaignSnapshot, LeaderRow, CreateOrderBody, CreateOrderResult, OrderView, RefInfo } from './types'

export const API_BASE: string = (import.meta.env.VITE_API_BASE as string | undefined) ?? ''

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) { super(message) }
}

async function request<T>(path: string, init: RequestInit & { token?: string; idem?: string } = {}): Promise<T> {
  const { token, idem, headers, ...rest } = init
  const h = new Headers(headers)
  h.set('Accept', 'application/json')
  if (rest.body) h.set('Content-Type', 'application/json')
  if (token) h.set('Authorization', `Bearer ${token}`)
  if (idem) h.set('Idempotency-Key', idem)
  let res: Response
  try { res = await fetch(`${API_BASE}/v1${path}`, { ...rest, headers: h }) }
  catch { throw new ApiError(0, 'network', 'network error') }
  if (!res.ok) {
    let code = 'http_' + res.status, message = res.statusText
    try { const j = await res.json(); code = j?.error?.code ?? code; message = j?.error?.message ?? message } catch { /* non-json */ }
    throw new ApiError(res.status, code, message)
  }
  return (res.status === 204 ? undefined : await res.json()) as T
}

/** Defensive: anything that is not an array of rows becomes []. */
export function rows(x: unknown): LeaderRow[] {
  if (!Array.isArray(x)) return []
  return x.filter((r): r is LeaderRow => !!r && typeof r.name === 'string').map((r, i) => ({ rank: Number(r.rank) || i + 1, name: r.name, packs: Number(r.packs) || 0 }))
}
export function boardFlags(x: unknown): BoardFlags {
  const b = (x ?? {}) as Partial<BoardFlags>
  return { enabled: b.enabled !== false, show_volunteers: b.show_volunteers !== false, show_buyers: b.show_buyers !== false }
}

/** Accepts both flat and `totals`-nested snapshot shapes. */
function normalizeSnapshot(raw: any): CampaignSnapshot {
  const t = raw.totals ?? {}
  return {
    campaign: raw.campaign ? { ...raw.campaign, board: boardFlags(raw.campaign.board) } : raw.campaign,
    products: raw.products ?? [],
    total_paise: raw.total_paise ?? t.total_paise ?? 0,
    packs_sold: raw.packs_sold ?? t.packs_sold ?? 0,
    goal_qty: raw.goal_qty ?? t.goal_qty ?? raw.campaign?.goal_qty ?? 0,
    leaderboard: rows(raw.leaderboard),
    leaderboard_today: rows(raw.leaderboard_today),
    top_buyers: rows(raw.top_buyers),
    top_buyers_today: rows(raw.top_buyers_today),
    recent: raw.recent ?? raw.recent_sales ?? [],
  }
}

export const api = {
  campaign: async (slug: string) => normalizeSnapshot(await request<unknown>(`/campaigns/${encodeURIComponent(slug)}`)),
  createOrder: (body: CreateOrderBody, idempotencyKey: string) =>
    request<CreateOrderResult>('/orders', { method: 'POST', body: JSON.stringify(body), idem: idempotencyKey }),
  order: (id: string, trackToken: string) =>
    request<OrderView>(`/orders/${encodeURIComponent(id)}?t=${encodeURIComponent(trackToken)}`),
  /** Not in CONTRACT v1: resolves a volunteer ref to its campaign slug. Callers must tolerate failure. */
  ref: (ref: string) => request<RefInfo>(`/refs/${encodeURIComponent(ref)}`),
  leaderboard: (slug: string, p: { kind: 'vol' | 'buy'; period: 'today' | 'all'; q?: string; page: number; limit?: number }) => {
    const qs = new URLSearchParams({ kind: p.kind, period: p.period, page: String(p.page), limit: String(p.limit ?? 20) })
    if (p.q) qs.set('q', p.q)
    return request<LeaderPage>(`/campaigns/${encodeURIComponent(slug)}/leaderboard?${qs}`)
  },
  ogImageUrl: (ref: string) => `${API_BASE}/v1/og/v/${encodeURIComponent(ref)}.png`,
}

/** Generic authed JSON helper that Agent D can reuse for volunteer/admin/super endpoints. */
export const apiRequest = request

/** Submit PayU params as a top-level form POST to action_url. */
export function submitPayuForm(p: CreateOrderResult['payu']): void {
  const form = document.createElement('form')
  form.method = 'POST'
  form.action = p.action_url
  form.style.display = 'none'
  for (const [k, v] of Object.entries(p.fields)) {
    const i = document.createElement('input')
    i.type = 'hidden'; i.name = k; i.value = v
    form.appendChild(i)
  }
  document.body.appendChild(form)
  form.submit()
}
