import { useEffect, useMemo, useReducer, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api, rows } from './api'
import type { CampaignSnapshot, OrderStatus, OrderView, Sale } from './types'
import { CAMPAIGN_EVENTS, ORDER_EVENTS } from './types'
import { API_BASE } from './api'

export type SSEMode = 'connecting' | 'sse' | 'poll' | 'closed'

export interface SSEOptions {
  /** Absolute/relative URL. Pass null to stay disconnected. */
  url: string | null
  /** Event names to listen for (typed handlers receive parsed JSON). */
  events: readonly string[]
  onEvent: (type: string, data: any, lastEventId: string) => void
  /** Used when SSE fails 3x in a row: called every pollMs (default 5000) while SSE retries in the background. */
  poll?: () => Promise<void> | void
  pollMs?: number
  /** Authed streams: appended as ?access_token= because EventSource cannot set headers. */
  accessToken?: string | null
  onOpen?: () => void
}

/** EventSource wrapper: auto-reconnect w/ backoff, poll fallback. Returns a closer. */
export function connectSSE(opts: SSEOptions, setMode?: (m: SSEMode) => void): () => void {
  let es: EventSource | null = null
  let closed = false
  let failures = 0
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let pollTimer: ReturnType<typeof setInterval> | undefined
  const pollMs = opts.pollMs ?? 5000

  const stopPoll = () => { if (pollTimer) { clearInterval(pollTimer); pollTimer = undefined } }
  const startPoll = () => {
    if (pollTimer || !opts.poll) return
    setMode?.('poll')
    void opts.poll()
    pollTimer = setInterval(() => { if (!document.hidden) void opts.poll?.() }, pollMs)
  }
  const build = (): string => {
    if (!opts.accessToken) return opts.url!
    const u = opts.url!
    return u + (u.includes('?') ? '&' : '?') + 'access_token=' + encodeURIComponent(opts.accessToken)
  }
  const open = () => {
    if (closed || !opts.url) return
    setMode?.(pollTimer ? 'poll' : 'connecting')
    es = new EventSource(build())
    es.onopen = () => { failures = 0; stopPoll(); setMode?.('sse'); opts.onOpen?.() }
    for (const ev of opts.events) {
      es.addEventListener(ev, (e) => {
        const m = e as MessageEvent<string>
        try { opts.onEvent(ev, JSON.parse(m.data), m.lastEventId) } catch { /* ignore malformed */ }
      })
    }
    es.onerror = () => {
      failures++
      if (failures >= 3) startPoll()
      // Browser retries by itself while CONNECTING; if it gave up (CLOSED, e.g. HTTP error) we back off ourselves.
      if (es && es.readyState === EventSource.CLOSED) {
        es.close(); es = null
        const delay = Math.min(30000, 1000 * 2 ** Math.min(failures, 5)) + Math.random() * 500
        retryTimer = setTimeout(open, delay)
      }
    }
  }
  open()
  const onVis = () => { if (!document.hidden && failures >= 3) void opts.poll?.() }
  document.addEventListener('visibilitychange', onVis)
  return () => {
    closed = true
    document.removeEventListener('visibilitychange', onVis)
    es?.close(); es = null
    clearTimeout(retryTimer); stopPoll()
    setMode?.('closed')
  }
}

/** Generic hook. Handlers are kept in a ref so callers need no memoisation. */
export function useSSE(opts: SSEOptions): SSEMode {
  const [mode, setMode] = useState<SSEMode>('connecting')
  const ref = useRef(opts)
  ref.current = opts
  const key = `${opts.url ?? ''}|${opts.accessToken ?? ''}|${opts.events.join(',')}`
  useEffect(() => {
    if (!ref.current.url) { setMode('closed'); return }
    return connectSSE({
      ...ref.current,
      onEvent: (t, d, id) => ref.current.onEvent(t, d, id),
      poll: ref.current.poll ? () => ref.current.poll?.() : undefined,
    }, setMode)
  }, [key])
  return mode
}

/* ---------------- campaign stream ---------------- */
export interface CampaignLive {
  snapshot: CampaignSnapshot | null
  mode: SSEMode
  lastSale: (Sale & { key: number }) | null
  recent: Sale[]
  /** latest milestone (percent) not yet acknowledged; call ackMilestone to clear */
  milestone: number | null
  ackMilestone: () => void
  error: unknown
  isLoading: boolean
}

type CState = { snap: CampaignSnapshot | null; lastSale: (Sale & { key: number }) | null; recent: Sale[]; milestone: number | null; n: number }
type CAct = { t: 'snap'; s: CampaignSnapshot } | { t: 'evt'; type: string; data: any } | { t: 'ack' }

function reduce(st: CState, a: CAct): CState {
  if (a.t === 'ack') return { ...st, milestone: null }
  if (a.t === 'snap') return { ...st, snap: a.s, recent: a.s.recent.slice(0, 20) }
  const snap = st.snap
  if (!snap) return st
  const d = a.data
  switch (a.type) {
    case 'snapshot': {
      const s = d as Partial<CampaignSnapshot>
      const lb = (k: 'leaderboard' | 'leaderboard_today' | 'top_buyers' | 'top_buyers_today') => (s[k] === undefined ? snap[k] : rows(s[k]))
      return { ...st, snap: { ...snap, ...s, campaign: s.campaign ? { ...s.campaign, board: s.campaign.board ?? snap.campaign.board } : snap.campaign, recent: s.recent ?? snap.recent, leaderboard: lb('leaderboard'), leaderboard_today: lb('leaderboard_today'), top_buyers: lb('top_buyers'), top_buyers_today: lb('top_buyers_today') }, recent: (s.recent ?? st.recent).slice(0, 20) }
    }
    case 'total': return { ...st, snap: { ...snap, total_paise: d.total_paise, packs_sold: d.packs_sold } }
    case 'sale': return { ...st, lastSale: { ...(d as Sale), key: st.n + 1 }, n: st.n + 1, recent: [d as Sale, ...st.recent].slice(0, 20) }
    case 'stock': return { ...st, snap: { ...snap, products: snap.products.map((p) => (p.id === d.product_id ? { ...p, stock_left: d.stock_left } : p)) } }
    case 'leaderboard': return { ...st, snap: { ...snap, leaderboard: rows(d?.rows), leaderboard_today: rows(d?.today_rows), top_buyers: rows(d?.buyers), top_buyers_today: rows(d?.buyers_today) } }
    case 'milestone': return d.kind === 'percent' ? { ...st, milestone: d.value } : st
    default: return st
  }
}

export function useCampaignStream(slug: string): CampaignLive {
  const q = useQuery({ queryKey: ['campaign', slug], queryFn: () => api.campaign(slug), staleTime: 30_000, retry: 1 })
  const [st, dispatch] = useReducer(reduce, { snap: null, lastSale: null, recent: [], milestone: null, n: 0 })
  useEffect(() => { if (q.data) dispatch({ t: 'snap', s: q.data }) }, [q.data])
  const mode = useSSE({
    url: q.data ? `${API_BASE}/v1/campaigns/${encodeURIComponent(slug)}/stream` : null,
    events: CAMPAIGN_EVENTS,
    onEvent: (type, data) => dispatch({ t: 'evt', type, data }),
    poll: async () => { const s = await api.campaign(slug); dispatch({ t: 'snap', s }) },
  })
  return useMemo(() => ({
    snapshot: st.snap, mode, lastSale: st.lastSale, recent: st.recent, milestone: st.milestone,
    ackMilestone: () => dispatch({ t: 'ack' }), error: q.error, isLoading: q.isLoading && !st.snap,
  }), [st, mode, q.error, q.isLoading])
}

/* ---------------- order stream ---------------- */
const TERMINAL: OrderStatus[] = ['collected', 'delivered', 'refunded', 'cancelled', 'payment_failed']
export const isTerminal = (s: OrderStatus) => TERMINAL.includes(s)

export function useOrderStream(id: string, token: string | undefined) {
  const [order, setOrder] = useState<OrderView | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [done, setDone] = useState(false)
  const fetchOnce = useRef(async () => {})
  fetchOnce.current = async () => {
    if (!token) return
    try { const o = await api.order(id, token); setOrder((prev) => ({ ...prev, ...o })); setError(null); if (isTerminal(o.status)) setDone(true) }
    catch (e) { setError(e) }
  }
  useEffect(() => { void fetchOnce.current() }, [id, token])
  const mode = useSSE({
    url: token && !done ? `${API_BASE}/v1/orders/${encodeURIComponent(id)}/stream?t=${encodeURIComponent(token)}` : null,
    events: ORDER_EVENTS,
    onOpen: () => void fetchOnce.current(), // close the gap between initial GET and stream attach
    onEvent: (type, data) => {
      if (type === 'status') {
        setOrder((o) => (o ? { ...o, status: data.status } : o))
        if (isTerminal(data.status)) setDone(true)
        else if (!order) void fetchOnce.current()
      } else if (type === 'receipt') setOrder((o) => (o ? { ...o, receipt_no: data.number, receipt_url: data.url } : o))
      else if (type === 'snapshot') { setOrder((o) => (o ? { ...o, ...data } : o)); void fetchOnce.current() }
    },
    poll: () => fetchOnce.current(),
  })
  return { order, error, mode: done ? ('closed' as SSEMode) : mode, refetch: () => fetchOnce.current() }
}
