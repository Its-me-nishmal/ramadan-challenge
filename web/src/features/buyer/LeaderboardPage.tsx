import { useEffect, useRef, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useInfiniteQuery } from '@tanstack/react-query'
import { Button, Icon, Input, Segmented, Skeleton } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { api } from '@/lib/api'
import { groupIN } from '@/lib/format'

type Kind = 'vol' | 'buy'
type Period = 'today' | 'all'

const MEDAL = ['bg-gold/25 text-[oklch(0.45_0.12_80)]', 'bg-surface-2 text-fg', 'bg-[oklch(0.9_0.06_55)] text-[oklch(0.4_0.08_50)]']

/** Full toppers list: Today | All time, Volunteers | Buyers, name search, infinite scroll (server-side pages of 20). */
export function LeaderboardPage({ slug, kind, period, onFilter }: { slug: string; kind: Kind; period: Period; onFilter: (n: { kind: Kind; period: Period }) => void }) {
  const { t } = useI18n()
  const [text, setText] = useState('')
  const [q, setQ] = useState('')
  useEffect(() => { const id = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(id) }, [text])

  const lb = useInfiniteQuery({
    queryKey: ['lb', slug, kind, period, q],
    queryFn: ({ pageParam }) => api.leaderboard(slug, { kind, period, q, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.page < last.pages ? last.page + 1 : undefined),
    staleTime: 10_000,
    retry: 1,
  })
  const rows = lb.data?.pages.flatMap((p) => p.rows) ?? []
  const total = lb.data?.pages[0]?.total ?? 0

  // Infinite scroll: load the next page when the sentinel nears the viewport (the button below is the fallback).
  const sentinel = useRef<HTMLDivElement>(null)
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = lb
  useEffect(() => {
    const el = sentinel.current
    if (!el || !hasNextPage) return
    const io = new IntersectionObserver((e) => { if (e[0]?.isIntersecting && !isFetchingNextPage) void fetchNextPage() }, { rootMargin: '240px' })
    io.observe(el)
    return () => io.disconnect()
  }, [hasNextPage, isFetchingNextPage, fetchNextPage, rows.length])

  return (
    <div className="space-y-4 pb-10 pt-2">
      <div className="flex items-center gap-2">
        <Link to="/c/$slug" params={{ slug }} aria-label={t('common.back')} className="grid min-h-11 min-w-11 place-items-center rounded-full text-primary hover:bg-surface-2">
          <Icon name="chevronr" size={22} className="rotate-180" />
        </Link>
        <h1 className="flex min-w-0 flex-1 items-center gap-2 text-xl font-bold"><Icon name="trophy" size={26} className="shrink-0 text-gold" strokeWidth={1.6} /><span className="truncate">{t('lb.title')}</span></h1>
      </div>

      <div className="sticky top-14 z-10 -mx-4 space-y-2 bg-[var(--bg)]/90 px-4 pb-2 pt-1 backdrop-blur-md">
        <div className="flex flex-col gap-2 min-[400px]:flex-row">
          <Segmented className="flex-1" label={t('camp.lb_period')} value={period} onChange={(v) => onFilter({ kind, period: v })}
            options={[{ value: 'today', label: t('camp.lb_today') }, { value: 'all', label: t('camp.lb_all') }]} />
          <Segmented className="flex-1" label={t('camp.lb_kind')} value={kind} onChange={(v) => onFilter({ kind: v, period })}
            options={[{ value: 'vol', label: t('camp.lb_vol') }, { value: 'buy', label: t('camp.lb_buy') }]} />
        </div>
        <Input type="search" inputMode="search" enterKeyHint="search" autoComplete="off" value={text} onChange={(e) => setText(e.target.value)} placeholder={t('lb.search')} aria-label={t('lb.search')} maxLength={40} />
      </div>

      {lb.isLoading ? (
        <ul className="space-y-2" aria-busy="true">{Array.from({ length: 8 }, (_, i) => <li key={i}><Skeleton className="h-14 w-full rounded-xl" /></li>)}</ul>
      ) : lb.isError ? (
        <div className="space-y-3 py-12 text-center"><Icon name="alert" size={28} className="mx-auto text-muted" /><p className="text-muted">{t('camp.load_error')}</p><Button variant="secondary" onClick={() => void lb.refetch()}>{t('common.retry')}</Button></div>
      ) : rows.length === 0 ? (
        <div className="space-y-2 py-14 text-center text-muted"><Icon name="users" size={28} className="mx-auto" /><p>{q ? t('lb.none') : t('st.leaderboard_empty')}</p></div>
      ) : (
        <>
          <p className="px-1 text-xs text-muted" aria-live="polite">{t('lb.showing', { n: groupIN(rows.length), total: groupIN(total) })}</p>
          <ol className="stagger space-y-2">
            {rows.map((r) => (
              <li key={`${r.rank}-${r.name}`} className="flex min-h-14 items-center gap-3 rounded-xl bg-surface px-3 shadow-card">
                <span className={`num grid size-9 shrink-0 place-items-center rounded-full text-sm font-bold ${r.rank <= 3 && !q ? MEDAL[r.rank - 1] : 'bg-surface-2 text-muted'}`}>{r.rank}</span>
                <span className="min-w-0 flex-1 truncate font-medium">{r.name}</span>
                <span className="num shrink-0 text-base font-bold">{groupIN(r.packs)}</span>
              </li>
            ))}
          </ol>
          <div ref={sentinel} className="h-px" aria-hidden="true" />
          {hasNextPage && (
            <Button variant="secondary" className="w-full" loading={isFetchingNextPage} onClick={() => void fetchNextPage()}>{t('lb.load_more')}</Button>
          )}
        </>
      )}
    </div>
  )
}
