import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Switch, toast } from '@/ui'
import { ErrorBox, ListSkeleton, Empty } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'
import { groupIN } from '@/lib/format'
import type { BoardAdminView, BoardSettings } from '@/lib/authed-types'

const toSettings = (s: BoardSettings): BoardSettings => ({ enabled: s.enabled, show_volunteers: s.show_volunteers, show_buyers: s.show_buyers, hidden_volunteer_ids: s.hidden_volunteer_ids })

/** Mahal admin: leaderboard switches, per-volunteer hide, read-only buyers. Optimistic with rollback. */
export function LeaderboardAdmin({ campaignId }: { campaignId: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const key = ['adm-board', campaignId] as const
  const q = useQuery({ queryKey: key, queryFn: () => authed.admin.board(campaignId), retry: false, staleTime: 10_000 })

  async function save(patch: Partial<BoardSettings>) {
    const prev = qc.getQueryData<BoardAdminView>(key)
    if (!prev) return
    const next: BoardSettings = { ...toSettings(prev.settings), ...patch }
    qc.setQueryData<BoardAdminView>(key, { ...prev, settings: next, volunteers: prev.volunteers.map((v) => ({ ...v, hidden: next.hidden_volunteer_ids.includes(v.id) })) })
    try { await authed.admin.saveBoard(campaignId, next); toast({ title: t('st.lb_saved'), tone: 'success', icon: 'check', duration: 1500 }) }
    catch { qc.setQueryData(key, prev); toast({ title: t('st.lb_save_failed'), tone: 'danger', icon: 'alert' }) }
  }

  if (q.isLoading) return <ListSkeleton />
  if (q.error || !q.data) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />
  const { settings: s, volunteers, buyers } = q.data
  const toggleVol = (id: string, hide: boolean) => void save({ hidden_volunteer_ids: hide ? [...new Set([...s.hidden_volunteer_ids, id])] : s.hidden_volunteer_ids.filter((x) => x !== id) })

  return (
    <div className="space-y-6">
      <div className="divide-y divide-border rounded-lg border border-border bg-surface px-4">
        <Switch label={t('st.lb_show')} checked={s.enabled} onChange={(v) => void save({ enabled: v })} />
        <Switch label={t('st.lb_show_vol')} checked={s.show_volunteers} onChange={(v) => void save({ show_volunteers: v })} />
        <Switch label={t('st.lb_show_buy')} checked={s.show_buyers} onChange={(v) => void save({ show_buyers: v })} />
      </div>

      <section aria-label={t('st.lb_volunteers')} className="space-y-1">
        <Head title={t('st.lb_volunteers')} hasAction />
        {volunteers.length === 0 ? <Empty icon="users" text={t('st.lb_none')} /> : (
          <ul className="divide-y divide-border rounded-lg border border-border bg-surface">
            {volunteers.map((v) => (
              <li key={v.id} className="flex min-h-14 items-center gap-3 px-4 py-1 text-sm">
                <span className={`min-w-0 flex-1 truncate ${v.hidden ? 'text-muted line-through' : ''}`}>{v.name}</span>
                <span className="num w-11 shrink-0 text-right">{groupIN(v.packs_today)}</span>
                <span className="num w-16 shrink-0 text-right text-muted">{groupIN(v.packs)}</span>
                <button type="button" role="switch" aria-checked={!v.hidden} aria-label={`${v.hidden ? t('st.lb_unhide') : t('st.lb_hide')}: ${v.name}`}
                  onClick={() => toggleVol(v.id, !v.hidden)} className="grid min-h-11 min-w-[4.5rem] shrink-0 place-items-center rounded-full px-3 text-xs font-medium text-primary">
                  {v.hidden ? t('st.lb_unhide') : t('st.lb_hide')}
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section aria-label={t('st.lb_buyers')} className="space-y-1">
        <Head title={t('st.lb_buyers')} />
        {buyers.length === 0 ? <Empty icon="users" text={t('st.lb_none')} /> : (
          <ul className="divide-y divide-border rounded-lg border border-border bg-surface">
            {buyers.map((b, i) => (
              <li key={`${b.name}-${i}`} className="flex min-h-12 items-center gap-3 px-4 py-1.5 text-sm">
                <div className="min-w-0 flex-1">
                  <span className={`block truncate ${b.shown ? '' : 'text-muted'}`}>{b.name}</span>
                  {!b.shown && <span className="block truncate text-xs text-muted">{t('st.lb_buyer_hidden')}</span>}
                </div>
                <span className="num w-11 shrink-0 text-right">{groupIN(b.packs_today)}</span>
                <span className="num w-16 shrink-0 text-right text-muted">{groupIN(b.packs)}</span>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  )
}

function Head({ title, hasAction = false }: { title: string; hasAction?: boolean }) {
  const { t } = useI18n()
  return (
    <div className="flex items-center gap-3 px-4 text-xs font-semibold uppercase tracking-wide text-muted">
      <h2 className="min-w-0 flex-1 truncate">{title}</h2>
      <span className="w-11 shrink-0 whitespace-nowrap text-right">{t('st.lb_today_col')}</span>
      <span className="w-16 shrink-0 whitespace-nowrap text-right">{t('st.lb_all_col')}</span>
      {hasAction && <span className="w-[4.5rem] shrink-0" aria-hidden="true" />}
    </div>
  )
}
