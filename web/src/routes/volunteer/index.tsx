import { Button, Card, Icon } from '@/ui'
import { AuthGate, ErrorBox, ListSkeleton, StaffShell, useSubRoute } from '@/features/auth/ui'
import { useI18n } from '@/lib/i18n'
import { ApiError } from '@/lib/api'
import { useVolunteer } from './useVolunteer'
import { Register } from './Register'
import { Home } from './Home'
import { CashOrder } from './CashOrder'

function PendingApproval({ onRefresh, fetching }: { onRefresh: () => void; fetching: boolean }) {
  const { t } = useI18n()
  return (
    <Card className="mx-auto mt-6 max-w-sm space-y-4 text-center">
      <div className="mx-auto grid size-12 place-items-center rounded-full bg-warn/15 text-warn" aria-hidden="true">
        <Icon name="clock" size={24} />
      </div>
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">{t('st.vol_pending_title')}</h2>
        <p className="text-sm text-muted">{t('st.vol_pending_body')}</p>
      </div>
      <Button variant="secondary" className="w-full" onClick={onRefresh} loading={fetching}>
        <Icon name="refresh" size={16} />{t('st.vol_pending_refresh')}
      </Button>
    </Card>
  )
}

function App() {
  const { t } = useI18n()
  const v = useVolunteer()
  const { seg, go } = useSubRoute('/volunteer')
  const unregistered = v.query.error instanceof ApiError && (v.query.error.status === 403 || v.query.error.status === 404)
  if (unregistered) return <Register v={v} />
  if (v.query.data?.volunteer.status === 'pending') {
    return (
      <StaffShell title={t('st.vol_title')} mode={v.mode}>
        <PendingApproval onRefresh={() => v.refetch()} fetching={v.query.isFetching} />
      </StaffShell>
    )
  }
  const cash = seg === 'cash'
  const body = v.query.isLoading ? <ListSkeleton rows={3} />
    : v.query.error || !v.query.data ? <ErrorBox error={v.query.error} onRetry={() => void v.query.refetch()} />
    : cash ? <CashOrder v={v} /> : <Home v={v} go={go} />
  return (
    <StaffShell title={t('st.vol_title')} mode={v.mode} current={cash ? 'cash' : ''} go={go}
      tabs={[{ seg: '', label: t('st.vol_home'), icon: <Icon name="home" size={22} /> }, { seg: 'cash', label: t('st.cash'), icon: <Icon name="receipt" size={22} /> }]}>
      {body}
    </StaffShell>
  )
}

export default function VolunteerIndex() {
  return <AuthGate role="volunteer"><App /></AuthGate>
}
