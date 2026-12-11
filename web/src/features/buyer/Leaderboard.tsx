import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { Icon, Segmented } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { groupIN } from '@/lib/format'
import type { CampaignSnapshot, LeaderRow } from '@/lib/types'

type Period = 'today' | 'all'
type Kind = 'vol' | 'buy'
const first = (n: string) => n.trim().split(/\s+/)[0] ?? n

const reduced = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches

/** FLIP: slide rows from their old position when ranks change (CSS linear() spring, skipped for reduced motion). */
function useFlip(ref: React.RefObject<HTMLOListElement | null>, sig: string) {
  const prev = useRef(new Map<string, number>())
  useLayoutEffect(() => {
    const ol = ref.current
    if (!ol) return
    const next = new Map<string, number>()
    const skip = reduced()
    const ease = getComputedStyle(document.documentElement).getPropertyValue('--spring-bar').trim() || 'ease-out'
    for (const li of Array.from(ol.children) as HTMLElement[]) {
      const k = li.dataset.k!
      const top = li.offsetTop
      next.set(k, top)
      const was = prev.current.get(k)
      if (!skip && was !== undefined && was !== top && li.animate) li.animate([{ transform: `translateY(${was - top}px)` }, { transform: 'none' }], { duration: 380, easing: ease })
    }
    prev.current = next
  }, [ref, sig])
}

function List({ rows, kind }: { rows: LeaderRow[]; kind: Kind }) {
  const { t } = useI18n()
  const ref = useRef<HTMLOListElement>(null)
  const top = rows.slice(0, 5)
  useFlip(ref, top.map((r) => `${r.name}:${r.packs}`).join('|'))
  if (!top.length) return <p className="px-1 py-3 text-sm text-muted">{t('st.leaderboard_empty')}</p>
  return (
    <ol ref={ref} className="relative space-y-1 text-sm">
      {top.map((r, i) => (
        <li key={`${kind}-${r.name}`} data-k={`${kind}-${r.name}`} className="flex min-h-9 items-center gap-3">
          <span className="num w-4 text-muted">{i + 1}</span>
          <span className="flex-1 truncate">{kind === 'buy' ? first(r.name) : r.name}</span>
          <span className="num text-muted">{groupIN(r.packs)}</span>
        </li>
      ))}
    </ol>
  )
}

/** Compact leaderboard: Today | All-time, Volunteers | Buyers (only non-empty/enabled lists). Hidden when disabled or empty. */
export function Leaderboard({ snap }: { snap: CampaignSnapshot }) {
  const { t } = useI18n()
  const b = snap.campaign.board
  const [period, setPeriod] = useState<Period | null>(null)
  const [kind, setKind] = useState<Kind | null>(null)
  const volOk = (b?.show_volunteers ?? true) && (snap.leaderboard.length > 0 || snap.leaderboard_today.length > 0)
  const buyOk = (b?.show_buyers ?? true) && (snap.top_buyers.length > 0 || snap.top_buyers_today.length > 0)
  const k: Kind = kind && (kind === 'vol' ? volOk : buyOk) ? kind : volOk ? 'vol' : 'buy'
  const all = k === 'vol' ? snap.leaderboard : snap.top_buyers
  const today = k === 'vol' ? snap.leaderboard_today : snap.top_buyers_today
  const p: Period = period ?? (today.length > 0 ? 'today' : 'all')
  const rows = useMemo(() => (p === 'today' ? today : all), [p, today, all])
  if (b?.enabled === false || (!volOk && !buyOk)) return null
  return (
    <details className="group rounded-xl bg-surface shadow-card">
      <summary className="flex min-h-14 cursor-pointer items-center gap-3 px-4 text-base font-bold min-[400px]:min-h-16 min-[400px]:gap-4 min-[400px]:px-5 min-[400px]:text-lg">
        <Icon name="trophy" size={28} className="text-gold" strokeWidth={1.6} /><span className="flex-1">{t('camp.leaderboard')}</span><Icon name="chevronr" size={22} className="chev text-muted transition-transform group-open:rotate-90" />
      </summary>
      <div className="space-y-3 px-4 pb-4">
        <div className="flex flex-col gap-2 sm:flex-row">
          <Segmented className="flex-1" label={t('camp.lb_period')} value={p} onChange={setPeriod}
            options={[{ value: 'today', label: t('camp.lb_today') }, { value: 'all', label: t('camp.lb_all') }]} />
          {volOk && buyOk && (
            <Segmented className="flex-1" label={t('camp.lb_kind')} value={k} onChange={setKind}
              options={[{ value: 'vol', label: t('camp.lb_vol') }, { value: 'buy', label: t('camp.lb_buy') }]} />
          )}
        </div>
        <List rows={rows} kind={k} />
        <Link to="/c/$slug/top" params={{ slug: snap.campaign.slug }} search={{ kind: k, period: p }}
          className="flex min-h-11 items-center justify-center gap-1.5 rounded-full text-sm font-semibold text-primary hover:bg-primary-soft">
          {t('lb.more')}<Icon name="chevronr" size={18} />
        </Link>
      </div>
    </details>
  )
}
