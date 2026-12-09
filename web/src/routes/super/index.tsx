import { Icon } from '@/ui'
import { AuthGate, StaffShell, useSubRoute } from '@/features/auth/ui'
import { Glyph } from '@/features/auth/icons'
import { useI18n } from '@/lib/i18n'
import { Gst } from './Gst'
import { Campaigns } from './Campaigns'
import { Mahals } from './Mahals'
import { PayoutFlow } from './PayoutFlow'
import { Audit } from './Audit'
import { Collections } from './Collections'
import { useSuperLive } from './useSuperLive'

function App() {
  const { t, lang } = useI18n()
  const { seg, go } = useSubRoute('/super')
  const live = useSuperLive()
  const cur = ['mahals', 'collections', 'payouts', 'audit'].includes(seg) ? seg : ''
  return (
    <StaffShell wide title={t('st.super_title')} mode={live.mode} current={cur} go={go}
      tabs={[
        { seg: '', label: t('st.campaigns'), icon: <Icon name="package" size={22} /> },
        { seg: 'mahals', label: lang === 'ml' ? 'മഹല്ലുകൾ' : 'Mahals', icon: <Icon name="home" size={22} /> },
        { seg: 'collections', label: lang === 'ml' ? 'പിരിവ്' : 'Collections', icon: <Icon name="receipt" size={22} /> },
        { seg: 'payouts', label: t('st.payouts'), icon: <Icon name="receipt" size={22} /> },
        { seg: 'audit', label: t('st.audit'), icon: <Glyph name="list" size={22} /> },
      ]}>
      <div className="space-y-4">
        <Gst gst={live.gst} loading={live.loading} error={live.error} refetch={live.refetch} />
        {cur === 'mahals' ? <Mahals /> : cur === 'collections' ? <Collections /> : cur === 'payouts' ? <PayoutFlow /> : cur === 'audit' ? <Audit /> : <Campaigns totals={live.totals} />}
      </div>
    </StaffShell>
  )
}
export default function SuperIndex() {
  return <AuthGate role="super"><App /></AuthGate>
}
