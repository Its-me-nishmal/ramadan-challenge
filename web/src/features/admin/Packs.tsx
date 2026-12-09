import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Button, Field, Icon, Input, Sheet, Switch, toast } from '@/ui'
import { Empty, ErrorBox, ListSkeleton, fp } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { PREDEFINED_PRODUCTS, type PredefinedProduct } from '@/lib/catalog'
import { rupees } from '@/lib/format'
import { useI18n } from '@/lib/i18n'
import type { StaffProduct } from '@/lib/authed-types'

export function Packs({ campaignId }: { campaignId: string }) {
  const { t, lang, pick } = useI18n()
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['adm-products', campaignId], queryFn: () => authed.admin.products(campaignId) })
  const [modal, setModal] = useState<StaffProduct | 'new' | null>(null)
  const ml = lang === 'ml'
  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: ['adm-products', campaignId] })
    void qc.invalidateQueries({ queryKey: ['campaign'] })
  }

  if (q.isLoading) return <ListSkeleton rows={3} />
  if (q.error) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />
  const items = q.data ?? []

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-muted">{ml ? 'പാക്കുകളും വിലയും' : 'Packs & Pricing'}</h2>
          <p className="text-xs text-muted">{ml ? 'പുതിയ പാക്കും വില മാറ്റവും സൂപ്പർ അഡ്മിൻ അംഗീകരിച്ച ശേഷം ലൈവാകും' : 'New packs & price changes go live after Super Admin approval'}</p>
        </div>
        <Button className="shrink-0 !min-h-11 !px-3.5 text-sm" onClick={() => setModal('new')}>
          <Icon name="plus" size={16} />{ml ? 'പുതിയ പാക്ക്' : 'Add Pack'}
        </Button>
      </div>

      {items.length === 0 ? <Empty icon="package" text={t('st.products_empty')} /> : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-surface">
          {items.map((p) => (
            <li key={p.id} className="flex items-center justify-between gap-3 px-4 py-3">
              <div className="flex min-w-0 items-center gap-3">
                <img src={p.image_url || '/products/dates.png'} alt="" className="size-12 shrink-0 rounded-md border border-border bg-surface-2 object-cover" />
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <p className="truncate text-sm font-medium">{pick(p.name_ml, p.name_en)}</p>
                    {p.approval_status === 'pending' && <Badge tone="warn">{ml ? 'അംഗീകാരം കാത്തിരിക്കുന്നു' : 'Pending'}</Badge>}
                    {p.approval_status === 'rejected' && <Badge tone="danger">{ml ? 'നിരസിച്ചു' : 'Rejected'}</Badge>}
                    {!p.active && p.approval_status !== 'rejected' && <Badge tone="neutral">{t('st.inactive')}</Badge>}
                  </div>
                  <p className="num text-xs text-muted">
                    {rupees(p.price_paise)} · {ml ? 'സ്റ്റോക്ക്' : 'Stock'} {p.stock_limit}
                    {p.pending_price_paise ? <span className="ml-1.5 font-medium text-warn">→ {rupees(p.pending_price_paise)} ({ml ? 'പെൻഡിങ്' : 'pending'})</span> : null}
                  </p>
                </div>
              </div>
              <Button variant="secondary" className="shrink-0 !min-h-11 !px-3 text-xs" onClick={() => setModal(p)}>
                {t('st.edit')}
              </Button>
            </li>
          ))}
        </ul>
      )}

      <Sheet open={!!modal} onOpenChange={(o) => { if (!o) setModal(null) }}
        title={modal === 'new' ? (ml ? 'പുതിയ പാക്ക് നിർദ്ദേശിക്കുക' : 'Request New Pack') : (ml ? 'പാക്ക് അപ്ഡേറ്റ്' : 'Update Pack')}
        closeLabel={t('common.close')} className="max-w-xl">
        {modal === 'new' && <ProposeForm campaignId={campaignId} onDone={() => { invalidate(); setModal(null) }} />}
        {modal && modal !== 'new' && <EditPackForm key={modal.id} pack={modal} onDone={() => { invalidate(); setModal(null) }} />}
      </Sheet>
    </div>
  )
}

function ProposeForm({ campaignId, onDone }: { campaignId: string; onDone: () => void }) {
  const { t, lang, pick } = useI18n()
  const ml = lang === 'ml'
  const [f, setF] = useState({ sku: '', name_ml: '', name_en: '', image_url: '', price: '', stock: '100' })
  const [err, setErr] = useState('')
  const pickTemplate = (item: PredefinedProduct) => setF({
    sku: item.sku, name_ml: item.name_ml, name_en: item.name_en, image_url: item.image_url, price: String(item.default_rupees), stock: f.stock || '100',
  })
  const save = useMutation({
    mutationFn: () => {
      const price = Math.round(Number(f.price) * 100)
      if (!Number.isFinite(price) || price <= 0) throw new Error(t('st.err_price'))
      return authed.admin.proposeProduct(campaignId, {
        sku: f.sku.trim(), name_ml: f.name_ml.trim(), name_en: f.name_en.trim(),
        image_url: f.image_url.trim() || undefined, price_paise: price, stock_limit: Math.max(0, parseInt(f.stock, 10) || 0),
      })
    },
    onSuccess: () => { toast({ title: ml ? 'സൂപ്പർ അഡ്മിൻ അംഗീകാരത്തിന് അയച്ചു' : 'Sent for Super Admin approval', tone: 'success', icon: 'check' }); onDone() },
    onError: (e) => setErr(e instanceof Error ? e.message : t('common.error')),
  })
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF((o) => ({ ...o, [k]: e.target.value }))
  return (
    <form className="space-y-3 pb-4" onSubmit={(e) => { e.preventDefault(); setErr(''); save.mutate() }}>
      <div className="space-y-1.5">
        <p className="text-xs font-medium text-muted">{ml ? 'പ്രീഡിഫൈൻഡ് ഉൽപ്പന്നങ്ങൾ (ഒന്ന് തിരഞ്ഞെടുക്കാം)' : 'Predefined templates (tap to fill)'}</p>
        <div className="grid max-h-48 grid-cols-3 gap-2 overflow-y-auto rounded-md border border-border bg-surface-2/50 p-2 sm:grid-cols-4">
          {PREDEFINED_PRODUCTS.map((item) => {
            const selected = f.image_url === item.image_url && f.sku === item.sku
            return (
              <button key={item.id} type="button" onClick={() => pickTemplate(item)}
                className={`flex flex-col items-center gap-1 rounded-md border p-1.5 text-center transition-colors ${selected ? 'border-primary bg-primary-soft/50' : 'border-border bg-surface hover:border-primary/50'}`}>
                <img src={item.image_url} alt="" className="size-11 rounded object-cover" />
                <span className="line-clamp-1 text-[11px] font-medium leading-tight">{pick(item.name_ml, item.name_en)}</span>
                <span className="num text-[10px] text-muted">₹{item.default_rupees}</span>
              </button>
            )
          })}
        </div>
      </div>
      <Field label={t('st.title_ml')}>{(p) => <Input {...fp(p)} value={f.name_ml} onChange={set('name_ml')} required />}</Field>
      <Field label={t('st.title_en')}>{(p) => <Input {...fp(p)} value={f.name_en} onChange={set('name_en')} required />}</Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label={t('st.price_rs')}>{(p) => <Input {...fp(p)} inputMode="decimal" value={f.price} onChange={set('price')} className="num" required />}</Field>
        <Field label={t('st.stock')}>{(p) => <Input {...fp(p)} type="number" min={0} inputMode="numeric" value={f.stock} onChange={set('stock')} />}</Field>
      </div>
      {err && <p role="alert" className="text-sm font-medium text-danger">{err}</p>}
      <Button type="submit" size="lg" className="w-full" loading={save.isPending}>{ml ? 'അംഗീകാരത്തിന് അയക്കുക' : 'Submit for Approval'}</Button>
    </form>
  )
}

function EditPackForm({ pack, onDone }: { pack: StaffProduct; onDone: () => void }) {
  const { t, lang, pick } = useI18n()
  const ml = lang === 'ml'
  const [price, setPrice] = useState(String((pack.pending_price_paise ?? pack.price_paise) / 100))
  const [stock, setStock] = useState(String(pack.stock_limit))
  const [active, setActive] = useState(pack.active)
  const [err, setErr] = useState('')
  const save = useMutation({
    mutationFn: () => {
      const p = Math.round(Number(price) * 100)
      if (!Number.isFinite(p) || p <= 0) throw new Error(t('st.err_price'))
      return authed.admin.updateProduct(pack.id, { price_paise: p, stock_limit: Math.max(0, parseInt(stock, 10) || 0), active })
    },
    onSuccess: (res) => {
      toast({ title: res.pending_price_paise ? (ml ? 'സ്റ്റോക്ക് അപ്ഡേറ്റ് ചെയ്തു; വില മാറ്റം പെൻഡിങ്ങിലാണ്' : 'Saved; price change pending Super approval') : t('st.saved'), tone: 'success', icon: 'check' })
      onDone()
    },
    onError: (e) => setErr(e instanceof Error ? e.message : t('common.error')),
  })
  return (
    <form className="space-y-3 pb-4" onSubmit={(e) => { e.preventDefault(); setErr(''); save.mutate() }}>
      <div className="flex items-center gap-3 rounded-md border border-border bg-surface-2/40 p-2.5">
        <img src={pack.image_url || '/products/dates.png'} alt="" className="size-12 rounded object-cover" />
        <div className="min-w-0">
          <p className="truncate text-sm font-medium">{pick(pack.name_ml, pack.name_en)}</p>
          <p className="num text-xs text-muted">{ml ? 'നിലവിലെ വില' : 'Live price'}: {rupees(pack.price_paise)}</p>
        </div>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <Field label={t('st.price_rs')}>{(p) => <Input {...fp(p)} inputMode="decimal" value={price} onChange={(e) => setPrice(e.target.value)} className="num" required />}</Field>
        <Field label={t('st.stock')}>{(p) => <Input {...fp(p)} type="number" min={0} inputMode="numeric" value={stock} onChange={(e) => setStock(e.target.value)} />}</Field>
      </div>
      <p className="text-xs text-muted">{ml ? 'സ്റ്റോക്കും Active/Paused മാറ്റവും ഉടൻ പ്രാബല്യത്തിൽ വരും. വില മാറ്റാൻ സൂപ്പർ അഡ്മിൻ അംഗീകാരം വേണം.' : 'Stock & Active toggle apply immediately. Price changes wait for Super Admin approval.'}</p>
      <Switch checked={active} onChange={setActive} label={t('st.active')} />
      {err && <p role="alert" className="text-sm font-medium text-danger">{err}</p>}
      <Button type="submit" size="lg" className="w-full" loading={save.isPending}>{t('st.save')}</Button>
    </form>
  )
}
