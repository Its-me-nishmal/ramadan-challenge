import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Button, Field, Icon, Input, Sheet, Switch, toast } from '@/ui'
import { Empty, ErrorBox, ListSkeleton, fp } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'
import { groupIN } from '@/lib/format'
import type { AdminVolunteersView, VolunteerSettings } from '@/lib/authed-types'

/** Mahal admin: volunteer registration toggles, add volunteer, approve/reject pending, active list. */
export function Volunteers({ campaignId }: { campaignId: string }) {
  const { t, lang } = useI18n()
  const ml = lang === 'ml'
  const qc = useQueryClient()
  const key = ['adm-volunteers', campaignId] as const
  const q = useQuery({ queryKey: key, queryFn: () => authed.admin.volunteers(campaignId), retry: false, staleTime: 10_000 })
  const [adding, setAdding] = useState(false)

  /** Each volunteer's personal sales link (buyers who open it are attributed to them). */
  async function shareLink(name: string, ref: string) {
    const url = `${location.origin}/v/${ref}`
    try {
      if (navigator.share) await navigator.share({ title: name, text: ml ? `റമദാൻ ചലഞ്ച് · ${name}` : `Ramadan Challenge · ${name}`, url })
      else { await navigator.clipboard.writeText(url); toast({ title: t('st.copied'), tone: 'success', icon: 'check' }) }
    } catch { /* cancelled */ }
  }

  async function saveSettings(patch: Partial<VolunteerSettings>) {
    const prev = qc.getQueryData<AdminVolunteersView>(key)
    if (!prev) return
    const next: VolunteerSettings = { ...prev.settings, ...patch }
    qc.setQueryData<AdminVolunteersView>(key, { ...prev, settings: next })
    try {
      await authed.admin.setVolunteerSettings(campaignId, next)
      toast({ title: t('st.saved'), tone: 'success', icon: 'check', duration: 1500 })
    } catch {
      qc.setQueryData(key, prev)
      toast({ title: t('common.error'), tone: 'danger', icon: 'alert' })
    }
  }

  const updateStatus = useMutation({
    mutationFn: ({ volId, status }: { volId: string; status: 'active' | 'rejected' }) =>
      authed.admin.setVolunteerStatus(volId, status),
    onSuccess: (_, vars) => {
      toast({
        title: vars.status === 'active'
          ? (ml ? 'വോളന്റിയറെ അംഗീകരിച്ചു' : 'Volunteer approved')
          : (ml ? 'വോളന്റിയറെ നിരസിച്ചു' : 'Volunteer rejected'),
        tone: 'success',
        icon: 'check',
      })
      void qc.invalidateQueries({ queryKey: key })
      void qc.invalidateQueries({ queryKey: ['adm-board', campaignId] })
    },
    onError: (e) => toast({ title: e instanceof Error ? e.message : t('common.error'), tone: 'danger', icon: 'alert' }),
  })

  if (q.isLoading) return <ListSkeleton />
  if (q.error || !q.data) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />

  const { settings, volunteers } = q.data
  const pending = volunteers.filter((v) => v.status === 'pending')
  const active = volunteers.filter((v) => v.status === 'active')

  return (
    <div className="space-y-6">
      <div className="divide-y divide-border rounded-lg border border-border bg-surface px-4">
        <Switch
          label={ml ? "പൊതു പേജിൽ 'വോളന്റിയറാകുക' കാണിക്കുക" : "Show 'Register as volunteer' on public page"}
          checked={settings.volunteer_reg_open}
          onChange={(v) => void saveSettings({ volunteer_reg_open: v })}
        />
        <Switch
          label={ml ? 'വോളന്റിയർ രജിസ്ട്രേഷൻ സ്വയം അംഗീകരിക്കുക' : 'Auto-approve volunteer registrations'}
          checked={settings.auto_approve_volunteers}
          onChange={(v) => void saveSettings({ auto_approve_volunteers: v })}
        />
      </div>

      <div className="flex items-center justify-between gap-2">
        <h2 className="text-sm font-semibold text-muted">
          {ml ? 'വോളന്റിയർമാർ' : 'Volunteers'} <span className="num">{active.length}</span>
        </h2>
        <Button className="min-h-11 !px-4 text-sm" onClick={() => setAdding(true)}>
          <Icon name="plus" size={16} />
          {ml ? 'വോളന്റിയറെ ചേർക്കുക' : 'Add Volunteer'}
        </Button>
      </div>

      {pending.length > 0 && (
        <section aria-label={ml ? 'അംഗീകാരം കാത്തിരിക്കുന്നവർ' : 'Pending Volunteers'} className="space-y-2">
          <div className="flex items-center justify-between px-1">
            <h3 className="text-xs font-semibold uppercase tracking-wide text-muted">
              {ml ? 'അംഗീകാരം കാത്തിരിക്കുന്നവർ' : 'Pending Volunteers'}
            </h3>
            <Badge tone="warn">{pending.length}</Badge>
          </div>
          <ul className="divide-y divide-border rounded-lg border border-border bg-surface">
            {pending.map((v) => {
              const busy = updateStatus.isPending && updateStatus.variables?.volId === v.id
              return (
                <li key={v.id} className="flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">{v.name}</p>
                    <p className="num truncate text-xs text-muted">{v.phone}</p>
                  </div>
                  <div className="grid grid-cols-2 gap-2 sm:flex sm:shrink-0">
                    <Button
                      variant="primary"
                      className="min-h-11 !px-3.5 text-sm"
                      disabled={busy}
                      loading={busy && updateStatus.variables?.status === 'active'}
                      onClick={() => updateStatus.mutate({ volId: v.id, status: 'active' })}
                    >
                      <Icon name="check" size={16} />
                      {ml ? 'അംഗീകരിക്കുക' : 'Approve'}
                    </Button>
                    <Button
                      variant="secondary"
                      className="min-h-11 !px-3.5 text-sm text-danger"
                      disabled={busy}
                      loading={busy && updateStatus.variables?.status === 'rejected'}
                      onClick={() => updateStatus.mutate({ volId: v.id, status: 'rejected' })}
                    >
                      <Icon name="x" size={16} />
                      {ml ? 'നിരസിക്കുക' : 'Reject'}
                    </Button>
                  </div>
                </li>
              )
            })}
          </ul>
        </section>
      )}

      <section aria-label={ml ? 'സജീവ വോളന്റിയർമാർ' : 'Active Volunteers'} className="space-y-2">
        <div className="flex items-center justify-between px-1">
          <h3 className="text-xs font-semibold uppercase tracking-wide text-muted">
            {ml ? 'സജീവ വോളന്റിയർമാർ' : 'Active Volunteers'}
          </h3>
          <span className="text-xs font-semibold uppercase tracking-wide text-muted">
            {ml ? 'പായ്ക്കുകൾ' : 'Packs'}
          </span>
        </div>
        {active.length === 0 ? (
          <Empty icon="users" text={ml ? 'സജീവ വോളന്റിയർമാർ ഇല്ല' : 'No active volunteers'} />
        ) : (
          <ul className="divide-y divide-border rounded-lg border border-border bg-surface">
            {active.map((v) => (
              <li key={v.id} className="flex min-h-14 items-center justify-between gap-3 px-4 py-2.5 text-sm">
                <div className="min-w-0 flex-1 space-y-0.5">
                  <p className="truncate font-medium">{v.name}</p>
                  <p className="truncate text-xs text-muted">
                    <span className="num">{v.phone}</span> · <span className="num font-medium">{v.ref_code}</span>
                  </p>
                </div>
                <button type="button" onClick={() => void shareLink(v.name, v.ref_code)} aria-label={`${ml ? 'ലിങ്ക് പങ്കിടുക' : 'Share link'}: ${v.name}`} title={ml ? 'ലിങ്ക് കോപ്പി / പങ്കിടുക' : 'Copy / share link'}
                  className="grid min-h-11 min-w-11 shrink-0 place-items-center rounded-full text-primary hover:bg-surface-2"><Icon name="share" size={18} /></button>
                <span className="num shrink-0 font-semibold">{groupIN(v.packs ?? 0)}</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      <Sheet
        open={adding}
        onOpenChange={setAdding}
        title={ml ? 'വോളന്റിയറെ ചേർക്കുക' : 'Add Volunteer'}
        closeLabel={t('common.close')}
        className="max-w-lg"
      >
        {adding && (
          <AddVolunteerForm
            campaignId={campaignId}
            onDone={() => {
              void qc.invalidateQueries({ queryKey: key })
              void qc.invalidateQueries({ queryKey: ['adm-board', campaignId] })
              setAdding(false)
            }}
          />
        )}
      </Sheet>
    </div>
  )
}

function AddVolunteerForm({ campaignId, onDone }: { campaignId: string; onDone: () => void }) {
  const { t, lang } = useI18n()
  const ml = lang === 'ml'
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [err, setErr] = useState('')

  const save = useMutation({
    mutationFn: () => {
      const digits = phone.replace(/\D/g, '')
      if (digits.length < 10) {
        throw new Error(ml ? '10 അക്ക മൊബൈൽ നമ്പർ നൽകുക' : 'Enter a valid 10-digit mobile number')
      }
      return authed.admin.addVolunteer(campaignId, { name: name.trim(), phone: digits.slice(-10) })
    },
    onSuccess: () => {
      toast({ title: ml ? 'വോളന്റിയറെ ചേർത്തു' : 'Volunteer added', tone: 'success', icon: 'check' })
      onDone()
    },
    onError: (e) => setErr(e instanceof Error ? e.message : t('common.error')),
  })

  return (
    <form className="space-y-3 pb-4" onSubmit={(e) => { e.preventDefault(); setErr(''); save.mutate() }}>
      <Field label={ml ? 'പേര്' : 'Name'}>
        {(p) => <Input {...fp(p)} value={name} onChange={(e) => setName(e.target.value)} required autoFocus />}
      </Field>
      <Field label={ml ? 'മൊബൈൽ നമ്പർ' : 'Mobile Number'}>
        {(p) => (
          <Input
            {...fp(p)}
            type="tel"
            inputMode="tel"
            autoComplete="tel"
            placeholder="9876543210"
            className="num"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            required
          />
        )}
      </Field>
      {err && <p role="alert" className="text-sm font-medium text-danger">{err}</p>}
      <Button type="submit" size="lg" className="w-full" loading={save.isPending}>
        {ml ? 'വോളന്റിയറെ ചേർക്കുക' : 'Add Volunteer'}
      </Button>
    </form>
  )
}
