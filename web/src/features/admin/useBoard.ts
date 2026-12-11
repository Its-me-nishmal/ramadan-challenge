import { useCallback, useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { authed } from '@/lib/authed-api'
import { useAuthedSSE } from '@/lib/authed-sse'
import { ADMIN_EVENTS, type PendingBoard, type StaffOrder } from '@/lib/authed-types'
import { useI18n } from '@/lib/i18n'
import { toast } from '@/ui'
import { applyCounts, nextAction, TAB_STATUSES, ZERO, type Action, type TabKey } from './model'

/** Live pending board for one campaign: counts, per-tab order lists, flash ids, optimistic actions with rollback. */
export function useBoard(campaignId: string | undefined, multiCampaign: boolean) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [flash, setFlash] = useState<ReadonlySet<string>>(new Set())
  const timers = useRef<ReturnType<typeof setTimeout>[]>([])
  const debounce = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => { timers.current.forEach(clearTimeout); clearTimeout(debounce.current) }, [])

  const pendingKey = ['adm-pending', campaignId] as const
  const pending = useQuery({ queryKey: pendingKey, queryFn: () => authed.admin.pending(campaignId!), enabled: !!campaignId, staleTime: 10_000 })

  const refetchAll = useCallback(() => {
    clearTimeout(debounce.current)
    debounce.current = setTimeout(() => {
      void qc.invalidateQueries({ queryKey: ['adm-pending', campaignId] })
      void qc.invalidateQueries({ queryKey: ['adm-orders', campaignId] })
    }, 400)
  }, [qc, campaignId])

  const mode = useAuthedSSE({
    path: campaignId ? '/admin/stream' : null,
    events: ADMIN_EVENTS,
    onOpen: refetchAll,
    poll: async () => { await Promise.all([qc.invalidateQueries({ queryKey: ['adm-pending', campaignId] }), qc.invalidateQueries({ queryKey: ['adm-orders', campaignId] })]) },
    onEvent: (type, d) => {
      if (type === 'pending_counts') {
        // the event carries no campaign id: with several campaigns we cannot attribute it, so refetch instead
        if (multiCampaign) refetchAll(); else qc.setQueryData<PendingBoard>(pendingKey, d as PendingBoard)
      } else if (type === 'order') {
        const o = (d?.order ?? d) as StaffOrder
        if (o?.id && (!o.campaign_id || o.campaign_id === campaignId)) {
          setFlash((s) => new Set(s).add(o.id))
          timers.current.push(setTimeout(() => setFlash((s) => { const n = new Set(s); n.delete(o.id); return n }), 1400))
          refetchAll()
        }
      } else if (type === 'alert') {
        toast({ title: String(d?.message ?? d?.kind ?? ''), tone: 'accent', icon: 'alert' })
      }
    },
  })

  const act = useMutation({
    mutationFn: ({ order, action }: { order: StaffOrder; action: Action }): Promise<unknown> =>
      action.to === 'verify' ? authed.admin.verifyCash(order.id) : authed.admin.transition(order.id, action.to),
    onMutate: async ({ order, action }) => {
      await qc.cancelQueries({ queryKey: ['adm-orders', campaignId] })
      await qc.cancelQueries({ queryKey: pendingKey })
      const lists = qc.getQueriesData<StaffOrder[]>({ queryKey: ['adm-orders', campaignId] })
      const counts = qc.getQueryData<PendingBoard>(pendingKey)
      qc.setQueriesData<StaffOrder[]>({ queryKey: ['adm-orders', campaignId] }, (l) => l?.filter((o) => o.id !== order.id))
      if (counts) qc.setQueryData(pendingKey, applyCounts(counts, order, action))
      return { lists, counts }
    },
    onError: (e, _v, ctx) => {
      ctx?.lists.forEach(([k, v]) => qc.setQueryData(k, v))
      if (ctx?.counts) qc.setQueryData(pendingKey, ctx.counts)
      toast({ title: t('st.act_failed'), description: e instanceof Error ? e.message : undefined, tone: 'danger', icon: 'alert' })
    },
    onSettled: () => refetchAll(),
  })

  return { counts: pending.data ?? ZERO, countsLoading: pending.isLoading, countsError: pending.error, mode, flash, act: (order: StaffOrder) => { const a = nextAction(order.status, order.delivery); if (a) act.mutate({ order, action: a }) }, acting: act.isPending, refetch: refetchAll }
}

export function useTabOrders(campaignId: string | undefined, tab: TabKey) {
  return useQuery({
    queryKey: ['adm-orders', campaignId, tab],
    enabled: !!campaignId,
    queryFn: async () => {
      const l = await authed.admin.orders(campaignId!, TAB_STATUSES[tab])
      return tab === 'payout_pending' ? l.filter((o) => !o.payout_id) : l
    },
    staleTime: 10_000,
  })
}
