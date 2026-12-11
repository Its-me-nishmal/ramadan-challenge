import { useEffect, useRef, useState } from 'react'
import { Sheet, Button, Field, Input, Select, Icon } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { haptic } from '@/lib/haptic'
import { api, ApiError, submitPayuForm } from '@/lib/api'
import { saveOrderToken } from '@/lib/orderTokens'
import { boltSupported, payWithBolt } from '@/lib/payu-bolt'
import { useNavigate } from '@tanstack/react-router'
import { newIdemKey, rupees } from '@/lib/format'
import type { Campaign, Product } from '@/lib/types'

const PHONE = /^(?:\+?91)?[6-9]\d{9}$/
const MAX_QTY = 10

export interface CheckoutSheetProps { open: boolean; onOpenChange: (o: boolean) => void; campaign: Campaign; products: Product[]; initialProductId?: string; initialQty?: number; refCode?: string }

export function CheckoutSheet({ open, onOpenChange, campaign, products, initialProductId, initialQty = 1, refCode }: CheckoutSheetProps) {
  const { t, pick } = useI18n()
  const [productId, setProductId] = useState(initialProductId ?? products[0]?.id ?? '')
  const [qty, setQty] = useState(initialQty)
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [pickup, setPickup] = useState(campaign.pickup_points.length === 1 ? (campaign.pickup_points[0]?.id ?? '') : '')
  const [delName, setDelName] = useState('')
  const [delAddr, setDelAddr] = useState('')
  const delivery = !!campaign.fulfilment?.delivery
  const [showName, setShowName] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const idem = useRef(newIdemKey())
  const navigate = useNavigate()
  const [boltOn, setBoltOn] = useState(false) // PayU overlay is open: our modal sheet must be closed or it traps focus and blocks taps

  useEffect(() => { if (open) { setProductId(initialProductId ?? products.find((p) => p.stock_left > 0)?.id ?? products[0]?.id ?? ''); setQty(initialQty); setErrors({}); idem.current = newIdemKey() } }, [open, initialProductId, initialQty]) // eslint-disable-line react-hooks/exhaustive-deps

  const product = products.find((p) => p.id === productId)
  const max = Math.max(1, Math.min(MAX_QTY, product?.stock_left ?? MAX_QTY))
  useEffect(() => { if (qty > max) setQty(max) }, [max, qty])
  const total = (product?.price_paise ?? 0) * qty

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    const er: Record<string, string> = {}
    if (name.trim().length < 2) er.name = t('co.err.name')
    if (!PHONE.test(phone.replace(/[\s-]/g, ''))) er.phone = t('co.err.phone')
    if (!delivery && campaign.pickup_points.length > 0 && !pickup) er.pickup = t('co.err.pickup')
    if (delivery && campaign.fulfilment?.address_required && !delAddr.trim()) er.addr = t('co.err.addr')
    if (!product || product.stock_left <= 0) er.form = t('co.err.sold_out')
    else if (qty < 1 || qty > max) er.qty = t('co.err.qty', { max })
    setErrors(er)
    if (Object.keys(er).length || !product) { if (Object.keys(er).length) haptic.error(); return }
    setBusy(true)
    try {
      const digits = phone.replace(/\D/g, '').slice(-10)
      const res = await api.createOrder({
        campaign_slug: campaign.slug, product_id: product.id, qty, buyer_name: name.trim(), buyer_phone: digits,
        pickup_point: delivery ? '' : pickup, volunteer_ref: refCode, show_name: showName,
        ...(delivery ? { delivery_name: delName.trim(), delivery_address: delAddr.trim() } : {}),
      }, idem.current)
      saveOrderToken(res.order_id, res.track_token, campaign.slug)
      if (boltSupported(res.payu)) {
        try {
          setBoltOn(true)
          const out = await payWithBolt(res.payu) // in-page overlay; the order page + reconciler confirm the real status
          if (out === 'cancel') { setBoltOn(false); setBusy(false); return }
          // success/failed: keep the sheet hidden (re-opening it would push a history entry whose cleanup goes Back from the order page)
          void navigate({ to: '/o/$orderId', params: { orderId: res.order_id }, search: { t: res.track_token } })
          return
        } catch { setBoltOn(false) /* Bolt unavailable: fall through to the hosted page */ }
      }
      submitPayuForm(res.payu) // leaves the page
    } catch (err) {
      const code = err instanceof ApiError ? err.code : ''
      haptic.error()
      setErrors({ form: /stock|sold/.test(code) ? t('co.err.sold_out') : code === 'state_not_allowed' ? t('co.err.closed') : t('co.err.submit') })
      setBusy(false)
    }
  }

  const footer = (
    <div className="space-y-2 pb-1">
      {errors.form && <p role="alert" className="flex items-center gap-1 text-sm font-medium text-danger"><Icon name="alert" size={16} />{errors.form}</p>}
      <Button type="submit" form="checkout-form" size="lg" className="w-full" loading={busy}>{busy ? t('co.paying') : t('co.pay', { amount: rupees(total) })}</Button>
    </div>
  )

  return (
    <Sheet open={open && !boltOn} onOpenChange={onOpenChange} title={t('co.title')} closeLabel={t('common.close')} footer={footer}>
      <form id="checkout-form" onSubmit={submit} noValidate className="space-y-4 pt-1">
        {product && (
          <div className="flex items-center gap-3 rounded-xl bg-surface p-3 shadow-card">
            <img src={product.image_url || '/products/dates.png'} alt="" className="size-16 shrink-0 rounded-2xl bg-surface-2 object-cover" />
            <div className="min-w-0 flex-1">
              <p className="truncate font-bold">{pick(product.name_ml, product.name_en)}</p>
              <p className="num text-sm text-muted">{qty} × {rupees(product.price_paise)}</p>
            </div>
            <span className="num shrink-0 text-lg font-extrabold text-primary">{rupees(total)}</span>
          </div>
        )}
        {errors.qty && <p role="alert" className="text-sm font-medium text-danger">{errors.qty}</p>}
        <Field label={t('co.name')} error={errors.name}>{(a) => <Input id={a.id} aria-describedby={a.describedBy} aria-invalid={a.invalid} autoComplete="name" enterKeyHint="next" onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); document.querySelector<HTMLInputElement>('#checkout-form input[type=tel]')?.focus() } }} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
        <Field label={t('co.phone')} error={errors.phone}>{(a) => <Input id={a.id} aria-describedby={a.describedBy} aria-invalid={a.invalid} type="tel" inputMode="tel" enterKeyHint="done" autoComplete="tel-national" placeholder="98765 43210" value={phone} onChange={(e) => setPhone(e.target.value)} />}</Field>
        {delivery && (
          <div className="space-y-3 rounded-2xl bg-primary-soft/60 p-3">
            <p className="flex items-center gap-2 text-sm font-semibold"><Icon name="gift" size={18} className="text-primary" />{t('co.deliv_title')}</p>
            <p className="-mt-1 text-xs text-muted">{t('co.deliv_hint')}</p>
            <Field label={t('co.deliv_name')} optionalLabel={t('co.optional')}>{(a) => <Input id={a.id} aria-describedby={a.describedBy} autoComplete="shipping name" maxLength={80} value={delName} onChange={(e) => setDelName(e.target.value)} />}</Field>
            <Field label={t('co.deliv_addr')} optionalLabel={campaign.fulfilment?.address_required ? undefined : t('co.optional')} error={errors.addr}>
              {(a) => <textarea id={a.id} aria-describedby={a.describedBy} aria-invalid={a.invalid} rows={3} maxLength={300} autoComplete="shipping street-address" value={delAddr} onChange={(e) => setDelAddr(e.target.value)}
                className="block w-full rounded-md border border-border bg-surface px-3 py-2.5 text-base text-fg placeholder:text-muted focus-visible:outline-2 focus-visible:outline-ring" />}
            </Field>
          </div>
        )}
        {!delivery && campaign.pickup_points.length > 1 && (
          <Field label={t('co.pickup')} error={errors.pickup}>
            {(a) => (
              <Select id={a.id} aria-describedby={a.describedBy} aria-invalid={a.invalid} value={pickup} onChange={(e) => setPickup(e.target.value)}>
                <option value="">{t('co.pickup_ph')}</option>
                {campaign.pickup_points.map((p) => <option key={p.id} value={p.id}>{pick(p.name_ml, p.name_en)}</option>)}
              </Select>
            )}
          </Field>
        )}
        <label className="flex min-h-14 cursor-pointer items-center gap-3 rounded-2xl bg-primary-soft px-4 text-sm font-medium">
          <input type="checkbox" className="size-5 rounded accent-[var(--primary)]" checked={showName} onChange={(e) => setShowName(e.target.checked)} />
          {t('co.show_name')}
        </label>
      </form>
    </Sheet>
  )
}
