import { useEffect, useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { listOrders } from '@/lib/orderTokens'
import { Icon, Sheet, Skeleton } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { timeAgo } from '@/lib/format'
import type { SSEMode } from '@/lib/sse'
import type { Sale } from '@/lib/types'

/** Tiny live indicator: pulsing dot when streaming, icon + short label otherwise. */
export function LiveChip({ mode, pill }: { mode: SSEMode; pill?: boolean }) {
  const { t } = useI18n()
  if (pill) {
    const warn = mode !== 'sse'
    return (
      <span className="inline-flex items-center gap-2 rounded-full bg-black/35 px-3.5 py-1.5 text-sm font-semibold text-white backdrop-blur-md">
        {warn ? <Icon name="refresh" size={14} /> : <span className="live-dot" aria-hidden="true" />}
        {t(mode === 'sse' ? 'net.live' : mode === 'poll' ? 'net.polling' : 'net.reconnecting')}
      </span>
    )
  }
  if (mode === 'sse') return <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted"><span className="live-dot" aria-hidden="true" />{t('net.live')}</span>
  if (mode === 'poll' || mode === 'connecting') return <span className="inline-flex items-center gap-1.5 text-xs font-medium text-warn"><Icon name="refresh" size={14} />{t(mode === 'poll' ? 'net.polling' : 'net.reconnecting')}</span>
  return null
}

/** One-line pill that cross-fades through recent sales. Hidden when there are none. */
export function Ticker({ recent }: { recent: Sale[] }) {
  const { t, lang } = useI18n()
  const list = recent.slice(0, 4)
  const [i, setI] = useState(0)
  useEffect(() => {
    if (list.length < 2) return
    const id = setInterval(() => setI((n) => n + 1), 4500)
    return () => clearInterval(id)
  }, [list.length])
  const s = list[i % Math.max(1, list.length)]
  if (!s) return null
  const who = s.first_name || t('camp.someone')
  const unit = s.qty === 1 ? t('common.pack') : t('common.packs')
  return (
    <div className="flex justify-center">
      <div className="relative flex h-11 max-w-full items-center overflow-hidden rounded-full bg-surface px-4 text-sm shadow-card min-[400px]:h-12 min-[400px]:px-5 min-[400px]:text-[0.9375rem]" role="status">
          <span key={`${s.at}-${s.first_name ?? ''}-${s.qty}`} className="a-tick flex min-w-0 items-center gap-2 min-[400px]:gap-3">
            <Icon name="gift" size={22} className="shrink-0 text-primary" />
            <span className="truncate font-semibold">{t('camp.just_bought', { who, qty: s.qty, unit })}</span>
            <span className="h-5 w-px shrink-0 bg-border" aria-hidden="true" />
            <time className="shrink-0 text-sm text-muted" dateTime={s.at}>{timeAgo(s.at, lang)}</time>
          </span>
      </div>
    </div>
  )
}

/** Quiet link to the newest locally saved order, or a "My orders" sheet when >1 exist. */
function OrderRule({ children }: { children: ReactNode }) {
  return (
    <div className="flex items-center gap-4 px-2">
      <span className="h-px flex-1 bg-border" aria-hidden="true" />
      {children}
      <span className="h-px flex-1 bg-border" aria-hidden="true" />
    </div>
  )
}

export function MyOrderLink() {
  const { t, lang } = useI18n()
  const [orders] = useState(() => listOrders())
  const [open, setOpen] = useState(false)
  if (!orders.length) return null
  if (orders.length === 1) {
    const o = orders[0]!
    return (
      <OrderRule>
        <Link to="/o/$orderId" params={{ orderId: o.id }} search={{ t: o.t }} className="inline-flex min-h-12 items-center gap-2 font-semibold text-primary"><Icon name="receipt" size={22} />{t('ord.my')}</Link>
      </OrderRule>
    )
  }
  return (
    <>
      <OrderRule>
        <button type="button" onClick={() => setOpen(true)} className="inline-flex min-h-12 items-center gap-2 font-semibold text-primary">
          <Icon name="receipt" size={22} />
          {t('ord.my_count', { n: orders.length })}
        </button>
      </OrderRule>
      <Sheet open={open} onOpenChange={setOpen} title={t('ord.my_all')} closeLabel={t('common.close')}>
        <ul className="divide-y divide-border">
          {orders.map((o) => (
            <li key={o.id}>
              <Link
                to="/o/$orderId"
                params={{ orderId: o.id }}
                search={{ t: o.t }}
                onClick={() => setOpen(false)}
                className="flex min-h-12 items-center justify-between gap-3 py-2.5 text-sm transition-colors hover:text-primary"
              >
                <span className="flex min-w-0 items-center gap-2.5">
                  <Icon name="receipt" size={16} className="shrink-0 text-muted" />
                  <span className="num truncate font-medium">#{o.id.slice(-6)}</span>
                  {o.slug && <span className="truncate text-xs text-muted">{o.slug}</span>}
                </span>
                {o.at > 0 && <time className="shrink-0 text-xs text-muted" dateTime={new Date(o.at).toISOString()}>{timeAgo(new Date(o.at).toISOString(), lang)}</time>}
              </Link>
            </li>
          ))}
        </ul>
      </Sheet>
    </>
  )
}

export function CampaignSkeleton() {
  return (
    <div className="space-y-6 pt-6" aria-busy="true">
      <div className="space-y-3"><Skeleton className="h-4 w-24" /><Skeleton className="h-14 w-3/4" /><Skeleton className="h-1.5 w-full rounded-full" /><Skeleton className="h-4 w-32" /></div>
      <div className="space-y-2"><Skeleton className="h-20 w-full" /><Skeleton className="h-20 w-full" /></div>
    </div>
  )
}
