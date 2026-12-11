import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate } from '@tanstack/react-router'
import { Button, Icon, Skeleton, toast, type IconName } from '@/ui'
import { useI18n, type Key } from '@/lib/i18n'
import { useOrderStream } from '@/lib/sse'
import type { OrderStatus } from '@/lib/types'
import { LiveChip } from './LiveBits'
import { OrderShareSheet } from './OrderShareSheet'
import { ApiError } from '@/lib/api'
import { lastCampaignSlug } from '@/lib/orderTokens'
import { savedMahal } from '@/lib/mahal'
import { rupees } from '@/lib/format'
import { haptic } from '@/lib/haptic'
import { markSuccess } from '@/lib/native'

const STEPS = ['paid', 'packed', 'ready', 'collected'] as const
/** index of the furthest completed step for a status; -1 if none */
function stepIndex(s: OrderStatus): number {
  switch (s) {
    case 'paid': case 'cash_verified': return 0
    case 'packed': return 1
    case 'ready': return 2
    case 'collected': case 'delivered': return 3
    default: return -1
  }
}
const TITLES: Partial<Record<OrderStatus, Key>> = {
  paid: 'ord.paid_title', cash_verified: 'ord.paid_title', packed: 'ord.packed_title', ready: 'ord.ready_title', collected: 'ord.collected_title', delivered: 'ord.collected_title',
  payment_failed: 'ord.failed_title', cancelled: 'ord.cancelled_title', refund_pending: 'ord.refund_pending', refunded: 'ord.refunded', disputed: 'ord.disputed',
}

export function OrderPage({ orderId, token }: { orderId: string; token?: string }) {
  const { t, pick } = useI18n()
  const { order, error, mode, refetch } = useOrderStream(orderId, token)
  const navigate = useNavigate()
  const prev = useRef<OrderStatus | null>(null)
  const [shareOpen, setShareOpen] = useState(false)
  useEffect(() => {
    if (!order) return
    if (prev.current && prev.current !== order.status) { if (['payment_failed', 'cancelled', 'disputed'].includes(order.status)) haptic.error(); else haptic.success() }
    if (prev.current && stepIndex(prev.current) < 0 && stepIndex(order.status) === 0) toast({ title: t('ord.paid_title'), icon: 'check', tone: 'success' })
    if (stepIndex(order.status) >= 0 && !['payment_failed', 'cancelled', 'refunded', 'refund_pending', 'disputed'].includes(order.status)) markSuccess()
    prev.current = order.status
  }, [order?.status]) // eslint-disable-line react-hooks/exhaustive-deps

  const Empty = ({ text, retry }: { text: string; retry?: boolean }) => {
    const slug = lastCampaignSlug()
    return (
      <div className="space-y-4 py-24 text-center">
        <Icon name="alert" size={28} className="mx-auto text-muted" />
        <p className="text-muted">{text}</p>
        {retry
          ? <Button variant="secondary" onClick={() => void refetch()}>{t('common.retry')}</Button>
          : <Button variant="secondary" onClick={() => void (slug ? navigate({ to: '/c/$slug', params: { slug } }) : navigate({ to: '/' }))}>{t(slug ? 'ord.to_campaign' : 'ord.to_home')}</Button>}
      </div>
    )
  }
  if (!token) return <Empty text={t('ord.missing_token')} />
  if (!order) {
    if (!error) return <div className="flex flex-col items-center gap-4 py-20" aria-busy="true"><Skeleton className="size-20 rounded-full" /><Skeleton className="h-6 w-48" /><Skeleton className="h-3 w-40" /></div>
    const bad = error instanceof ApiError && (error.status === 404 || error.status === 403 || error.status === 401)
    return bad ? <Empty text={t('ord.not_found')} /> : <Empty text={t('ord.load_error')} retry />
  }
  const idx = stepIndex(order.status)
  const failed = ['payment_failed', 'cancelled', 'refunded', 'refund_pending', 'disputed'].includes(order.status)
  const pending = idx < 0 && !failed
  const title = pending ? t('ord.pending') : t(TITLES[order.status] ?? 'ord.title')
  const tone = idx >= 0 ? 'success' : failed ? 'danger' : 'warn'
  const icon: IconName = idx >= 0 ? 'check' : failed ? 'alert' : 'clock'
  const orderUrl = `${location.origin}/o/${order.id}${token ? `?t=${encodeURIComponent(token)}` : ''}`
  const shareSummary = t('ord.share_receipt', { id: order.receipt_no ? `#${order.receipt_no}` : `#${order.id.slice(-6)}`, amount: rupees(order.amount_paise) })
  const waUrl = `https://wa.me/?text=${encodeURIComponent(`${shareSummary}\n${orderUrl}`)}`

  async function shareOrder() {
    const data = { title: t('app.name'), text: shareSummary, url: orderUrl }
    try { if (navigator.share) await navigator.share(data); else { await navigator.clipboard.writeText(`${data.text}\n${data.url}`); toast({ title: t('st.copied'), icon: 'check' }) } } catch { /* user cancelled */ }
  }

  const stepIcons: IconName[] = ['check', 'package', 'pin', 'sparkle']
  return (
    <div className="space-y-5 pb-6 pt-2" aria-live="polite">
      <div className="no-print">
        <Button variant="ghost" className="-ml-2 !min-h-11 gap-1.5 px-3 text-sm font-semibold text-primary" onClick={() => {
          const home = lastCampaignSlug() ?? savedMahal()?.slug
          void (home ? navigate({ to: '/c/$slug', params: { slug: home } }) : navigate({ to: '/' }))
        }}><Icon name="home" size={18} />{t('ord.to_campaign')}</Button>
      </div>
      <section className="hero-card relative overflow-hidden rounded-xl text-white">
        <div className="relative z-10 flex min-h-[16rem] flex-col items-center justify-end gap-3 p-6 text-center">
          <div className="absolute right-4 top-4"><LiveChip mode={mode} pill /></div>
          <span key={order.status}
            className={`a-badge grid size-20 place-items-center rounded-full shadow-pop ${tone === 'success' ? 'bg-live text-white' : tone === 'danger' ? 'bg-danger text-white' : 'bg-white/90 text-warn'}`}>
            <Icon name={icon} size={38} strokeWidth={2.2} />
          </span>
          <h1 className="text-2xl font-extrabold leading-tight drop-shadow-lg">{title}</h1>
          {order.delivery && (
            <p className="inline-flex max-w-full items-center gap-1.5 rounded-full bg-black/35 px-3.5 py-1.5 text-sm font-medium backdrop-blur-md">
              <Icon name="pin" size={16} className="shrink-0" /><span className="min-w-0 truncate">{order.delivery_address ? `${t('ord.deliver_to')}: ${order.delivery_name ? order.delivery_name + ' · ' : ''}${order.delivery_address.replace(/\s*\n\s*/g, ', ')}` : t('ord.deliver_open')}</span>
            </p>
          )}
          {idx >= 0 && order.pickup_point && (
            <p className="inline-flex items-center gap-1.5 rounded-full bg-black/35 px-3.5 py-1.5 text-sm font-medium backdrop-blur-md">
              <Icon name="pin" size={16} className="shrink-0" /><span>{order.pickup_point}</span>
            </p>
          )}
        </div>
      </section>

      {!failed && (
        <ol className="flex items-start rounded-xl bg-surface px-3 py-4 shadow-card" aria-label={t('ord.title')}>
          {STEPS.map((s, i) => (
            <li key={s} aria-current={i === idx ? 'step' : undefined} className="relative flex flex-1 flex-col items-center gap-1.5 text-center">
              {i > 0 && <span className={`absolute right-1/2 top-5 -z-0 h-0.5 w-full transition-colors duration-300 ${i <= idx ? 'bg-live' : 'bg-border'}`} aria-hidden="true" />}
              <span className={`relative z-10 grid size-10 place-items-center rounded-full transition-colors duration-300 ${i <= idx ? 'bg-primary text-primary-fg' : 'bg-surface-2 text-muted'} ${i === idx ? 'ring-4 ring-live/30' : ''}`}><Icon name={stepIcons[i]!} size={18} /></span>
              <span className={`text-xs font-semibold ${i <= idx ? 'text-fg' : 'text-muted'}`}>{t(`ord.step.${s}` as Key)}</span>
            </li>
          ))}
        </ol>
      )}

      {order.items?.length > 0 && (
        <div className="rounded-xl bg-surface p-5 text-sm shadow-card">
          <p className="mb-3 text-base font-bold">{t('ord.items')}</p>
          <ul className="space-y-2">
            {order.items.map((it) => (
              <li key={it.product_id} className="flex items-baseline justify-between gap-3">
                <span className="truncate">{it.qty} × {pick(it.name_ml, it.name_en)}</span>
                <span className="num shrink-0 font-semibold">{rupees(it.price_paise * it.qty)}</span>
              </li>
            ))}
          </ul>
          <div className="mt-3 flex items-baseline justify-between border-t border-border pt-3 text-lg font-extrabold">
            <span>{t('ord.total')}</span>
            <span className="num text-primary">{rupees(order.amount_paise)}</span>
          </div>
        </div>
      )}

      {(order.status === 'payment_failed' || order.status === 'cancelled') && order.campaign_slug && (
        <Link to="/c/$slug" params={{ slug: order.campaign_slug }} className="block"><Button size="lg" className="w-full">{t('ord.try_again')}</Button></Link>
      )}

      <div className="flex flex-col items-center gap-3">
        {order.receipt_no && (order.receipt_url
          ? <a className="num text-sm font-medium text-primary underline-offset-2 hover:underline" href={order.receipt_url} target="_blank" rel="noreferrer">#{order.receipt_no}</a>
          : <span className="num text-sm text-muted">#{order.receipt_no}</span>)}
        {idx >= 0 && !failed
          ? <Button size="lg" className="w-full shadow-card" onClick={() => { haptic.light(); setShareOpen(true) }}><Icon name="share" size={20} />{t('ord.share_whatsapp')}</Button>
          : <a href={waUrl} target="_blank" rel="noreferrer" className="block w-full">
            <Button size="lg" className="w-full shadow-card"><Icon name="share" size={20} />{t('ord.share_whatsapp')}</Button>
          </a>}
        {idx >= 0 && !failed && <OrderShareSheet order={order} open={shareOpen} onOpenChange={setShareOpen} />}
        <Button variant="ghost" onClick={shareOrder} className="text-muted"><Icon name="share" size={18} />{t('ord.share_order')}</Button>
      </div>
    </div>
  )
}
