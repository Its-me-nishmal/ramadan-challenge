import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Button, Field, Icon, Input, Sheet, Switch, toast } from '@/ui'
import { Empty, ErrorBox, ListSkeleton, fp } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'
import type { Mahal } from '@/lib/authed-types'

export function Mahals() {
  const { t, lang } = useI18n()
  const ml = lang === 'ml'
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['super-mahals'], queryFn: authed.super.mahals })
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Mahal | null>(null)

  if (q.isLoading) return <ListSkeleton />
  if (q.error) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />

  const mahals = q.data ?? []

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-sm font-semibold text-muted">
          {ml ? 'മഹല്ലുകൾ' : 'Mahals'} <span className="num">{mahals.length}</span>
        </h2>
        <Button className="min-h-11 !px-4 text-sm" onClick={() => setCreating(true)}>
          <Icon name="plus" size={16} />
          {ml ? 'പുതിയ മഹല്ല്' : 'Create Mahal'}
        </Button>
      </div>

      {mahals.length === 0 ? (
        <Empty icon="users" text={ml ? 'മഹല്ലുകൾ ഒന്നുമില്ല' : 'No mahals yet'} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-surface">
          {mahals.map((m) => (
            <li key={m.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:flex-nowrap">
              <div className="min-w-0 flex-1 space-y-0.5">
                <div className="flex flex-wrap items-center gap-2">
                  <p className="truncate text-sm font-semibold">{m.name}</p>
                  <Badge tone={m.approved ? 'success' : 'neutral'}>
                    {m.approved ? (ml ? 'അംഗീകൃതം' : 'Approved') : (ml ? 'തീർപ്പുകൽപ്പിക്കാത്തത്' : 'Pending')}
                  </Badge>
                </div>
                <p className="truncate text-xs text-muted">
                  {[m.city, m.state].filter(Boolean).join(', ')} · <span className="num">{m.id}</span>
                </p>
                <p className="truncate text-xs text-fg">
                  {m.admin_name || (ml ? 'അഡ്മിൻ' : 'Admin')} ·{' '}
                  <span className="num font-medium">{m.admin_phone || (ml ? 'ഫോൺ ഇല്ല' : 'No phone')}</span>
                </p>
              </div>
              <Button
                variant="secondary"
                className="min-h-11 shrink-0 !px-3.5 text-sm"
                onClick={() => setEditing(m)}
              >
                {ml ? 'മാറ്റുക' : 'Edit'}
              </Button>
            </li>
          ))}
        </ul>
      )}

      <Sheet
        open={creating}
        onOpenChange={setCreating}
        title={ml ? 'പുതിയ മഹല്ല് ചേർക്കുക' : 'Create Mahal'}
        closeLabel={t('common.close')}
        className="max-w-lg"
      >
        {creating && (
          <CreateMahalForm
            onDone={() => {
              void qc.invalidateQueries({ queryKey: ['super-mahals'] })
              setCreating(false)
            }}
          />
        )}
      </Sheet>

      <Sheet
        open={!!editing}
        onOpenChange={(o) => { if (!o) setEditing(null) }}
        title={ml ? 'മഹല്ല് മാറ്റുക' : 'Edit Mahal'}
        closeLabel={t('common.close')}
        className="max-w-lg"
      >
        {editing && (
          <EditMahalForm
            key={editing.id}
            mahal={editing}
            onDone={() => {
              void qc.invalidateQueries({ queryKey: ['super-mahals'] })
              setEditing(null)
            }}
          />
        )}
      </Sheet>
    </div>
  )
}

function CreateMahalForm({ onDone }: { onDone: () => void }) {
  const { t, lang } = useI18n()
  const ml = lang === 'ml'
  const [f, setF] = useState({ name: '', city: '', state: 'KL', admin_name: '', admin_phone: '' })
  const [err, setErr] = useState('')

  const save = useMutation({
    mutationFn: () => {
      const digits = f.admin_phone.replace(/\D/g, '')
      if (digits.length < 10) {
        throw new Error(ml ? '10 അക്ക മൊബൈൽ നമ്പർ നൽകുക' : 'Enter a valid 10-digit mobile number')
      }
      return authed.super.createMahal({
        name: f.name.trim(),
        city: f.city.trim(),
        state: f.state.trim(),
        admin_name: f.admin_name.trim(),
        admin_phone: digits.slice(-10),
      })
    },
    onSuccess: () => {
      toast({ title: t('st.saved'), tone: 'success', icon: 'check' })
      onDone()
    },
    onError: (e) => setErr(e instanceof Error ? e.message : t('common.error')),
  })

  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF((o) => ({ ...o, [k]: e.target.value }))

  return (
    <form className="space-y-3 pb-4" onSubmit={(e) => { e.preventDefault(); setErr(''); save.mutate() }}>
      <Field label={ml ? 'മഹല്ലിന്റെ പേര്' : 'Mahal Name'}>
        {(p) => <Input {...fp(p)} value={f.name} onChange={set('name')} required />}
      </Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label={ml ? 'നഗരം' : 'City'}>
          {(p) => <Input {...fp(p)} value={f.city} onChange={set('city')} required />}
        </Field>
        <Field label={ml ? 'സംസ്ഥാനം' : 'State'}>
          {(p) => <Input {...fp(p)} value={f.state} onChange={set('state')} placeholder="KL" required />}
        </Field>
      </div>
      <Field label={ml ? 'അഡ്മിൻ പേര്' : 'Admin Name'}>
        {(p) => <Input {...fp(p)} value={f.admin_name} onChange={set('admin_name')} required />}
      </Field>
      <Field label={ml ? 'അഡ്മിൻ മൊബൈൽ നമ്പർ' : 'Admin Mobile Number'}>
        {(p) => (
          <Input
            {...fp(p)}
            type="tel"
            inputMode="tel"
            autoComplete="tel"
            placeholder="9876543210"
            className="num"
            value={f.admin_phone}
            onChange={set('admin_phone')}
            required
          />
        )}
      </Field>
      {err && <p role="alert" className="text-sm font-medium text-danger">{err}</p>}
      <Button type="submit" size="lg" className="w-full" loading={save.isPending}>
        {ml ? 'മഹല്ല് സൃഷ്ടിക്കുക' : 'Create Mahal'}
      </Button>
    </form>
  )
}

function EditMahalForm({ mahal, onDone }: { mahal: Mahal; onDone: () => void }) {
  const { t, lang } = useI18n()
  const ml = lang === 'ml'
  const [name, setName] = useState(mahal.name ?? '')
  const [city, setCity] = useState(mahal.city ?? '')
  const [state, setState] = useState(mahal.state ?? '')
  const [adminName, setAdminName] = useState(mahal.admin_name ?? '')
  const [adminPhone, setAdminPhone] = useState(mahal.admin_phone ?? '')
  const [approved, setApproved] = useState(mahal.approved ?? true)
  const [err, setErr] = useState('')

  const save = useMutation({
    mutationFn: () => {
      const digits = adminPhone.replace(/\D/g, '')
      if (digits && digits.length < 10) {
        throw new Error(ml ? '10 അക്ക മൊബൈൽ നമ്പർ നൽകുക' : 'Enter a valid 10-digit mobile number')
      }
      return authed.super.updateMahal(mahal.id, {
        name: name.trim(),
        city: city.trim(),
        state: state.trim(),
        admin_name: adminName.trim(),
        ...(digits ? { admin_phone: digits.slice(-10) } : {}),
        approved,
      })
    },
    onSuccess: () => {
      toast({ title: t('st.saved'), tone: 'success', icon: 'check' })
      onDone()
    },
    onError: (e) => setErr(e instanceof Error ? e.message : t('common.error')),
  })

  return (
    <form className="space-y-3 pb-4" onSubmit={(e) => { e.preventDefault(); setErr(''); save.mutate() }}>
      <Field label={ml ? 'മഹല്ലിന്റെ പേര്' : 'Mahal Name'}>
        {(p) => <Input {...fp(p)} value={name} onChange={(e) => setName(e.target.value)} required />}
      </Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label={ml ? 'നഗരം' : 'City'}>
          {(p) => <Input {...fp(p)} value={city} onChange={(e) => setCity(e.target.value)} />}
        </Field>
        <Field label={ml ? 'സംസ്ഥാനം' : 'State'}>
          {(p) => <Input {...fp(p)} value={state} onChange={(e) => setState(e.target.value)} placeholder="KL" />}
        </Field>
      </div>
      <Field label={ml ? 'അഡ്മിൻ പേര്' : 'Admin Name'}>
        {(p) => <Input {...fp(p)} value={adminName} onChange={(e) => setAdminName(e.target.value)} />}
      </Field>
      <Field label={ml ? 'അഡ്മിൻ മൊബൈൽ നമ്പർ' : 'Admin Mobile Number'}>
        {(p) => (
          <Input
            {...fp(p)}
            type="tel"
            inputMode="tel"
            autoComplete="tel"
            className="num"
            value={adminPhone}
            onChange={(e) => setAdminPhone(e.target.value)}
          />
        )}
      </Field>
      <Switch checked={approved} onChange={setApproved} label={ml ? 'അംഗീകൃതം' : 'Approved'} />
      {err && <p role="alert" className="text-sm font-medium text-danger">{err}</p>}
      <Button type="submit" size="lg" className="w-full" loading={save.isPending}>
        {t('st.save')}
      </Button>
    </form>
  )
}
