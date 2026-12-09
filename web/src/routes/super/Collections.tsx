import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Badge, Button, Field, Icon, Input, Select, toast } from '@/ui'
import { Empty, ErrorBox, ListSkeleton, fp } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'
import { rupees } from '@/lib/format'
import type { CollectionsQuery, CollectionTotals } from '@/lib/authed-types'

/** Money received per mahal / campaign with the transaction list and a CSV export. */
const METHODS: Array<[string, string, string]> = [
  ['upi', 'UPI (all)', 'UPI (എല്ലാം)'], ['upi_qr', 'UPI · QR', 'UPI · QR'], ['upi_intent', 'UPI · App', 'UPI · ആപ്പ്'],
  ['upi_collect', 'UPI · Collect', 'UPI · Collect'], ['card', 'Card', 'കാർഡ്'], ['netbanking', 'Net banking', 'നെറ്റ് ബാങ്കിങ്'],
  ['wallet', 'Wallet', 'വാലറ്റ്'], ['cash', 'Cash', 'ക്യാഷ്'],
]
export const methodLabel = (m: string, ml: boolean) => METHODS.find(([k]) => k === m)?.[ml ? 2 : 1] ?? (m === 'unknown' || !m ? '-' : m)

export function Collections({ scope = 'super' }: { scope?: 'super' | 'admin' }) {
  const { lang } = useI18n()
  const ml = lang === 'ml'
  const [f, setF] = useState<CollectionsQuery>({})
  const [busy, setBusy] = useState(false)
  const api = scope === 'admin' ? authed.admin : authed.super
  const mahals = useQuery({ queryKey: ['super-mahals'], queryFn: authed.super.mahals, enabled: scope === 'super' })
  const camps = useQuery({ queryKey: [scope + '-campaigns'], queryFn: api.campaigns })
  const q = useQuery({ queryKey: [scope + '-collections', f], queryFn: () => api.collections(f) })
  const campOptions = useMemo(() => (camps.data ?? []).filter((c) => !f.mahal_id || c.mahal_id === f.mahal_id), [camps.data, f.mahal_id])
  const set = (k: keyof CollectionsQuery) => (e: { target: { value: string } }) =>
    setF((o) => {
      const n = { ...o, [k]: e.target.value || undefined }
      if (k === 'mahal_id') delete n.campaign_id
      return n
    })
  const csv = async () => {
    setBusy(true)
    try { await api.downloadCollections(f) }
    catch (e) { toast({ title: e instanceof Error ? e.message : 'Error', tone: 'danger', icon: 'alert' }) }
    finally { setBusy(false) }
  }

  const d = q.data
  const cards: Array<[string, number]> = d ? [
    [ml ? 'ആകെ പിരിവ്' : 'Gross collected', d.totals.gross_paise],
    [ml ? 'ഓൺലൈൻ' : 'Online', d.totals.online_paise],
    [ml ? 'ക്യാഷ്' : 'Cash', d.totals.cash_paise],
    [ml ? 'ഫീസ്' : 'Platform fee', d.totals.fee_paise],
    [ml ? 'നൽകാനുള്ളത്' : 'Payable now', d.totals.payable_paise],
    [ml ? 'നൽകിയത്' : 'Paid out', d.totals.paid_out_paise],
  ] : []

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        {scope === 'super' && (
          <Field label={ml ? 'മഹല്ല്' : 'Mahal'}>{(p) => (
            <Select {...fp(p)} value={f.mahal_id ?? ''} onChange={set('mahal_id')}>
              <option value="">{ml ? 'എല്ലാം' : 'All'}</option>
              {(mahals.data ?? []).map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
            </Select>)}</Field>
        )}
        <Field label={ml ? 'ക്യാമ്പയിൻ' : 'Campaign'}>{(p) => (
          <Select {...fp(p)} value={f.campaign_id ?? ''} onChange={set('campaign_id')}>
            <option value="">{ml ? 'എല്ലാം' : 'All'}</option>
            {campOptions.map((c) => <option key={c.id} value={c.id}>{c.slug}</option>)}
          </Select>)}</Field>
        <Field label={ml ? 'ചാനൽ' : 'Channel'}>{(p) => (
          <Select {...fp(p)} value={f.channel ?? ''} onChange={set('channel')}>
            <option value="">{ml ? 'എല്ലാം' : 'All'}</option>
            <option value="online">{ml ? 'ഓൺലൈൻ' : 'Online'}</option>
            <option value="cash">{ml ? 'ക്യാഷ്' : 'Cash'}</option>
          </Select>)}</Field>
        <Field label={ml ? 'പേയ്മെന്റ് രീതി' : 'Pay method'}>{(p) => (
          <Select {...fp(p)} value={f.method ?? ''} onChange={set('method')}>
            <option value="">{ml ? 'എല്ലാം' : 'All'}</option>
            {METHODS.map(([k, en, m]) => <option key={k} value={k}>{ml ? m : en}</option>)}
          </Select>)}</Field>
        <Field label={ml ? 'തീയതി മുതൽ' : 'From'}>{(p) => <Input {...fp(p)} type="date" value={f.from ?? ''} onChange={set('from')} />}</Field>
        <Field label={ml ? 'തീയതി വരെ' : 'To'}>{(p) => <Input {...fp(p)} type="date" value={f.to ?? ''} onChange={set('to')} />}</Field>
      </div>

      {q.isLoading ? <ListSkeleton /> : q.error ? <ErrorBox error={q.error} onRetry={() => void q.refetch()} /> : d && (
        <>
          <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            {cards.map(([k, v]) => (
              <div key={k} className="rounded-lg border border-border bg-surface p-3">
                <dt className="text-xs text-muted">{k}</dt>
                <dd className="num text-lg font-semibold">{rupees(v)}</dd>
              </div>
            ))}
          </dl>
          <div className="flex items-center justify-between gap-2">
            <p className="text-sm text-muted"><span className="num">{d.totals.orders}</span> {ml ? 'ഓർഡറുകൾ' : 'orders'} · <span className="num">{d.totals.qty}</span> {ml ? 'പായ്ക്ക്' : 'packs'}</p>
            <Button variant="secondary" className="min-h-11 !px-4 text-sm" loading={busy} disabled={d.rows.length === 0} onClick={() => void csv()}>
              <Icon name="download" size={16} />CSV
            </Button>
          </div>

          {d.rows.length === 0 ? <Empty icon="receipt" text={ml ? 'ഇടപാടുകൾ ഒന്നുമില്ല' : 'No transactions'} /> : (
            <>
              {d.by_mahal.length > 1 && (
                <div className="overflow-x-auto rounded-lg border border-border bg-surface">
                  <table className="w-full text-sm">
                    <thead className="text-left text-xs text-muted"><tr>
                      <th className="px-3 py-2 font-medium">{ml ? 'മഹല്ല്' : 'Mahal'}</th>
                      <th className="num px-3 py-2 text-right font-medium">{ml ? 'ഓർഡർ' : 'Orders'}</th>
                      <th className="px-3 py-2 text-right font-medium">{ml ? 'ആകെ' : 'Gross'}</th>
                      <th className="px-3 py-2 text-right font-medium">{ml ? 'നൽകാനുള്ളത്' : 'Payable'}</th>
                    </tr></thead>
                    <tbody className="divide-y divide-border">
                      {d.by_mahal.map((m: CollectionTotals & { mahal_id: string; mahal_name: string }) => (
                        <tr key={m.mahal_id}>
                          <td className="px-3 py-2 font-medium">{m.mahal_name}</td>
                          <td className="num px-3 py-2 text-right">{m.orders}</td>
                          <td className="num px-3 py-2 text-right">{rupees(m.gross_paise)}</td>
                          <td className="num px-3 py-2 text-right">{rupees(m.payable_paise)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              <div className="overflow-x-auto rounded-lg border border-border bg-surface">
                <table className="w-full text-sm">
                  <thead className="text-left text-xs text-muted"><tr>
                    <th className="px-3 py-2 font-medium">{ml ? 'സമയം' : 'Date'}</th>
                    <th className="px-3 py-2 font-medium">{ml ? 'മഹല്ല്' : 'Mahal'}</th>
                    <th className="px-3 py-2 font-medium">{ml ? 'വാങ്ങിയയാൾ' : 'Buyer'}</th>
                    <th className="px-3 py-2 font-medium">{ml ? 'രീതി' : 'Method'}</th>
                    <th className="px-3 py-2 font-medium">PayU / Bank ref</th>
                    <th className="px-3 py-2 text-right font-medium">{ml ? 'തുക' : 'Amount'}</th>
                  </tr></thead>
                  <tbody className="divide-y divide-border">
                    {d.rows.map((r) => (
                      <tr key={r.order_id}>
                        <td className="num whitespace-nowrap px-3 py-2">{new Date(r.at).toLocaleString()}</td>
                        <td className="px-3 py-2">{r.mahal_name}<span className="block text-xs text-muted">{r.campaign_slug}</span></td>
                        <td className="px-3 py-2">{r.buyer_name}{r.receipt_no && <span className="num block text-xs text-muted">{r.receipt_no}</span>}</td>
                        <td className="px-3 py-2"><Badge tone={r.channel === 'online' ? 'success' : 'neutral'}>{methodLabel(r.method, ml)}</Badge>{r.payer_vpa && <span className="num block text-xs text-muted">{r.payer_vpa}</span>}</td>
                        <td className="num px-3 py-2 text-xs">{r.payu_ref || '-'}<span className="block text-muted">{r.bank_ref ? `${ml ? 'ബാങ്ക്' : 'Bank'}: ${r.bank_ref}` : r.txnid ?? ''}</span></td>
                        <td className="num px-3 py-2 text-right font-medium">{rupees(r.amount_paise)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </>
      )}
    </div>
  )
}
