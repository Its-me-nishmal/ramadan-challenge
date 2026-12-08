import { useQuery } from '@tanstack/react-query'
import { Button, Icon, toast } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { authed } from '@/lib/authed-api'
import { rupees } from '@/lib/format'
import { Empty, ErrorBox, ListSkeleton } from '@/features/auth/ui'

export function Payouts({ titles }: { titles: Record<string, string> }) {
  const { t } = useI18n()
  const q = useQuery({ queryKey: ['adm-payouts'], queryFn: authed.admin.payouts })
  if (q.isLoading) return <ListSkeleton />
  if (q.error) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />
  if (!q.data?.length) return <Empty icon="receipt" text={t('st.payouts_empty')} />
  return (
    <ul className="divide-y divide-border overflow-hidden rounded-md border border-border bg-surface">
      {q.data.map((p) => (
        <li key={p.id} className="flex items-center gap-3 px-4 py-3">
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-medium">{titles[p.campaign_id] ?? p.campaign_id}</p>
            <p className="num truncate text-xs text-muted">{p.utr} · {new Date(p.paid_at).toLocaleDateString()} · {t('st.payout_orders', { n: p.order_ids.length })}</p>
          </div>
          <span className="num text-lg font-semibold">{rupees(p.payout_paise)}</span>
          <Button variant="ghost" size="icon" className="!min-h-10 !min-w-10" aria-label={t('st.statement')} title={t('st.statement')}
            onClick={() => void authed.admin.openStatement(p.id).catch(() => toast({ title: t('st.statement_failed'), tone: 'danger', icon: 'alert' }))}><Icon name="download" size={18} /></Button>
        </li>
      ))}
    </ul>
  )
}
