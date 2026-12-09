import { lazy, Suspense, useEffect, useState } from 'react'
import QRCode from 'qrcode'
import { Button, Icon, Odometer, Sheet, Skeleton, toast, LiveAnnounce, cn } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { useCampaignStream } from '@/lib/sse'
import { groupIN, rupees } from '@/lib/format'
import { Glyph } from '@/features/auth/icons'
import { QueuePill } from './Queue'
import type { VolunteerCtx } from './useVolunteer'

const PosterGenerator = lazy(() => import('@/features/poster/PosterGenerator').then((m) => ({ default: m.PosterGenerator })))

export function Home({ v, go }: { v: VolunteerCtx; go: (to: string) => void }) {
  const { t, lang } = useI18n()
  const me = v.query.data!
  const { volunteer: vol } = me
  const link = `${location.origin}/v/${vol.ref_code}?c=${encodeURIComponent(v.slug)}`
  const [qr, setQr] = useState('')
  const [showQr, setShowQr] = useState(false)
  const [poster, setPoster] = useState(false)
  const live = useCampaignStream(v.slug)
  useEffect(() => { void QRCode.toDataURL(link, { margin: 1, width: 480, color: { dark: '#111111', light: '#ffffff' } }).then(setQr) }, [link])

  const canShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function'
  const shareText = lang === 'ml'
    ? `റമദാൻ ചലഞ്ച്: ഈത്തപ്പഴ പായ്ക്ക് വാങ്ങൂ · ${vol.name} (${groupIN(me.packs)} പായ്ക്കുകൾ)\nRamadan Challenge: buy a dates pack\n${link}`
    : `Ramadan Challenge: buy a dates pack · ${vol.name} (${groupIN(me.packs)} packs)\nറമദാൻ ചലഞ്ച്: ഈത്തപ്പഴ പായ്ക്ക് വാങ്ങൂ\n${link}`
  const waHref = `https://wa.me/?text=${encodeURIComponent(shareText)}`

  const copy = async () => {
    try { await navigator.clipboard.writeText(link); toast({ title: t('st.copied'), tone: 'success', icon: 'check' }) }
    catch { toast({ title: link }) }
  }
  const shareLink = async () => {
    try { await navigator.share({ title: vol.name, text: shareText, url: link }) }
    catch { /* cancelled */ }
  }
  const downloadQr = () => {
    if (!qr) return
    const a = document.createElement('a')
    a.href = qr
    a.download = `ramadan-qr-${vol.ref_code}.png`
    a.click()
  }
  const shareQr = async () => {
    try {
      if (qr) {
        const blob = await (await fetch(qr)).blob()
        const file = new File([blob], `ramadan-qr-${vol.ref_code}.png`, { type: 'image/png' })
        if (navigator.canShare?.({ files: [file] })) {
          await navigator.share({ files: [file], title: vol.name, text: shareText })
          return
        }
      }
      await navigator.share({ title: vol.name, text: shareText, url: link })
    } catch { /* cancelled */ }
  }

  const lb = live.snapshot?.leaderboard ?? []
  const top = lb.slice(0, 3)
  const todayRank = (live.snapshot?.leaderboard_today ?? []).find((r) => r.name === vol.name)?.rank
  const allRank = me.rank > 0 ? me.rank : (lb.find((r) => r.name === vol.name)?.rank ?? 0)
  const mine = me.rank > 3 ? lb.find((r) => r.rank === me.rank) : undefined
  const row = (r: { rank: number; name: string; packs: number }) => {
    const you = r.rank === me.rank
    return (
      <li key={r.rank} className={cn('flex min-h-11 items-center justify-between gap-3 rounded-md px-3 text-sm', you && 'bg-primary-soft font-semibold')}>
        <span className="flex min-w-0 items-center gap-3"><span className="num w-4 text-center text-muted">{r.rank}</span><span className="truncate">{r.name}</span>{you && <span className="sr-only">{t('st.you')}</span>}</span>
        <span className="num shrink-0 text-muted">{groupIN(r.packs)}</span>
      </li>
    )
  }
  const saveQrLabel = lang === 'ml' ? 'QR സേവ് ചെയ്യുക' : 'Save QR'
  const waLabel = lang === 'ml' ? 'WhatsApp' : 'WhatsApp'

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <p className="truncate text-lg font-semibold">{vol.name}</p>
          {me.rank > 0 && (
            <span key={me.rank} style={{ '--from-y': `${v.rankDir > 0 ? 10 : v.rankDir < 0 ? -10 : 0}px`, '--from-o': v.rankDir ? 0 : 1 } as React.CSSProperties}
              className="a-rank num inline-flex shrink-0 items-center gap-1 rounded-full bg-primary-soft px-2.5 py-0.5 text-xs font-bold text-primary">
              <Icon name="trophy" size={12} />#{me.rank}
              {v.rankDir !== 0 && <Icon name={v.rankDir > 0 ? 'check' : 'minus'} size={12} />}
            </span>
          )}
        </div>
        <QueuePill />
      </div>

      <div className="bg-pattern rounded-lg py-6 text-center">
        <Odometer value={me.packs} label={t('common.packs')} className="text-8xl" />
        <p className="mt-3 text-sm font-medium text-muted">{t('st.packs_sold')}</p>
        <p className="num mt-1 text-lg text-muted">{rupees(me.amount_paise)}</p>
        {(todayRank || allRank > 0) && (
          <p className="num mt-2 flex justify-center gap-3 text-xs font-medium text-muted">
            {todayRank ? <span>{t('st.rank_today')} #{todayRank}</span> : null}
            {allRank > 0 ? <span>{t('st.rank_all')} #{allRank}</span> : null}
          </p>
        )}
        <LiveAnnounce text={t('st.vol_live_summary', { packs: me.packs, rank: me.rank || '-' })} />
      </div>

      <div className="space-y-2">
        <Button size="lg" className="w-full" onClick={() => setPoster(true)}><Icon name="share" />{t('st.vol_share_poster')}</Button>
        <Button size="lg" variant="secondary" className="w-full" onClick={() => go('/volunteer/cash')}><Icon name="plus" />{t('st.vol_add_cash')}</Button>
      </div>

      <div className="space-y-2">
        <div className="flex items-center gap-1 rounded-md border border-border bg-surface pl-4 pr-1">
          <p className="num min-w-0 flex-1 truncate text-sm text-muted" dir="ltr">{link.replace(/^https?:\/\//, '')}</p>
          <Button variant="ghost" size="icon" className="!rounded-full" onClick={() => void copy()} aria-label={t('st.copy')}><Glyph name="copy" /></Button>
          <Button variant="ghost" size="icon" className="!rounded-full" onClick={() => setShowQr(true)} aria-label="QR"><Icon name="qr" /></Button>
        </div>
        <div className="flex gap-2">
          <a href={waHref} target="_blank" rel="noopener noreferrer"
            className="inline-flex min-h-11 flex-1 items-center justify-center gap-2 rounded-md border border-border bg-surface px-3 text-sm font-medium text-fg transition-colors hover:bg-surface-2">
            <Icon name="share" size={16} />{waLabel}
          </a>
          {canShare && (
            <Button variant="secondary" className="!min-h-11 flex-1 text-sm" onClick={() => void shareLink()}>
              <Icon name="share" size={16} />{t('common.share')}
            </Button>
          )}
        </div>
      </div>

      <section aria-label={t('st.leaderboard')} className="space-y-1">
        <h2 className="px-3 text-xs font-semibold uppercase tracking-wide text-muted">{t('st.leaderboard')}</h2>
        {live.isLoading ? <Skeleton className="h-32 w-full !rounded-md" /> : lb.length === 0 ? <p className="px-3 py-4 text-sm text-muted">{t('st.leaderboard_empty')}</p> : (
          <ol className="space-y-0.5">
            {top.map(row)}
            {mine && <><li aria-hidden="true" className="px-3 text-center text-xs leading-none text-muted">...</li>{row(mine)}</>}
          </ol>
        )}
      </section>

      <Sheet open={showQr} onOpenChange={setShowQr} title="QR" closeLabel={t('common.close')}>
        <div className="safe-b flex flex-col items-center gap-4 pb-4">
          {qr ? <img src={qr} alt={t('st.vol_qr_alt')} width={240} height={240} className="h-auto max-w-full rounded-md border border-border" /> : <Skeleton className="size-60" />}
          <div className="w-full text-center">
            <p className="text-sm font-semibold">{vol.name}</p>
            <p className="num mt-0.5 truncate text-xs text-muted" dir="ltr">{link.replace(/^https?:\/\//, '')}</p>
          </div>
          <div className="flex w-full gap-2">
            <Button variant="secondary" size="lg" className="flex-1" disabled={!qr} onClick={downloadQr}>
              <Icon name="download" size={18} />{saveQrLabel}
            </Button>
            {canShare && (
              <Button size="lg" className="flex-1" onClick={() => void shareQr()}>
                <Icon name="share" size={18} />{t('common.share')}
              </Button>
            )}
          </div>
        </div>
      </Sheet>
      <Sheet open={poster} onOpenChange={setPoster} title={t('st.vol_share_poster')} closeLabel={t('common.close')} className="max-w-2xl">
        <Suspense fallback={<Skeleton className="h-96 w-full" />}>
          {poster && <PosterGenerator defaultName={vol.name} defaultLink={link} />}
        </Suspense>
      </Sheet>
    </div>
  )
}
