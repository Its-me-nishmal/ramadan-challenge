import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react'
import { usePresence } from '@/ui/usePresence'
import { useQueryClient } from '@tanstack/react-query'
import { Badge, Button, Icon, LiveAnnounce, Odometer, PullToRefresh, toast } from '@/ui'
import { haptic } from '@/lib/haptic'
import { useI18n } from '@/lib/i18n'
import { useCampaignStream } from '@/lib/sse'
import { groupIN, rupees, rupeesWhole } from '@/lib/format'
import { ApiError } from '@/lib/api'
import { forgetMahalIf, saveMahal } from '@/lib/mahal'
import type { Product } from '@/lib/types'
import { CampaignSkeleton, LiveChip, MyOrderLink, Ticker } from './LiveBits'
import { Leaderboard } from './Leaderboard'
const CheckoutSheet = lazy(() => loadCheckout().then((m) => ({ default: m.CheckoutSheet })))
const VolunteerRegisterSheet = lazy(() => import('./VolunteerRegisterSheet').then((m) => ({ default: m.VolunteerRegisterSheet })))

const loadCheckout = () => import('./CheckoutSheet')
const LOW = 20
const MAX_QTY = 10

function PackRow({ p, qty, onQty }: { p: Product; qty: number; onQty: (n: number) => void }) {
  const { t, pick } = useI18n()
  const out = p.stock_left <= 0
  const low = !out && p.stock_left <= LOW
  const max = Math.max(1, Math.min(MAX_QTY, p.stock_left))
  const name = pick(p.name_ml, p.name_en)
  return (
    <li className={`flex flex-wrap items-center gap-x-3 gap-y-3 rounded-xl bg-surface p-3 shadow-card min-[400px]:min-h-[7.5rem] min-[400px]:flex-nowrap min-[400px]:gap-4 min-[400px]:p-4 ring-2 transition-shadow ${qty > 0 ? 'ring-primary' : 'ring-transparent'}`}>
      <img src={p.image_url || '/products/dates.png'} alt="" className="size-[4.5rem] shrink-0 rounded-2xl bg-surface-2 object-cover min-[400px]:size-[5.5rem]" loading="lazy" />
      <div className="min-w-0 flex-1 basis-28">
        <h3 className="text-base font-bold leading-snug min-[400px]:text-lg">{name}</h3>
        <div className="flex flex-wrap items-center gap-2">
          <span className="num text-lg font-bold text-primary">{rupees(p.price_paise)}</span>
          {low && <span className="rounded-full bg-highlight-soft px-2 py-0.5 text-xs font-medium text-highlight">{t('camp.stock_left', { n: p.stock_left })}</span>}
        </div>
      </div>
      {out ? <span className="text-sm text-muted max-[399px]:w-full max-[399px]:text-center">{t('camp.sold_out')}</span>
        : qty === 0 ? <Button size="lg" className="min-w-[7.5rem] shadow-card max-[399px]:w-full" onClick={() => { haptic.tick(); onQty(1) }} aria-label={`${t('camp.add')}: ${name}`}><Icon name="plus" size={20} />{t('camp.add')}</Button>
        : (
          <div role="group" aria-label={name} className="a-pop inline-flex items-center gap-1 rounded-full bg-primary-soft p-1.5 max-[399px]:w-full max-[399px]:justify-between">
            <button type="button" aria-label="-" onClick={() => { haptic.tick(); onQty(qty - 1) }} className="grid size-11 place-items-center rounded-full bg-surface text-fg shadow-card transition-[scale] duration-150 active:scale-90"><Icon name="minus" size={18} /></button>
            <output aria-live="polite" className="num min-w-8 text-center font-semibold">{qty}</output>
            <button type="button" aria-label="+" disabled={qty >= max} onClick={() => { haptic.tick(); onQty(qty + 1) }} className="grid size-11 place-items-center rounded-full bg-surface text-fg shadow-card transition-[scale] duration-150 active:scale-90 disabled:opacity-35"><Icon name="plus" size={18} /></button>
          </div>
        )}
    </li>
  )
}

export function CampaignPage({ slug, refCode, volunteerName }: { slug: string; refCode?: string; volunteerName?: string }) {
  const { t, pick } = useI18n()
  const live = useCampaignStream(slug)
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const [volOpen, setVolOpen] = useState(false)
  // One pack per order (API takes a single product): picking another pack moves the selection.
  const [sel, setSel] = useState<{ id: string; qty: number } | null>(null)
  const snap = live.snapshot

  // warm the checkout chunk once the page is idle so the Buy tap opens instantly
  useEffect(() => { const id = (window.requestIdleCallback ?? ((f: () => void) => setTimeout(f, 1500)))(() => void loadCheckout()); return () => { try { window.cancelIdleCallback?.(id as number) } catch { /* ignore */ } } }, [])

  const { ackMilestone, milestone } = live
  useEffect(() => {
    if (milestone == null) return
    toast({ title: t('camp.milestone', { pct: milestone }), icon: 'sparkle', duration: 3500 })
    haptic.success()
    ackMilestone()
  }, [milestone]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => { if (snap) saveMahal({ slug: snap.campaign.slug, name: snap.campaign.mahal_name }) }, [snap?.campaign.slug]) // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { if (live.error instanceof ApiError && live.error.status === 404) forgetMahalIf(slug) }, [live.error, slug])

  const announce = useMemo(() => (snap ? `${t('camp.raised')}: ${rupees(snap.total_paise)}, ${t('camp.progress', { sold: groupIN(snap.packs_sold), goal: groupIN(snap.goal_qty) })}` : ''), [snap?.total_paise, snap?.packs_sold, t]) // eslint-disable-line react-hooks/exhaustive-deps

  const barOn = !!(sel && snap?.products.some((p) => p.id === sel.id && p.stock_left > 0))
  const bar = usePresence(barOn, 180)
  const lastTotal = useRef('')

  if (live.isLoading) return <CampaignSkeleton />
  if (!snap) {
    const nf = live.error instanceof ApiError && live.error.status === 404
    return (
      <div className="space-y-4 py-16 text-center"><Icon name="alert" size={28} className="mx-auto text-muted" />
        <p className="text-muted">{nf ? t('camp.not_found') : t('camp.load_error')}</p>
        <Button variant="secondary" onClick={() => location.reload()}>{t('common.retry')}</Button>
      </div>
    )
  }
  const c = snap.campaign
  const pct = snap.goal_qty ? Math.min(100, (snap.packs_sold / snap.goal_qty) * 100) : 0
  const chosen = sel ? snap.products.find((p) => p.id === sel.id && p.stock_left > 0) : undefined
  const qty = chosen && sel ? Math.min(sel.qty, Math.max(1, Math.min(MAX_QTY, chosen.stock_left))) : 0
  const total = chosen ? chosen.price_paise * qty : 0
  if (chosen) lastTotal.current = rupees(total)
  const setQty = (p: Product, n: number) => setSel(n <= 0 ? null : { id: p.id, qty: n })

  return (
    <div data-accent={c.page?.accent || undefined} className="space-y-5 pb-[calc(6.5rem+env(safe-area-inset-bottom))] pt-2">
      <PullToRefresh onRefresh={() => qc.refetchQueries({ queryKey: ['campaign', slug] })} />
      <section aria-label={t('camp.raised')} className="hero-card relative overflow-hidden rounded-xl text-white">
        <div className="relative z-10 flex min-h-[16rem] flex-col justify-end space-y-3 p-4 min-[400px]:min-h-[18.5rem] min-[400px]:p-5">
          <div className="absolute right-4 top-4 flex items-center gap-2">
            {volunteerName && <Badge><Icon name="users" size={12} />{volunteerName}</Badge>}
            <LiveChip mode={live.mode} pill />
          </div>
          <p className="max-w-[16rem] text-lg font-medium leading-snug drop-shadow min-[400px]:text-xl">{c.mahal_name}</p>
          <div className="font-extrabold leading-none drop-shadow-lg" style={{ fontSize: 'var(--fs-hero)' }}><Odometer value={rupeesWhole(snap.total_paise)} prefix="₹" label={t('camp.raised')} /></div>
          <div role="progressbar" aria-label={t('camp.packs_sold')} aria-valuemin={0} aria-valuemax={snap.goal_qty} aria-valuenow={Math.min(snap.packs_sold, snap.goal_qty)} className="h-2.5 overflow-hidden rounded-full bg-white/30">
            <div className="a-fill h-full rounded-full bg-live" style={{ width: `${pct}%` }} />
          </div>
          <p className="num text-base font-medium">{t('camp.progress', { sold: groupIN(snap.packs_sold), goal: groupIN(snap.goal_qty) })}</p>
        </div>
      </section>
      <LiveAnnounce text={announce} />
      {(() => {
        const notice = pick(c.page?.notice_ml ?? '', c.page?.notice_en ?? '')
        const about = pick(c.page?.about_ml ?? '', c.page?.about_en ?? '')
        return (<>
          {notice && <p role="note" className="flex items-start gap-2 rounded-xl bg-primary-soft px-3 py-2.5 text-sm font-medium leading-snug ring-1 ring-border"><Icon name="sparkle" size={16} className="mt-0.5 shrink-0 text-primary" /><span className="min-w-0">{notice}</span></p>}
          {about && <p className="whitespace-pre-line text-[0.9375rem] leading-relaxed text-muted">{about}</p>}
        </>)
      })()}

      <Ticker recent={live.recent} />

      <ul className="space-y-4">
        {snap.products.map((p) => <PackRow key={p.id} p={p} qty={sel?.id === p.id ? qty : 0} onQty={(n) => setQty(p, n)} />)}
      </ul>

      <Leaderboard snap={snap} />
      {c.volunteer_reg_open && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-3 rounded-xl bg-primary-soft p-3 ring-1 ring-border min-[400px]:p-4">
          <Icon name="handheart" size={36} className="shrink-0 text-primary" strokeWidth={1.4} />
          <div className="min-w-0 flex-1">
            <p className="text-base font-bold leading-tight min-[400px]:text-lg">{t('camp.vol_reg_cta')}</p>
            <p className="text-sm leading-snug text-muted">{t('camp.vol_reg_hint')}</p>
          </div>
          <Button className="w-full shadow-card" onClick={() => { haptic.light(); setVolOpen(true) }}>
            <Icon name="users" size={18} />{t('camp.vol_reg_btn')}
          </Button>
        </div>
      )}
      <div className="relative isolate -mx-4 pb-6 pt-16">
        <div className="skyline-fade" aria-hidden="true" />
        <MyOrderLink />
      </div>

      {bar.mounted && (
          <div data-state={bar.state}
            className="a-bar safe-b fixed inset-x-0 bottom-0 z-30 border-t border-border bg-glass px-4 pt-3 backdrop-blur-xl">
            <div className="mx-auto max-w-[30rem]">
              <Button size="lg" className="w-full" onClick={() => { haptic.light(); setOpen(true) }}>{t('camp.buy_for', { amount: chosen ? rupees(total) : lastTotal.current })}</Button>
            </div>
          </div>
      )}

      {open && chosen && <Suspense fallback={null}><CheckoutSheet open={open} onOpenChange={setOpen} campaign={c} products={snap.products} initialProductId={chosen.id} initialQty={qty} refCode={refCode} /></Suspense>}
      {volOpen && <Suspense fallback={null}><VolunteerRegisterSheet open={volOpen} onOpenChange={setVolOpen} campaignSlug={c.slug} campaignTitle={pick(c.title_ml, c.title_en)} /></Suspense>}
    </div>
  )
}
