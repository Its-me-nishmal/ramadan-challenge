import { Badge, Button, Icon, Sheet, cn } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { rupees } from '@/lib/format'
import { Glyph } from '@/features/auth/icons'
import { Menu } from '@/features/auth/Menu'
import type { StaffOrder } from '@/lib/authed-types'
import type { OrderStatus } from '@/lib/types'
import { nextAction } from './model'

export type ProductNames = Record<string, string>

const STATUS_TONE: Partial<Record<OrderStatus, 'neutral' | 'warn' | 'success' | 'danger' | 'primary' | 'accent'>> = {
  payment_initiated: 'warn', paid: 'primary', cash_recorded: 'warn', cash_verified: 'primary', packed: 'primary', ready: 'success',
  collected: 'success', delivered: 'success', payment_failed: 'danger', cancelled: 'neutral', refund_pending: 'warn', refunded: 'neutral', disputed: 'danger',
}
export function StatusBadge({ s }: { s: OrderStatus }) {
  const { t } = useI18n()
  return <Badge tone={STATUS_TONE[s] ?? 'neutral'}>{t(`st.s_${s}` as 'st.s_paid')}</Badge>
}

const shortId = (id: string) => id.slice(0, 6).toUpperCase()
const firstName = (n: string) => n.trim().split(/\s+/)[0] ?? n
/** 12s -> now, 5m, 3h, 2d (language neutral). */
function ago(iso: string, now: string): string {
  const s = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000))
  if (s < 45) return now
  const m = Math.round(s / 60)
  if (m < 60) return `${m}m`
  const h = Math.round(m / 60)
  return h < 48 ? `${h}h` : `${Math.round(h / 24)}d`
}

export function OrderRow({ o, products, flash, onOpen, onAct, busy }: { o: StaffOrder; products: ProductNames; flash: boolean; onOpen: () => void; onAct: (o: StaffOrder) => void; busy?: boolean }) {
  const { t } = useI18n()
  const a = nextAction(o.status, o.delivery)
  const prod = `${o.qty}× ${products[o.product_id] ?? ''}`.trim()
  const when = ago(o.updated_at || o.created_at, t('st.now'))
  return (
    <li className={cn('flex items-center gap-1 py-1.5 pl-1 pr-2', flash && 'flash')}>
      <button type="button" onClick={onOpen} className="min-h-12 min-w-0 flex-1 rounded-sm px-3 text-left hover:bg-surface-2" aria-label={t('st.open_order', { name: o.buyer.name })}>
        <span className="block truncate text-sm font-medium sm:hidden">{firstName(o.buyer.name)} <span className="font-normal text-muted">{prod}</span></span>
        <span className="num block text-xs text-muted sm:hidden">#{shortId(o.id)} · {when}</span>
        <span className="hidden items-center gap-4 text-sm sm:grid sm:grid-cols-[5rem_9rem_minmax(0,1fr)_3.5rem]">
          <span className="num text-xs text-muted">#{shortId(o.id)}</span>
          <span className="truncate font-medium">{firstName(o.buyer.name)}</span>
          <span className="truncate">{prod}</span>
          <span className="num text-right text-xs text-muted">{when}</span>
        </span>
      </button>
      {a && <Button onClick={() => onAct(o)} disabled={busy} className="!min-h-11 shrink-0 !px-4 text-sm">{t(a.labelKey)}</Button>}
      <Menu label={t('st.more')} trigger={<Glyph name="dots" />} items={[
        { key: 'open', label: <><Icon name="receipt" size={16} />{t('st.order_detail')}</>, onSelect: onOpen },
        ...(o.buyer.phone ? [{ key: 'call', label: <><Glyph name="phone" size={16} />{t('st.call_buyer')}</>, href: `tel:${o.buyer.phone}` }] : []),
      ]} />
    </li>
  )
}

export function OrderDrawer({ o, products, onClose, onAct }: { o: StaffOrder | null; products: ProductNames; onClose: () => void; onAct: (o: StaffOrder) => void }) {
  const { t } = useI18n()
  const a = o ? nextAction(o.status, o.delivery) : null
  const rows: [string, React.ReactNode][] = o ? ([
    [t('st.name'), o.buyer.name],
    [t('st.phone'), o.buyer.phone ? <a key="p" className="font-medium text-primary underline" href={`tel:${o.buyer.phone}`}>{o.buyer.phone}</a> : '-'],
    [t('st.product'), `${o.qty}× ${products[o.product_id] ?? o.product_id}`],
    [t('st.amount'), `${rupees(o.amount_paise)} · ${t(o.channel === 'cash' ? 'st.ch_cash' : 'st.ch_online')}`],
    ...(o.pickup_point ? [[t('st.pickup'), o.pickup_point]] as [string, string][] : []),
    ...(o.delivery ? [[t('st.deliver'), [o.delivery_name, o.delivery_address].filter(Boolean).join(' · ') || t('st.deliver_none')]] as [string, string][] : []),
    ...(o.receipt_no ? [[t('st.receipt'), o.receipt_no]] as [string, string][] : []),
    [t('st.created'), new Date(o.created_at).toLocaleString()],
    ['ID', <span key="i" className="text-xs text-muted">{o.id}</span>],
  ] as [string, React.ReactNode][]) : []
  return (
    <Sheet open={!!o} onOpenChange={(v) => { if (!v) onClose() }} title={o ? `#${shortId(o.id)}` : ''} closeLabel={t('common.close')}
      footer={o && a ? <Button size="lg" className="mb-2 w-full" onClick={() => { onAct(o); onClose() }}>{t(a.labelKey)}</Button> : undefined}>
      {o && (
        <div className="space-y-2 pb-4">
          <StatusBadge s={o.status} />
          <dl className="divide-y divide-border">
            {rows.map(([k, v]) => <div key={k} className="flex justify-between gap-4 py-2.5 text-sm"><dt className="text-muted">{k}</dt><dd className="num break-all text-right">{v}</dd></div>)}
          </dl>
        </div>
      )}
    </Sheet>
  )
}
