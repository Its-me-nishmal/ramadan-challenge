import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Icon, PullToRefresh, Select } from '@/ui'
import { AuthGate, ErrorBox, ListSkeleton, StaffShell, useSubRoute, Empty } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { api } from '@/lib/api'
import { useI18n } from '@/lib/i18n'
import { Board } from '@/features/admin/Board'
import { Pickup } from '@/features/admin/Pickup'
import { Payouts } from '@/features/admin/Payouts'
import { LeaderboardAdmin } from '@/features/admin/LeaderboardAdmin'
import { Volunteers } from '@/features/admin/Volunteers'
import { PageEditor } from '@/features/admin/PageEditor'
import { Packs } from '@/features/admin/Packs'
import { FlowSettings } from '@/features/admin/FlowSettings'
import { useBoard } from '@/features/admin/useBoard'
import { Collections } from '@/routes/super/Collections'

const KEY = 'rc.adm.campaign'

function App() {
  const { t, pick, lang } = useI18n()
  const { seg, go } = useSubRoute('/admin')
  const camps = useQuery({ queryKey: ['adm-campaigns'], queryFn: authed.admin.campaigns, retry: false })
  const [cid, setCid] = useState<string>(() => { try { return localStorage.getItem(KEY) ?? '' } catch { return '' } })
  const list = camps.data ?? []
  const current = list.find((c) => c.id === cid) ?? list[0]
  useEffect(() => { if (current) { try { localStorage.setItem(KEY, current.id) } catch { /* ignore */ } } }, [current])
  const board = useBoard(current?.id, list.length > 1)
  // product names come from the public snapshot (admin API has no product list)
  const snap = useQuery({ queryKey: ['campaign', current?.slug], queryFn: () => api.campaign(current!.slug), enabled: !!current, staleTime: 60_000, retry: 1 })
  const products = useMemo(() => Object.fromEntries((snap.data?.products ?? []).map((p) => [p.id, pick(p.name_ml, p.name_en)])), [snap.data, pick])
  const titles = useMemo(() => Object.fromEntries(list.map((c) => [c.id, pick(c.title_ml, c.title_en)])), [list, pick])
  const cur = ['pickup', 'packs', 'volunteers', 'leaderboard', 'page', 'flow', 'collections', 'payouts'].includes(seg) ? seg : ''

  const body = camps.isLoading ? <ListSkeleton />
    : camps.error ? <ErrorBox error={camps.error} onRetry={() => void camps.refetch()} />
    : list.length === 0 ? <Empty icon="package" text={t('st.admin_no_campaigns')} />
    : (
      <div className="space-y-4">
        {list.length > 1 && (
          <Select aria-label={t('st.campaign')} className="no-print !min-h-11 text-sm sm:max-w-xs" value={current?.id ?? ''} onChange={(e) => setCid(e.target.value)}>
            {list.map((c) => <option key={c.id} value={c.id}>{pick(c.title_ml, c.title_en)}</option>)}
          </Select>
        )}
        {current && cur === 'pickup' ? <Pickup campaignId={current.id} title={pick(current.title_ml, current.title_en)} board={board} products={products} delivery={!!current.fulfilment?.delivery} />
          : current && cur === 'packs' ? <Packs campaignId={current.id} />
          : current && cur === 'volunteers' ? <Volunteers campaignId={current.id} />
          : current && cur === 'flow' ? <FlowSettings campaignId={current.id} />
          : current && cur === 'page' ? <PageEditor campaignId={current.id} />
          : current && cur === 'leaderboard' ? <LeaderboardAdmin campaignId={current.id} />
          : cur === 'collections' ? <Collections scope="admin" />
          : cur === 'payouts' ? <Payouts titles={titles} />
          : current && <Board campaignId={current.id} board={board} products={products} />}
      </div>
    )
  return (
    <StaffShell wide title={t('st.admin_title')} mode={board.mode} current={cur} go={go}
      tabs={[
        { seg: '', label: t('st.board'), icon: <Icon name="package" size={22} /> },
        { seg: 'pickup', label: current?.fulfilment?.delivery ? (lang === 'ml' ? 'ഡെലിവറി' : 'Delivery') : t('st.pickup_day'), icon: <Icon name="pin" size={22} /> },
        { seg: 'packs', label: lang === 'ml' ? 'പാക്കുകൾ' : 'Packs', icon: <Icon name="package" size={22} /> },
        { seg: 'volunteers', label: lang === 'ml' ? 'വോളന്റിയർ' : 'Volunteers', icon: <Icon name="users" size={22} /> },
        { seg: 'leaderboard', label: t('st.leaderboard_tab'), icon: <Icon name="trophy" size={22} /> },
        { seg: 'flow', label: lang === 'ml' ? 'ഓർഡർ ഫ്ലോ' : 'Order flow', icon: <Icon name="refresh" size={22} /> },
        { seg: 'page', label: lang === 'ml' ? 'പേജ്' : 'Page', icon: <Icon name="sparkle" size={22} /> },
        { seg: 'collections', label: lang === 'ml' ? 'പിരിവ്' : 'Collections', icon: <Icon name="receipt" size={22} /> },
        { seg: 'payouts', label: t('st.payouts'), icon: <Icon name="receipt" size={22} /> },
      ]}>
      <PullToRefresh onRefresh={async () => { board.refetch(); await new Promise((r) => setTimeout(r, 900)) }} />
      {body}
    </StaffShell>
  )
}

export default function AdminIndex() {
  return <AuthGate role="mahal_admin"><App /></AuthGate>
}
