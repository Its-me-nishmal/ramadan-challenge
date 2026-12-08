import { useQuery } from '@tanstack/react-query'
import { Empty, ErrorBox, ListSkeleton } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'

export function Audit() {
  const { t } = useI18n()
  const q = useQuery({ queryKey: ['super-audit'], queryFn: () => authed.super.audit(200), staleTime: 15_000 })
  if (q.isLoading) return <ListSkeleton rows={6} />
  if (q.error) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />
  if (!q.data?.length) return <Empty icon="receipt" text={t('st.audit_empty')} />
  return (
    <ul className="divide-y divide-border overflow-hidden rounded-md border border-border bg-surface">
      {q.data.map((r) => (
        <li key={r.id}>
          <details className="group">
            <summary className="flex min-h-11 cursor-pointer list-none items-center gap-3 px-4 text-sm hover:bg-surface-2 [&::-webkit-details-marker]:hidden">
              <time className="num w-28 shrink-0 text-xs text-muted" dateTime={r.at}>{new Date(r.at).toLocaleString([], { dateStyle: 'short', timeStyle: 'short' })}</time>
              <span className="shrink-0 font-medium">{r.action}</span>
              <span className="num min-w-0 flex-1 truncate text-xs text-muted">{r.entity}</span>
              <span className="hidden truncate text-xs text-muted sm:block sm:max-w-40">{r.actor}</span>
            </summary>
            <div className="space-y-2 px-4 pb-3">
              <p className="num text-xs text-muted sm:hidden">{r.actor}</p>
              <pre className="max-h-64 overflow-auto rounded-sm bg-surface-2 p-3 text-xs">{JSON.stringify({ before: r.before, after: r.after }, null, 2)}</pre>
            </div>
          </details>
        </li>
      ))}
    </ul>
  )
}
