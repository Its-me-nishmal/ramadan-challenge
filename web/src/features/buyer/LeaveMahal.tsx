import { useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { Button, Dialog, toast } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { useAuth } from '@/features/auth/store'
import { leaveMahal, savedMahal } from '@/lib/mahal'

function LogoutIcon() {
  return (
    <svg width={16} height={16} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.75} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
      <path d="M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4M16 17l5-5-5-5M21 12H9" />
    </svg>
  )
}

/** Small footer action: forget this mahal on this phone (and sign staff out) after a confirm. */
export function LeaveMahal() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const auth = useAuth()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  if (!savedMahal()) return null

  async function leave() {
    setBusy(true)
    leaveMahal()
    try { if (auth.status === 'in') await auth.signOut() } catch { /* signing out is best effort */ }
    setOpen(false)
    toast({ title: t('mahal.left'), icon: 'check', duration: 2000 })
    void navigate({ to: '/', replace: true })
    setBusy(false)
  }

  return (
    <>
      <button type="button" onClick={() => setOpen(true)} className="inline-flex min-h-11 items-center gap-1.5 rounded-full px-3 text-xs text-muted underline-offset-2 hover:text-fg hover:underline">
        <LogoutIcon />{t('mahal.leave')}
      </button>
      <Dialog open={open} onOpenChange={setOpen} title={t('mahal.leave_title')} description={t('mahal.leave_body')} closeLabel={t('common.close')}>
        <div className="flex flex-col-reverse gap-2 min-[400px]:flex-row min-[400px]:justify-end">
          <Button variant="secondary" onClick={() => setOpen(false)}>{t('mahal.leave_cancel')}</Button>
          <Button onClick={() => void leave()} loading={busy}>{t('mahal.leave_confirm')}</Button>
        </div>
      </Dialog>
    </>
  )
}
