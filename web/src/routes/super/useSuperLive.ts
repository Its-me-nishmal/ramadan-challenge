import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { authed } from '@/lib/authed-api'
import { useAuthedSSE } from '@/lib/authed-sse'
import { SUPER_EVENTS, type GstMeter } from '@/lib/authed-types'
import { useI18n } from '@/lib/i18n'
import { toast } from '@/ui'

/** GST meter + per-campaign totals, live over /v1/super/stream. */
export function useSuperLive() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [totals, setTotals] = useState<Record<string, number>>({})
  const q = useQuery({ queryKey: ['super-gst'], queryFn: authed.super.gst, retry: false })
  const mode = useAuthedSSE({
    path: '/super/stream',
    events: SUPER_EVENTS,
    onOpen: () => void qc.invalidateQueries({ queryKey: ['super-gst'] }),
    poll: async () => { await qc.invalidateQueries({ queryKey: ['super-gst'] }) },
    onEvent: (type, d) => {
      if (type === 'gst_meter') {
        const prev = qc.getQueryData<GstMeter>(['super-gst'])
        qc.setQueryData(['super-gst'], d as GstMeter)
        if (prev && prev.level !== d.level && d.level !== 'ok') toast({ title: t('st.gst_level_changed', { pct: Math.round(d.pct) }), tone: 'danger', icon: 'alert', duration: 10000 })
      } else if (type === 'campaign_totals') setTotals((o) => ({ ...o, [d.campaign_id]: d.total_paise }))
    },
  })
  return { mode, gst: q.data, loading: q.isLoading, error: q.error, refetch: () => void q.refetch(), totals }
}
