import { useEffect, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Button, Icon, Sheet } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { authed } from '@/lib/authed-api'
import { hasStaffFlag, initAuth, useAuth } from './store'

/** Header chip on public pages: Dashboard shortcut for super / admin / approved volunteers, "pending" status for new volunteers. */
export function StaffChip() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const auth = useAuth()
  const [open, setOpen] = useState(false)
  useEffect(() => { if (hasStaffFlag()) initAuth() }, [])
  const me = useQuery({
    queryKey: ['staff-me'], queryFn: authed.auth.me, enabled: auth.status === 'in', retry: false, staleTime: 30_000,
    refetchInterval: (q) => (q.state.data?.volunteer?.status === 'pending' ? 30_000 : false),
  })
  const d = me.data
  if (auth.status !== 'in' || !d) return null

  const dash = d.role === 'super' ? '/super' : d.role === 'mahal_admin' ? '/admin' : d.role === 'volunteer' || d.volunteer?.status === 'active' ? '/volunteer' : null
  if (dash) {
    return (
      <Link to={dash as never} aria-label={t('staff.dashboard')} title={t('staff.dashboard')}
        className="relative grid min-h-11 min-w-11 place-items-center rounded-full text-primary hover:bg-surface-2">
        <Icon name="shield" size={24} />
        <span className="absolute right-2 top-2 size-2 rounded-full bg-live ring-2 ring-[var(--bg)]" aria-hidden="true" />
      </Link>
    )
  }
  if (d.volunteer?.status === 'pending') {
    return (
      <>
        <button type="button" onClick={() => setOpen(true)} aria-label={t('staff.pending_title')}
          className="inline-flex min-h-11 items-center gap-1 rounded-full px-2.5 text-xs font-semibold text-warn hover:bg-surface-2">
          <Icon name="clock" size={20} /><span className="hidden min-[400px]:inline">{t('staff.pending_chip')}</span>
        </button>
        <Sheet open={open} onOpenChange={setOpen} title={t('staff.pending_title')} closeLabel={t('common.close')}>
          <div className="space-y-4 text-center">
            <div className="mx-auto grid size-12 place-items-center rounded-full bg-warn/15 text-warn" aria-hidden="true"><Icon name="clock" size={24} /></div>
            <p className="text-sm text-muted">{t('staff.pending_body')}</p>
            <Button variant="secondary" className="w-full" loading={me.isFetching} onClick={() => void qc.invalidateQueries({ queryKey: ['staff-me'] })}>
              <Icon name="refresh" size={18} />{t('staff.refresh')}
            </Button>
          </div>
        </Sheet>
      </>
    )
  }
  return null
}
