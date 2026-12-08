import { useState } from 'react'
import { Button, Field, Input, toast } from '@/ui'
import { StaffShell, fp } from '@/features/auth/ui'
import { useAuth } from '@/features/auth/store'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'
import { saveSlug, type VolunteerCtx } from './useVolunteer'

export function Register({ v }: { v: VolunteerCtx }) {
  const { t } = useI18n()
  const a = useAuth()
  const [slug, setSlug] = useState(v.slug)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const submit = async () => {
    setBusy(true); setErr('')
    try {
      await authed.volunteer.register(slug.trim().toLowerCase(), name.trim(), a.phone ?? undefined)
      saveSlug(slug.trim().toLowerCase()); v.setSlug(slug.trim().toLowerCase())
      toast({ title: t('st.vol_registered'), tone: 'success', icon: 'check' })
      v.refetch()
    } catch (e) { setErr(e instanceof Error ? e.message : t('common.error')) }
    finally { setBusy(false) }
  }
  return (
    <StaffShell title={t('st.vol_title')}>
      <form className="space-y-4 pt-4" onSubmit={(e) => { e.preventDefault(); void submit() }}>
        <Field label={t('st.campaign_slug')}>{(p) => <Input {...fp(p)} value={slug} onChange={(e) => setSlug(e.target.value)} autoCapitalize="none" required />}</Field>
        <Field label={t('st.your_name')} error={err}>{(p) => <Input {...fp(p)} value={name} onChange={(e) => setName(e.target.value)} maxLength={60} autoComplete="name" required />}</Field>
        <Button type="submit" size="lg" className="w-full" loading={busy}>{t('st.vol_register_cta')}</Button>
      </form>
    </StaffShell>
  )
}
