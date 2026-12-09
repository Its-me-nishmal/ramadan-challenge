import { useEffect, useMemo, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Badge, Button, Field, Icon, Input, Skeleton, Stepper, toast, cn } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { api } from '@/lib/api'
import { rupees } from '@/lib/format'
import { fp } from '@/features/auth/ui'
import { useCashQueue } from '@/features/offline/useCashQueue'
import { useOnline } from '@/features/pwa/pwa'
import type { Product } from '@/lib/types'
import { QueuePill } from './Queue'
import type { VolunteerCtx } from './useVolunteer'

const PKEY = 'rc.vol.products'
const cached = (): Product[] => { try { return JSON.parse(localStorage.getItem(PKEY) ?? '[]') as Product[] } catch { return [] } }

interface SavedReceipt {
  buyerName: string
  buyerPhone: string
  productName: string
  qty: number
  amount: number
}

export function CashOrder({ v }: { v: VolunteerCtx }) {
  const { t, lang, pick } = useI18n()
  const online = useOnline()
  const q = useCashQueue()
  const camp = useQuery({ queryKey: ['campaign', v.slug], queryFn: () => api.campaign(v.slug), staleTime: 60_000, retry: 1 })
  useEffect(() => { if (camp.data) { try { localStorage.setItem(PKEY, JSON.stringify(camp.data.products)) } catch { /* ignore */ } } }, [camp.data])
  const products = camp.data?.products ?? cached() // offline: last known products
  const [pid, setPid] = useState('')
  const [qty, setQty] = useState(1)
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [errs, setErrs] = useState<{ name?: string; phone?: string; product?: string }>({})
  const [saved, setSaved] = useState<SavedReceipt | null>(null)
  const nameRef = useRef<HTMLInputElement>(null)
  const product = useMemo(() => products.find((p) => p.id === (pid || products[0]?.id)), [products, pid])
  const amount = product ? product.price_paise * qty : 0 // integer paise, no float maths

  const submit = async () => {
    const e: typeof errs = {}
    if (!product) e.product = t('st.cash_err_product')
    if (!name.trim()) e.name = t('st.cash_err_name')
    if (!/^\+?[\d\s-]{10,15}$/.test(phone.trim())) e.phone = t('st.cash_err_phone')
    setErrs(e)
    if (e.name || e.phone || e.product || !product) return
    const prodName = pick(product.name_ml, product.name_en)
    await q.add({ product_id: product.id, qty, buyer_name: name.trim(), buyer_phone: phone.trim(), amount_paise: amount, client_ts: new Date().toISOString() }, `${prodName} x${qty}`)
    toast({ title: navigator.onLine ? t('st.cash_saved') : t('st.cash_saved_offline'), tone: 'success', icon: 'check' })
    setSaved({ buyerName: name.trim(), buyerPhone: phone.trim(), productName: prodName, qty, amount })
    setName(''); setPhone(''); setQty(1)
  }

  const waHref = useMemo(() => {
    if (!saved) return ''
    const volName = v.query.data?.volunteer.name ?? ''
    const msg = lang === 'ml'
      ? `റമദാൻ ചലഞ്ച് ക്യാഷ് രസീത്\nപേര്: ${saved.buyerName}\nഇനം: ${saved.productName} ×${saved.qty}\nതുക: ${rupees(saved.amount)}${volName ? `\nവോളന്റിയർ: ${volName}` : ''}`
      : `Ramadan Challenge Cash Receipt\nName: ${saved.buyerName}\nItem: ${saved.productName} ×${saved.qty}\nAmount: ${rupees(saved.amount)}${volName ? `\nVolunteer: ${volName}` : ''}`
    const digits = saved.buyerPhone.replace(/\D/g, '')
    const target = digits.length === 10 ? `91${digits}` : digits
    return `https://wa.me/${target}?text=${encodeURIComponent(msg)}`
  }, [saved, lang, v.query.data?.volunteer.name])

  const addAnotherLabel = lang === 'ml' ? 'മറ്റൊന്ന് ചേർക്കുക' : 'Add Another'
  const waReceiptLabel = lang === 'ml' ? 'WhatsApp രസീത്' : 'WhatsApp Receipt'
  const soldOutLabel = lang === 'ml' ? 'തീർന്നു' : 'Sold out'

  return (
    <div className={cn('space-y-5', !online && 'pt-10')}>
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-lg font-semibold">{t('st.vol_add_cash')}</h2>
        <QueuePill />
      </div>
      {saved && (
        <div className="space-y-3 rounded-lg border border-primary/30 bg-primary-soft p-3.5 text-sm">
          <div className="flex items-center justify-between gap-2">
            <span className="font-semibold text-fg">{saved.buyerName} · {saved.productName} ×{saved.qty}</span>
            <span className="num font-semibold text-primary">{rupees(saved.amount)}</span>
          </div>
          <div className="flex gap-2">
            <a href={waHref} target="_blank" rel="noopener noreferrer"
              className="inline-flex min-h-11 flex-1 items-center justify-center gap-1.5 rounded-md border border-border bg-surface px-3 text-sm font-medium text-fg transition-colors hover:bg-surface-2">
              <Icon name="share" size={16} />{waReceiptLabel}
            </a>
            <Button variant="secondary" className="!min-h-11 flex-1 text-sm" onClick={() => { setSaved(null); nameRef.current?.focus() }}>
              <Icon name="plus" size={16} />{addAnotherLabel}
            </Button>
          </div>
        </div>
      )}
      {products.length === 0 ? (camp.isLoading ? <Skeleton className="h-64 w-full !rounded-md" /> : <p className="py-8 text-center text-sm text-muted">{t('st.cash_no_products')}</p>) : (
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void submit() }}>
          <div role="radiogroup" aria-label={t('st.product')} className="grid grid-cols-2 gap-2">
            {products.map((pr) => {
              const on = pr.id === product?.id
              const out = pr.stock_left <= 0
              return (
                <button key={pr.id} type="button" role="radio" aria-checked={on} onClick={() => setPid(pr.id)}
                  className={cn('flex min-h-16 flex-col items-start justify-center gap-1 rounded-md border px-3 py-2 text-left transition-colors', on ? 'border-primary bg-primary-soft' : 'border-border bg-surface')}>
                  <span className="w-full truncate text-sm font-medium">{pick(pr.name_ml, pr.name_en)}</span>
                  <div className="flex w-full items-center justify-between gap-1.5">
                    <span className="num text-xs text-muted">{rupees(pr.price_paise)}</span>
                    <Badge tone={out ? 'danger' : pr.stock_left <= 5 ? 'warn' : 'neutral'} className="!px-1.5 !py-0 text-[10px]">
                      {out ? soldOutLabel : t('camp.stock_left', { n: pr.stock_left })}
                    </Badge>
                  </div>
                </button>
              )
            })}
          </div>
          {errs.product && <p role="alert" className="text-sm text-danger">{errs.product}</p>}
          <div className="flex items-center justify-between gap-3">
            <Stepper value={qty} onChange={setQty} min={1} max={100} label={t('st.qty')} decLabel="-" incLabel="+" />
            <output className="num text-2xl font-semibold min-[400px]:text-3xl" aria-label={t('st.amount')}>{rupees(amount)}</output>
          </div>
          <Field label={t('st.name')} error={errs.name}>{(p) => <Input ref={nameRef} {...fp(p)} value={name} onChange={(e) => setName(e.target.value)} maxLength={80} autoComplete="off" />}</Field>
          <Field label={t('st.phone')} error={errs.phone}>{(p) => <Input {...fp(p)} type="tel" inputMode="tel" value={phone} onChange={(e) => setPhone(e.target.value)} autoComplete="off" />}</Field>
          <Button type="submit" size="lg" className="w-full"><Icon name="check" />{t('st.save')}</Button>
        </form>
      )}
    </div>
  )
}
