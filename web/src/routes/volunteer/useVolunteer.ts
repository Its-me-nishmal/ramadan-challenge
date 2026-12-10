import { useCallback, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { authed } from '@/lib/authed-api'
import { useAuthedSSE } from '@/lib/authed-sse'
import { VOLUNTEER_EVENTS, type VolunteerMe } from '@/lib/authed-types'
import { rupees } from '@/lib/format'
import { useI18n } from '@/lib/i18n'
import { toast } from '@/ui'

const SLUG_KEY = 'rc.vol.slug'
export const defaultSlug = (): string => {
  try { const s = localStorage.getItem(SLUG_KEY); if (s) return s } catch { /* ignore */ }
  return (import.meta.env.VITE_DEFAULT_SLUG as string | undefined) ?? 'demo'
}
export const saveSlug = (s: string) => { try { localStorage.setItem(SLUG_KEY, s) } catch { /* ignore */ } }

/** Volunteer profile + live stream (my_sale, rank, cash_state). Rank changes expose `rankDir` for animation. */
export function useVolunteer() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [slugPick, setSlugState] = useState(defaultSlug)
  const [rankDir, setRankDir] = useState<0 | 1 | -1>(0)
  const query = useQuery({ queryKey: ['vol-me'], queryFn: authed.volunteer.me, retry: false, staleTime: 10_000 })
  // The volunteer's own campaign (from the server) always wins over the build/local default.
  const slug = query.data?.campaign_slug || slugPick
  const refetch = useCallback(() => void qc.invalidateQueries({ queryKey: ['vol-me'] }), [qc])
  const mode = useAuthedSSE({
    path: query.data ? '/volunteers/stream' : null,
    events: VOLUNTEER_EVENTS,
    onOpen: refetch,
    poll: async () => { await qc.invalidateQueries({ queryKey: ['vol-me'] }) },
    onEvent: (type, d) => {
      if (type === 'my_sale') {
        toast({ title: t('st.vol_toast_sale', { qty: d.qty, amount: rupees(d.amount_paise) }), tone: 'success', icon: 'package' })
        qc.setQueryData<VolunteerMe>(['vol-me'], (o) => (o ? { ...o, packs: o.packs + d.qty, orders: o.orders + 1, amount_paise: o.amount_paise + d.amount_paise } : o))
        refetch()
      } else if (type === 'rank') {
        const delta = Number(d.delta) || 0 // positive delta = moved up
        setRankDir(delta > 0 ? 1 : delta < 0 ? -1 : 0)
        qc.setQueryData<VolunteerMe>(['vol-me'], (o) => (o ? { ...o, rank: d.rank } : o))
        if (delta !== 0) toast({ title: t(delta > 0 ? 'st.vol_toast_rank_up' : 'st.vol_toast_rank_down', { rank: d.rank }), tone: delta > 0 ? 'accent' : 'neutral', icon: 'trophy' })
      } else if (type === 'cash_state') {
        toast({ title: t('st.vol_toast_cash', { state: String(d.state) }), tone: d.state === 'cash_verified' ? 'success' : 'neutral', icon: 'receipt' })
        refetch()
      }
    },
  })
  return { query, mode, slug, setSlug: (s: string) => { saveSlug(s); setSlugState(s) }, rankDir, refetch }
}
export type VolunteerCtx = ReturnType<typeof useVolunteer>
