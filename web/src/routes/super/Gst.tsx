import { Badge, Icon, LiveAnnounce, Odometer, Skeleton, cn } from '@/ui'
import { ErrorBox } from '@/features/auth/ui'
import { useI18n } from '@/lib/i18n'
import { rupees } from '@/lib/format'
import type { GstMeter } from '@/lib/authed-types'

const TONE = { ok: 'success', warn: 'warn', danger: 'danger' } as const
const TEXT = { ok: 'text-success', warn: 'text-warn', danger: 'text-danger' } as const
const FILL = { ok: 'bg-success', warn: 'bg-warn', danger: 'bg-danger' } as const

/** Slim GST turnover meter: percentage, level badge, bar in the semantic level colour. */
export function Gst({ gst, loading, error, refetch }: { gst?: GstMeter; loading: boolean; error: unknown; refetch: () => void }) {
  const { t } = useI18n()
  if (loading) return <Skeleton className="h-28 w-full !rounded-md" />
  if (error || !gst) return <ErrorBox error={error} onRetry={refetch} />
  const pct = Math.max(0, Math.min(100, gst.pct))
  const level = t(`st.gst_${gst.level}` as 'st.gst_ok')
  return (
    <section aria-label={t('st.gst')} className="space-y-3 rounded-md border border-border bg-surface p-4">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm font-medium text-muted">{t('st.gst')} <span className="num">{gst.fy}</span></p>
        <Badge tone={TONE[gst.level]}><Icon name={gst.level === 'ok' ? 'check' : 'alert'} size={14} />{level}</Badge>
      </div>
      <div className="flex items-end justify-between gap-3">
        <p className={cn('num text-4xl font-semibold leading-none', TEXT[gst.level])}>{gst.pct.toFixed(1)}%</p>
        <p className="num flex items-end gap-1.5 text-sm text-muted"><Odometer value={Math.trunc(gst.total_paise / 100)} prefix="₹" label="INR" className="text-xl text-fg" />/ {rupees(gst.threshold_paise)}</p>
      </div>
      <div role="progressbar" aria-label={t('st.gst')} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(pct)} className="h-2 overflow-hidden rounded-full bg-surface-2">
        <div className={cn('h-full rounded-full transition-[width] duration-500', FILL[gst.level])} style={{ width: `${pct}%` }} />
      </div>
      <LiveAnnounce text={t('st.gst_announce', { pct: Math.round(gst.pct), level })} />
    </section>
  )
}
