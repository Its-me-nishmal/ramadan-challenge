/** Local store of buyer track tokens, so an order link without `?t=` still opens. */
const KEY = 'rc.orders'
const LAST = 'rc.lastOrder'
const CAP = 20

export interface OrderTokenEntry { t: string; at: number; slug?: string }
type Store = Record<string, OrderTokenEntry>

export function readOrders(storage: Pick<Storage, 'getItem'> = localStorage): Store {
  try {
    const raw = storage.getItem(KEY)
    if (!raw) return {}
    const j: unknown = JSON.parse(raw)
    if (!j || typeof j !== 'object' || Array.isArray(j)) return {}
    const out: Store = {}
    for (const [id, v] of Object.entries(j as Record<string, unknown>)) {
      const e = v as Partial<OrderTokenEntry> | null
      if (e && typeof e.t === 'string' && e.t) out[id] = { t: e.t, at: typeof e.at === 'number' ? e.at : 0, slug: typeof e.slug === 'string' ? e.slug : undefined }
    }
    return out
  } catch { return {} }
}

export function saveOrderToken(id: string, t: string, slug?: string, storage: Pick<Storage, 'getItem' | 'setItem'> = localStorage, now = Date.now()): void {
  try {
    const all = readOrders(storage)
    all[id] = { t, at: now, slug }
    const keep = Object.entries(all).sort((a, b) => b[1].at - a[1].at).slice(0, CAP)
    storage.setItem(KEY, JSON.stringify(Object.fromEntries(keep)))
  } catch { /* storage full or blocked */ }
  try { storage.setItem(LAST, JSON.stringify({ id, t, slug })) } catch { /* ignore */ }
}

export function tokenFor(id: string, storage: Pick<Storage, 'getItem'> = localStorage): string | undefined {
  return readOrders(storage)[id]?.t
}

/** Newest saved order, or null. */
export function latestOrder(storage: Pick<Storage, 'getItem'> = localStorage): { id: string; t: string; slug?: string } | null {
  const e = Object.entries(readOrders(storage)).sort((a, b) => b[1].at - a[1].at)[0]
  return e ? { id: e[0], t: e[1].t, slug: e[1].slug } : null
}

/** Recent saved orders sorted newest-first (up to CAP = 20). */
export function listOrders(storage: Pick<Storage, 'getItem'> = localStorage): { id: string; t: string; at: number; slug?: string }[] {
  return Object.entries(readOrders(storage))
    .map(([id, e]) => ({ id, ...e }))
    .sort((a, b) => b.at - a.at)
    .slice(0, CAP)
}

/** Campaign slug of the last order, from the new map or legacy rc.lastOrder. */
export function lastCampaignSlug(storage: Pick<Storage, 'getItem'> = localStorage): string | undefined {
  try {
    const s = (JSON.parse(storage.getItem(LAST) ?? 'null') as { slug?: unknown } | null)?.slug
    if (typeof s === 'string' && s) return s
  } catch { /* ignore */ }
  return latestOrder(storage)?.slug
}
