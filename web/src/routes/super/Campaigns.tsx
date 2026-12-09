import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Button, Field, Icon, Input, Select, Sheet, Switch, toast } from '@/ui'
import { Empty, ErrorBox, ListSkeleton, fp } from '@/features/auth/ui'
import { Glyph } from '@/features/auth/icons'
import { Menu } from '@/features/auth/Menu'
import { authed } from '@/lib/authed-api'
import { PREDEFINED_PRODUCTS, type PredefinedProduct } from '@/lib/catalog'
import { useI18n } from '@/lib/i18n'
import { rupees } from '@/lib/format'
import type { CampaignInput, CampaignStatus, ProductInput, StaffCampaign, StaffProduct } from '@/lib/authed-types'
import { paiseToRupeesStr, rupeesToPaise } from './money'

const STATUSES: CampaignStatus[] = ['draft', 'approved', 'live', 'closed']
const TONE = { draft: 'neutral', approved: 'primary', live: 'success', closed: 'warn' } as const
const toDate = (iso?: string) => (iso && new Date(iso).getFullYear() > 2000 ? iso.slice(0, 10) : '')
const fromDate = (d: string) => (d ? new Date(`${d}T00:00:00+05:30`).toISOString() : undefined)

export function Campaigns({ totals }: { totals: Record<string, number> }) {
  const { t, lang, pick } = useI18n()
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['super-campaigns'], queryFn: authed.super.campaigns })
  const pq = useQuery({ queryKey: ['super-pending-products'], queryFn: authed.super.pendingProducts })
  const [edit, setEdit] = useState<StaffCampaign | 'new' | null>(null)
  const [prod, setProd] = useState<StaffCampaign | null>(null)
  const approveProd = useMutation({
    mutationFn: ({ id, action }: { id: string; action: 'approve' | 'reject' }) => authed.super.approveProduct(id, action),
    onSuccess: () => {
      toast({ title: t('st.saved'), tone: 'success', icon: 'check' })
      void qc.invalidateQueries({ queryKey: ['super-pending-products'] })
      void qc.invalidateQueries({ queryKey: ['super-products'] })
      void qc.invalidateQueries({ queryKey: ['campaign'] })
    },
    onError: (e) => toast({ title: e instanceof Error ? e.message : t('common.error'), tone: 'danger', icon: 'alert' }),
  })
  const approve = useMutation({
    mutationFn: (mahalId: string) => authed.super.approveMahal(mahalId),
    onSuccess: (r) => { toast({ title: t('st.approved_n', { n: r.campaigns_approved.length }), tone: 'success', icon: 'check' }); void qc.invalidateQueries({ queryKey: ['super-campaigns'] }) },
    onError: (e) => toast({ title: e instanceof Error ? e.message : t('common.error'), tone: 'danger', icon: 'alert' }),
  })
  if (q.isLoading) return <ListSkeleton />
  if (q.error) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />
  const pendingProds = pq.data ?? []
  return (
    <div className="space-y-4">
      {pendingProds.length > 0 && (
        <div className="space-y-2 rounded-lg border border-warn/40 bg-warn-soft/30 p-3">
          <p className="text-xs font-semibold uppercase tracking-wide text-warn">
            {lang === 'ml' ? `അംഗീകാരം കാത്തിരിക്കുന്ന പാക്കുകൾ (${pendingProds.length})` : `Pending Pack Requests (${pendingProds.length})`}
          </p>
          <ul className="divide-y divide-border rounded-md border border-border bg-surface">
            {pendingProds.map((p) => (
              <li key={p.id} className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5">
                <div className="flex min-w-0 items-center gap-2.5">
                  <img src={p.image_url || '/products/dates.png'} alt="" className="size-10 shrink-0 rounded object-cover" />
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium">{pick(p.name_ml, p.name_en)}</p>
                    <p className="num truncate text-xs text-muted">
                      /{p.campaign_slug} · {p.pending_price_paise ? `${rupees(p.price_paise)} → ${rupees(p.pending_price_paise)}` : `${rupees(p.price_paise)} (${lang === 'ml' ? 'പുതിയ പാക്ക്' : 'new pack'})`}
                    </p>
                  </div>
                </div>
                <div className="flex shrink-0 gap-1.5">
                  <Button variant="secondary" className="!min-h-11 !px-3 text-xs" loading={approveProd.isPending && approveProd.variables?.id === p.id}
                    onClick={() => approveProd.mutate({ id: p.id, action: 'reject' })}>{lang === 'ml' ? 'നിരസിക്കുക' : 'Reject'}</Button>
                  <Button className="!min-h-11 !px-3 text-xs" loading={approveProd.isPending && approveProd.variables?.id === p.id}
                    onClick={() => approveProd.mutate({ id: p.id, action: 'approve' })}>{t('st.approve')}</Button>
                </div>
              </li>
            ))}
          </ul>
        </div>
      )}
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-sm font-semibold text-muted">{t('st.campaigns')} <span className="num">{q.data?.length ?? 0}</span></h2>
        <Button className="!min-h-11 !px-4 text-sm" onClick={() => setEdit('new')}><Icon name="plus" size={16} />{t('st.campaign_new')}</Button>
      </div>
      {!q.data?.length ? <Empty icon="package" text={t('st.campaigns_empty')} /> : (
        <div className="overflow-x-auto rounded-md border border-border bg-surface">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border text-xs text-muted">
              <tr>
                <th className="px-4 py-2 font-medium">{t('st.campaign')}</th>
                <th className="hidden px-2 py-2 font-medium md:table-cell">{t('st.mahal')}</th>
                <th className="px-2 py-2 font-medium">{t('st.status')}</th>
                <th className="hidden px-2 py-2 text-right font-medium sm:table-cell">{t('st.goal')}</th>
                <th className="px-2 py-2 text-right font-medium">{t('st.amount')}</th>
                <th className="w-px px-2 py-2"><span className="sr-only">{t('st.more')}</span></th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {q.data.map((c) => (
                <tr key={c.id}>
                  <td className="max-w-[12rem] px-4 py-2.5"><p className="truncate font-medium">{pick(c.title_ml, c.title_en)}</p><p className="num truncate text-xs text-muted">/{c.slug}</p></td>
                  <td className="num hidden px-2 text-muted md:table-cell">{c.mahal_id}</td>
                  <td className="px-2"><Badge tone={TONE[c.status]}>{t(`st.cs_${c.status}` as 'st.cs_draft')}</Badge></td>
                  <td className="num hidden px-2 text-right sm:table-cell">{c.goal_qty}</td>
                  <td className="num px-2 text-right">{totals[c.id] !== undefined ? rupees(totals[c.id]!) : '-'}</td>
                  <td className="px-2">
                    <div className="flex items-center justify-end gap-1">
                      {c.status === 'draft' && <Button variant="secondary" className="!min-h-11 !px-3 text-xs" loading={approve.isPending && approve.variables === c.mahal_id} onClick={() => approve.mutate(c.mahal_id)}><Icon name="shield" size={14} />{t('st.approve')}</Button>}
                      <Menu label={t('st.more')} trigger={<Glyph name="dots" />} items={[
                        { key: 'products', label: <><Icon name="package" size={16} />{t('st.products')}</>, onSelect: () => setProd(c) },
                        { key: 'edit', label: <><Icon name="receipt" size={16} />{t('st.edit')}</>, onSelect: () => setEdit(c) },
                      ]} />
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <CampaignForm c={edit} onClose={() => setEdit(null)} />
      <ProductsSheet c={prod} onClose={() => setProd(null)} />
    </div>
  )
}

function CampaignForm({ c, onClose }: { c: StaffCampaign | 'new' | null; onClose: () => void }) {
  const qc = useQueryClient()
  const { t } = useI18n()
  const cur = c && c !== 'new' ? c : null
  return (
    <Sheet open={!!c} onOpenChange={(o) => { if (!o) onClose() }} title={t(cur ? 'st.campaign_edit' : 'st.campaign_new')} closeLabel={t('common.close')} className="max-w-xl">
      {c && <CampaignFields key={cur?.id ?? 'new'} cur={cur} onDone={() => { void qc.invalidateQueries({ queryKey: ['super-campaigns'] }); onClose() }} />}
    </Sheet>
  )
}

function CampaignFields({ cur, onDone }: { cur: StaffCampaign | null; onDone: () => void }) {
  const { t, lang } = useI18n()
  const mahals = useQuery({ queryKey: ['super-mahals'], queryFn: authed.super.mahals, enabled: !cur })
  const [f, setF] = useState({
    mahal_id: cur?.mahal_id ?? '', slug: cur?.slug ?? '', title_ml: cur?.title_ml ?? '', title_en: cur?.title_en ?? '', goal_qty: String(cur?.goal_qty ?? 0),
    starts: toDate(cur?.starts_at), ends: toDate(cur?.ends_at), status: (cur?.status ?? 'draft') as CampaignStatus, pickup: (cur?.pickup_points ?? []).join('\n'), state: cur?.state_code ?? '',
  })
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF((o) => ({ ...o, [k]: e.target.value }))
  const save = useMutation({
    mutationFn: () => {
      const b: CampaignInput = {
        slug: f.slug.trim(), title_ml: f.title_ml.trim(), title_en: f.title_en.trim(), goal_qty: Math.max(0, parseInt(f.goal_qty, 10) || 0),
        starts_at: fromDate(f.starts), ends_at: fromDate(f.ends), status: f.status, state_code: f.state.trim() || undefined,
        pickup_points: f.pickup.split('\n').map((s) => s.trim()).filter(Boolean),
      }
      return cur ? authed.super.updateCampaign(cur.id, b) : authed.super.createCampaign({ ...b, mahal_id: f.mahal_id.trim() })
    },
    onSuccess: () => { toast({ title: t('st.saved'), tone: 'success', icon: 'check' }); onDone() },
    onError: (e) => toast({ title: e instanceof Error ? e.message : t('common.error'), tone: 'danger', icon: 'alert' }),
  })
  const mahalList = mahals.data ?? []
  return (
    <form className="space-y-3 pb-4" onSubmit={(e) => { e.preventDefault(); save.mutate() }}>
      {!cur && (
        <Field label={lang === 'ml' ? 'മഹല്ല്' : 'Mahal'}>
          {(p) => mahalList.length > 0 ? (
            <Select {...fp(p)} value={f.mahal_id} onChange={set('mahal_id')} required>
              <option value="">{t('st.select')}</option>
              {mahalList.map((m) => (
                <option key={m.id} value={m.id}>{m.name} ({m.city})</option>
              ))}
            </Select>
          ) : (
            <Input {...fp(p)} value={f.mahal_id} onChange={set('mahal_id')} placeholder={mahals.isLoading ? '...' : t('st.mahal_id')} required />
          )}
        </Field>
      )}
      <Field label="Slug">{(p) => <Input {...fp(p)} value={f.slug} onChange={set('slug')} pattern="[a-z0-9]+(-[a-z0-9]+)*" autoCapitalize="none" required />}</Field>
      <Field label={t('st.title_ml')}>{(p) => <Input {...fp(p)} value={f.title_ml} onChange={set('title_ml')} />}</Field>
      <Field label={t('st.title_en')}>{(p) => <Input {...fp(p)} value={f.title_en} onChange={set('title_en')} />}</Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label={t('st.goal')}>{(p) => <Input {...fp(p)} type="number" min={0} inputMode="numeric" value={f.goal_qty} onChange={set('goal_qty')} />}</Field>
        <Field label={t('st.state_code')}>{(p) => <Input {...fp(p)} value={f.state} onChange={set('state')} placeholder="KL" maxLength={3} />}</Field>
        <Field label={t('st.starts')}>{(p) => <Input {...fp(p)} type="date" value={f.starts} onChange={set('starts')} />}</Field>
        <Field label={t('st.ends')}>{(p) => <Input {...fp(p)} type="date" value={f.ends} onChange={set('ends')} />}</Field>
      </div>
      <Field label={t('st.status')}>{(p) => <Select {...fp(p)} value={f.status} onChange={set('status')}>{STATUSES.map((s) => <option key={s} value={s}>{t(`st.cs_${s}` as 'st.cs_draft')}</option>)}</Select>}</Field>
      <Field label={t('st.pickup_points')}>{(p) => <textarea {...fp(p)} rows={3} value={f.pickup} onChange={set('pickup')} placeholder={t('st.one_per_line')} className="w-full rounded-md border border-border bg-surface p-3 text-base" />}</Field>
      <Button type="submit" size="lg" className="w-full" loading={save.isPending}>{t('st.save')}</Button>
    </form>
  )
}

function ProductsSheet({ c, onClose }: { c: StaffCampaign | null; onClose: () => void }) {
  const { t, pick } = useI18n()
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['super-products', c?.id], queryFn: () => authed.super.products(c!.id), enabled: !!c })
  const [editing, setEditing] = useState<StaffProduct | 'new' | null>(null)
  return (
    <Sheet open={!!c} onOpenChange={(o) => { if (!o) { onClose(); setEditing(null) } }} title={t('st.products')} closeLabel={t('common.close')} className="max-w-xl">
      {c && (editing ? (
        <ProductForm key={editing === 'new' ? 'new' : editing.id} campaignId={c.id} cur={editing === 'new' ? null : editing}
          onDone={() => { void qc.invalidateQueries({ queryKey: ['super-products', c.id] }); setEditing(null) }} onCancel={() => setEditing(null)} />
      ) : (
        <div className="space-y-2 pb-4">
          <Button className="w-full" onClick={() => setEditing('new')}><Icon name="plus" size={18} />{t('st.product_new')}</Button>
          {q.isLoading ? <ListSkeleton rows={2} /> : q.error ? <ErrorBox error={q.error} onRetry={() => void q.refetch()} /> : !q.data?.length ? <Empty text={t('st.products_empty')} /> : (
            <ul className="divide-y divide-border">
              {q.data.map((p) => (
                <li key={p.id} className="flex items-center justify-between gap-3 py-2.5">
                  <div className="flex min-w-0 items-center gap-3">
                    <img src={p.image_url || '/products/dates.png'} alt="" className="size-11 shrink-0 rounded-md border border-border bg-surface-2 object-cover" />
                    <div className="min-w-0"><p className="truncate text-sm font-medium">{pick(p.name_ml, p.name_en)} {!p.active && <Badge tone="neutral">{t('st.inactive')}</Badge>}</p>
                      <p className="num text-xs text-muted">{p.sku} · {rupees(p.price_paise)} · {p.stock_limit}</p></div>
                  </div>
                  <Button variant="secondary" className="!min-h-11 !px-3 text-sm" onClick={() => setEditing(p)}>{t('st.edit')}</Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      ))}
    </Sheet>
  )
}

function ProductForm({ campaignId, cur, onDone, onCancel }: { campaignId: string; cur: StaffProduct | null; onDone: () => void; onCancel: () => void }) {
  const { t, lang, pick } = useI18n()
  const [f, setF] = useState({ sku: cur?.sku ?? '', name_ml: cur?.name_ml ?? '', name_en: cur?.name_en ?? '', image_url: cur?.image_url ?? '', price: cur ? paiseToRupeesStr(cur.price_paise) : '', stock: String(cur?.stock_limit ?? 100), active: cur?.active ?? true })
  const [err, setErr] = useState('')
  const pickTemplate = (item: PredefinedProduct) => setF((o) => ({
    ...o,
    sku: item.sku,
    name_ml: item.name_ml,
    name_en: item.name_en,
    image_url: item.image_url,
    price: String(item.default_rupees),
  }))
  const save = useMutation({
    mutationFn: () => {
      const price = rupeesToPaise(f.price)
      if (price === null || price <= 0) throw new Error(t('st.err_price'))
      const b: ProductInput = { sku: f.sku.trim(), name_ml: f.name_ml.trim(), name_en: f.name_en.trim(), image_url: f.image_url.trim() || undefined, price_paise: price, stock_limit: Math.max(0, parseInt(f.stock, 10) || 0), active: f.active }
      return cur ? authed.super.updateProduct(cur.id, b) : authed.super.createProduct(campaignId, b)
    },
    onSuccess: () => { toast({ title: t('st.saved'), tone: 'success', icon: 'check' }); onDone() },
    onError: (e) => setErr(e instanceof Error ? e.message : t('common.error')),
  })
  const set = (k: 'sku' | 'name_ml' | 'name_en' | 'image_url' | 'price' | 'stock') => (e: { target: { value: string } }) => setF((o) => ({ ...o, [k]: e.target.value }))
  return (
    <form className="space-y-3 pb-4" onSubmit={(e) => { e.preventDefault(); setErr(''); save.mutate() }}>
      {!cur && (
        <div className="space-y-2">
          <p className="text-xs font-medium text-muted">{lang === 'ml' ? 'പ്രീഡിഫൈൻഡ് ഉൽപ്പന്നങ്ങൾ (ഒന്ന് തിരഞ്ഞെടുക്കാം)' : 'Predefined templates (tap to fill)'}</p>
          <div className="grid max-h-52 grid-cols-3 gap-2 overflow-y-auto rounded-md border border-border bg-surface-2/50 p-2 sm:grid-cols-4">
            {PREDEFINED_PRODUCTS.map((item) => {
              const selected = f.image_url === item.image_url && f.sku === item.sku
              return (
                <button key={item.id} type="button" onClick={() => pickTemplate(item)}
                  className={`flex flex-col items-center gap-1 rounded-md border p-1.5 text-center transition-colors ${selected ? 'border-primary bg-primary-soft/50' : 'border-border bg-surface hover:border-primary/50'}`}>
                  <img src={item.image_url} alt="" className="size-12 rounded object-cover" />
                  <span className="line-clamp-1 text-[11px] font-medium leading-tight">{pick(item.name_ml, item.name_en)}</span>
                  <span className="num text-[10px] text-muted">₹{item.default_rupees}</span>
                </button>
              )
            })}
          </div>
        </div>
      )}
      <div className="flex items-center gap-3">
        <img src={f.image_url || '/products/dates.png'} alt="" className="size-14 shrink-0 rounded-md border border-border bg-surface-2 object-cover" />
        <div className="min-w-0 flex-1">
          <Field label={lang === 'ml' ? 'ഇമേജ് URL' : 'Image URL'}>{(p) => <Input {...fp(p)} value={f.image_url} onChange={set('image_url')} placeholder="/products/dates.png" />}</Field>
        </div>
      </div>
      <Field label="SKU">{(p) => <Input {...fp(p)} value={f.sku} onChange={set('sku')} />}</Field>
      <Field label={t('st.title_ml')}>{(p) => <Input {...fp(p)} value={f.name_ml} onChange={set('name_ml')} />}</Field>
      <Field label={t('st.title_en')}>{(p) => <Input {...fp(p)} value={f.name_en} onChange={set('name_en')} />}</Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label={t('st.price_rs')}>{(p) => <Input {...fp(p)} inputMode="decimal" value={f.price} onChange={set('price')} className="num" required />}</Field>
        <Field label={t('st.stock')}>{(p) => <Input {...fp(p)} type="number" min={0} inputMode="numeric" value={f.stock} onChange={set('stock')} />}</Field>
      </div>
      <Switch checked={f.active} onChange={(v) => setF((o) => ({ ...o, active: v }))} label={t('st.active')} />
      {err && <p role="alert" className="text-sm font-medium text-danger">{err}</p>}
      <div className="grid grid-cols-2 gap-2"><Button variant="secondary" onClick={onCancel}>{t('st.cancel')}</Button><Button type="submit" loading={save.isPending}>{t('st.save')}</Button></div>
    </form>
  )
}
