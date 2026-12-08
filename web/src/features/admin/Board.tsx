import { useMemo, useState } from 'react'
import { Input, LiveAnnounce, Select, Tabs, TabsList, TabsTrigger, cn } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { Empty, ErrorBox, ListSkeleton } from '@/features/auth/ui'
import type { StaffOrder } from '@/lib/authed-types'
import { TAB_ORDER, type TabKey } from './model'
import { OrderDrawer, OrderRow, type ProductNames } from './OrderParts'
import { useTabOrders, type useBoard } from './useBoard'

/** Tabs whose count means "someone must act" get a dot. */
const ACTION: ReadonlySet<TabKey> = new Set(['paid_not_packed', 'cash_to_verify', 'ready_not_collected'])

export function Board({ campaignId, board, products }: { campaignId: string; board: ReturnType<typeof useBoard>; products: ProductNames }) {
  const { t, lang } = useI18n()
  const [tab, setTab] = useState<TabKey>('paid_not_packed')
  const [open, setOpen] = useState<StaffOrder | null>(null)
  const [query, setQuery] = useState('')
  const [pickup, setPickup] = useState('')
  const list = useTabOrders(campaignId, tab)
  const packedList = useTabOrders(campaignId, 'packed')

  const count = (k: TabKey): number => {
    if (k === 'packed') return packedList.data?.length ?? 0
    if (k === tab && list.data) return list.data.length
    return board.counts[k]
  }

  const summary = useMemo(() => {
    if (board.countsLoading && !list.data) return ''
    return TAB_ORDER.map((k) => {
      const n = k === 'packed' ? packedList.data?.length ?? 0 : (k === tab && list.data ? list.data.length : board.counts[k])
      return `${t(`st.tab_${k}` as 'st.tab_paid_not_packed')} ${n}`
    }).join(', ')
  }, [board.counts, board.countsLoading, list.data, packedList.data, tab, t])

  const pickupPoints = useMemo(() => {
    const set = new Set<string>()
    for (const o of list.data ?? []) {
      if (o.pickup_point) set.add(o.pickup_point)
    }
    return [...set].sort()
  }, [list.data])

  const filtered = useMemo(() => {
    const orders = list.data ?? []
    const q = query.trim().toLowerCase().replace(/^#/, '')
    const activePickup = pickup && pickupPoints.includes(pickup) ? pickup : ''
    if (!q && !activePickup) return orders
    return orders.filter((o) => {
      if (activePickup && o.pickup_point !== activePickup) return false
      if (!q) return true
      const nameHit = o.buyer.name.toLowerCase().includes(q)
      const phoneDigits = o.buyer.phone.replace(/\D/g, '')
      const phoneHit = o.buyer.phone.toLowerCase().includes(q) || (q.length >= 2 && phoneDigits.endsWith(q))
      const idHit = o.id.toLowerCase().includes(q)
      return nameHit || phoneHit || idHit
    })
  }, [list.data, query, pickup, pickupPoints])

  const searchPlaceholder = lang === 'ml' ? 'പേര്, ഫോൺ (അവസാന 4), #ID തിരയുക' : 'Search name, phone (last 4), or #ID'
  const allPickupsLabel = lang === 'ml' ? 'എല്ലാ പിക്കപ്പ് പോയിന്റുകളും' : 'All pickup points'

  return (
    <div className="space-y-4">
      <LiveAnnounce text={summary} />
      <Tabs value={tab} onValueChange={(v) => setTab(v as TabKey)}>
        <TabsList className="!gap-2 !rounded-none !bg-transparent !px-1 !py-1 snap-x scroll-px-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden sm:grid sm:grid-cols-6 sm:overflow-visible sm:!px-0" aria-label={t('st.board')}>
          {TAB_ORDER.map((k) => {
            const ready = k === 'packed' ? !packedList.isLoading : (!board.countsLoading || (k === tab && !!list.data))
            const n = ready ? count(k) : null
            return (
              <TabsTrigger key={k} value={k} className={cn('relative flex !min-h-24 min-w-[7.25rem] w-auto shrink-0 snap-start !flex-none flex-col items-start justify-between !rounded-md border border-border bg-surface !px-3.5 !py-3 text-left transition-colors sm:min-w-0 sm:w-auto',
                'hover:bg-surface-2 data-[state=active]:!border-primary data-[state=active]:!bg-primary-soft data-[state=active]:!shadow-none')}>
                <span className="num text-4xl font-semibold leading-none text-fg">{n ?? '-'}</span>
                <span className="text-xs font-medium">{t(`st.tab_${k}` as 'st.tab_paid_not_packed')}</span>
                {ACTION.has(k) && !!n && <span aria-hidden="true" className="absolute right-3 top-3 size-2 rounded-full bg-primary" />}
              </TabsTrigger>
            )
          })}
        </TabsList>
      </Tabs>
      {(list.data?.length ?? 0) > 0 && (
        <div className="flex flex-col gap-2 sm:flex-row">
          <Input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={searchPlaceholder}
            aria-label={searchPlaceholder}
            className="flex-1"
          />
          {pickupPoints.length > 0 && (
            <Select
              value={pickup && pickupPoints.includes(pickup) ? pickup : ''}
              onChange={(e) => setPickup(e.target.value)}
              aria-label={t('st.pickup')}
              className="sm:w-52"
            >
              <option value="">{allPickupsLabel}</option>
              {pickupPoints.map((pt) => <option key={pt} value={pt}>{pt}</option>)}
            </Select>
          )}
        </div>
      )}
      <section aria-label={t(`st.tab_${tab}` as 'st.tab_paid_not_packed')} aria-busy={list.isFetching}>
        {list.isLoading ? <ListSkeleton /> : list.error ? <ErrorBox error={list.error} onRetry={() => void list.refetch()} /> :
          filtered.length === 0 ? <Empty icon="check" text={t('st.empty_tab')} /> : (
            <ul className="divide-y divide-border overflow-hidden rounded-md border border-border bg-surface">
              {filtered.map((o) => <OrderRow key={o.id} o={o} products={products} flash={board.flash.has(o.id)} busy={board.acting} onOpen={() => setOpen(o)} onAct={board.act} />)}
            </ul>
          )}
      </section>
      <OrderDrawer o={open} products={products} onClose={() => setOpen(null)} onAct={board.act} />
    </div>
  )
}
