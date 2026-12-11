import { useQuery } from '@tanstack/react-query'
import { Button, Icon } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { authed } from '@/lib/authed-api'
import { rupees } from '@/lib/format'
import { Empty, ErrorBox, ListSkeleton } from '@/features/auth/ui'
import type { StaffOrder } from '@/lib/authed-types'
import type { ProductNames } from './OrderParts'
import type { useBoard } from './useBoard'

const csvCell = (v: string | number) => {
  const s = String(v ?? '')
  return /[",\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
}

function PrintIcon() {
  return (
    <svg width={18} height={18} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.75} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
      <path d="M6 9V3h12v6M6 18H4a2 2 0 01-2-2v-5a2 2 0 012-2h16a2 2 0 012 2v5a2 2 0 01-2 2h-2M6 14h12v7H6v-7z" />
    </svg>
  )
}

/** Pickup-day list: everything to hand out (paid/packed/ready), grouped by pickup point. Printable (Print button / Ctrl+P). */
export function Pickup({ campaignId, title, board, products, delivery = false }: { campaignId: string; title: string; board: ReturnType<typeof useBoard>; products: ProductNames; delivery?: boolean }) {
  const { t, lang } = useI18n()
  const q = useQuery({ queryKey: ['adm-orders', campaignId, 'pickup'], queryFn: () => authed.admin.orders(campaignId, ['paid', 'cash_verified', 'packed', 'ready']), staleTime: 10_000 })
  const orders = q.data ?? []
  const groups = new Map<string, StaffOrder[]>()
  for (const o of orders) { const k = o.pickup_point || (o.delivery || delivery ? t('st.deliver') : t('st.no_pickup')); groups.set(k, [...(groups.get(k) ?? []), o]) }
  const total = orders.reduce((n, o) => n + o.qty, 0)

  const exportCsv = () => {
    const header = ['Pickup Point', 'Order ID', 'Buyer Name', 'Phone', 'Product', 'Qty', 'Amount (INR)', 'Status', 'Channel', 'Receipt No', 'Delivery Name', 'Delivery Address']
    const rows = orders.map((o) => [
      o.pickup_point || t('st.no_pickup'),
      o.id,
      o.buyer.name,
      o.buyer.phone,
      products[o.product_id] ?? o.product_id,
      o.qty,
      (o.amount_paise / 100).toFixed(2),
      o.status,
      o.channel,
      o.receipt_no ?? '',
      o.delivery_name ?? '',
      o.delivery_address ?? '',
    ].map(csvCell).join(','))
    const csv = '\uFEFF' + [header.map(csvCell).join(','), ...rows].join('\r\n')
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = `pickup-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 3000)
  }

  const csvLabel = lang === 'ml' ? 'CSV എക്സ്പോർട്ട്' : 'Export CSV'

  return (
    <div className="space-y-4">
      <div className="no-print flex items-center justify-between gap-2">
        <p className="text-sm text-muted"><span className="num text-2xl font-semibold text-fg">{total}</span> {t('common.packs')}</p>
        <div className="flex items-center gap-2">
          <Button variant="secondary" className="!min-h-11 !px-3 text-sm" disabled={orders.length === 0} onClick={exportCsv}>
            <Icon name="download" size={16} />{csvLabel}
          </Button>
          <Button variant="secondary" size="icon" className="!min-h-11 !min-w-11" onClick={() => window.print()} aria-label={t('st.print')} title={t('st.print')}>
            <PrintIcon />
          </Button>
        </div>
      </div>
      <div className="hidden print:block"><h1 className="text-xl font-bold">{title}</h1><p>{new Date().toLocaleDateString()} - {total} {t('common.packs')}</p></div>
      {q.isLoading ? <ListSkeleton /> : q.error ? <ErrorBox error={q.error} onRetry={() => void q.refetch()} /> : groups.size === 0 ? <Empty icon="package" text={t('st.pickup_empty')} /> : (
        [...groups.entries()].map(([point, os]) => (
          <section key={point} className="overflow-hidden rounded-md border border-border bg-surface print:break-inside-avoid">
            <h2 className="flex items-center gap-2 border-b border-border px-4 py-2.5 text-sm font-semibold"><Icon name="pin" size={16} className="text-muted" /><span className="truncate">{point}</span> <span className="num text-muted">{os.reduce((n, o) => n + o.qty, 0)}</span></h2>
            <table className="w-full text-left text-sm">
              <tbody className="divide-y divide-border">
                {os.map((o) => (
                  <tr key={o.id} className={board.flash.has(o.id) ? 'flash' : undefined}>
                    <td className="px-4 py-2.5"><div className="font-medium">{o.buyer.name}</div><div className="num text-xs text-muted">{o.buyer.phone}</div>{(o.delivery_name || o.delivery_address) && <div className="mt-0.5 max-w-[16rem] whitespace-pre-line text-xs text-muted">{[o.delivery_name, o.delivery_address].filter(Boolean).join('\n')}</div>}</td>
                    <td className="py-2.5">{products[o.product_id] ?? ''} ×{o.qty}<div className="text-xs text-muted">{t(`st.s_${o.status}` as 'st.s_paid')}</div></td>
                    <td className="num hidden text-right sm:table-cell">{rupees(o.amount_paise)}</td>
                    <td className="no-print py-1.5 pr-3 text-right">{o.status === 'ready' && <Button variant="secondary" className="!min-h-11 !px-3 text-sm" disabled={board.acting} onClick={() => board.act(o)}>{t(o.delivery ? 'st.act_deliver' : 'st.act_collect')}</Button>}</td>
                    <td className="hidden w-12 print:table-cell"><span className="inline-block size-5 border border-black" /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        ))
      )}
    </div>
  )
}
