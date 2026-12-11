import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Segmented, Switch, toast } from '@/ui'
import { ErrorBox, ListSkeleton } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'
import type { FulfilmentSettings } from '@/lib/authed-types'

function Row({ label, hint, checked, onChange, disabled }: { label: string; hint: string; checked: boolean; onChange: (v: boolean) => void; disabled?: boolean }) {
  return (
    <div className={disabled ? 'opacity-50' : undefined}>
      <Switch label={label} checked={checked} onChange={(v) => { if (!disabled) onChange(v) }} />
      <p className="-mt-1 pb-3 pr-16 text-xs leading-snug text-muted">{hint}</p>
    </div>
  )
}

/** Mahal admin: automatic packing/ready, and pickup vs home delivery (name + address optional). Autosaves, optimistic with rollback. */
export function FlowSettings({ campaignId }: { campaignId: string }) {
  const { lang } = useI18n()
  const ml = lang === 'ml'
  const qc = useQueryClient()
  const key = ['adm-flow', campaignId] as const
  const q = useQuery({ queryKey: key, queryFn: () => authed.admin.fulfilment(campaignId), retry: false, staleTime: 10_000 })

  async function save(patch: Partial<FulfilmentSettings>) {
    const prev = qc.getQueryData<FulfilmentSettings>(key)
    if (!prev) return
    const next = { ...prev, ...patch }
    qc.setQueryData(key, next)
    try {
      const out = await authed.admin.saveFulfilment(campaignId, next)
      void qc.invalidateQueries({ queryKey: ['adm-campaigns'] })
      void qc.invalidateQueries({ queryKey: ['adm-orders', campaignId] })
      toast({
        title: out.swept > 0 ? (ml ? `സേവ് ചെയ്തു · ${out.swept} ഓർഡർ പരിശോധിച്ചു` : `Saved · ${out.swept} existing orders checked`) : (ml ? 'സേവ് ചെയ്തു' : 'Saved'),
        tone: 'success', icon: 'check', duration: 1800,
      })
    } catch {
      qc.setQueryData(key, prev)
      toast({ title: ml ? 'സേവ് ചെയ്യാനായില്ല' : 'Could not save', tone: 'danger', icon: 'alert' })
    }
  }

  if (q.isLoading) return <ListSkeleton />
  if (q.error || !q.data) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />
  const s = q.data

  return (
    <div className="space-y-5">
      <section className="space-y-1 rounded-lg border border-border bg-surface px-4 pt-2">
        <h2 className="pt-2 text-base font-semibold">{ml ? 'ഓട്ടോമാറ്റിക് പ്രോസസ്സിങ്' : 'Automatic processing'}</h2>
        <p className="pb-2 text-xs text-muted">{ml ? 'പണം ലഭിച്ച (വിറ്റുപോയ) ഓർഡറുകൾ സ്വയം അടുത്ത ഘട്ടത്തിലേക്ക് നീങ്ങും. ഇപ്പോൾ ഉള്ള ഓർഡറുകളും ഒരു തവണ നീക്കും.' : 'Sold orders move on by themselves. Orders already sold are moved once when you switch this on.'}</p>
        <div className="divide-y divide-border">
          <Row label={ml ? 'ഓട്ടോ പായ്ക്ക്' : 'Auto pack'} hint={ml ? 'വിറ്റ ഉടൻ ഓർഡർ "പായ്ക്ക്ഡ്" ആകും.' : 'A sold order becomes "Packed" right away.'}
            checked={s.auto_pack} onChange={(v) => void save(v ? { auto_pack: true } : { auto_pack: false, auto_ready: false })} />
          <Row label={ml ? 'ഓട്ടോ റെഡി' : 'Auto ready'} hint={ml ? 'പായ്ക്ക് ചെയ്ത ശേഷം ഉടൻ "റെഡി" ആകും, പായ്ക്ക് ഘട്ടവും സ്വയം നടക്കും.' : 'Then straight on to "Ready" (packing happens by itself too).'}
            checked={s.auto_ready} onChange={(v) => void save(v ? { auto_ready: true, auto_pack: true } : { auto_ready: false })} />
        </div>
      </section>

      <section className="space-y-3 rounded-lg border border-border bg-surface p-4">
        <h2 className="text-base font-semibold">{ml ? 'ലഭ്യമാക്കൽ രീതി' : 'How buyers receive packs'}</h2>
        <Segmented label={ml ? 'ലഭ്യമാക്കൽ രീതി' : 'Fulfilment'} value={s.delivery ? 'delivery' : 'pickup'} onChange={(v) => void save({ delivery: v === 'delivery' })}
          options={[{ value: 'pickup', label: ml ? 'പിക്കപ്പ്' : 'Pickup' }, { value: 'delivery', label: ml ? 'ഡെലിവറി' : 'Delivery' }]} />
        <p className="text-xs text-muted">
          {s.delivery
            ? (ml ? 'വാങ്ങുന്നവർ പിക്കപ്പ് പോയിന്റ് തിരഞ്ഞെടുക്കില്ല. പകരം ഡെലിവറി പേരും വിലാസവും നൽകാം (ഐച്ഛികം). "റെഡി" കഴിഞ്ഞ് "ഡെലിവർ ചെയ്തു" എന്ന് അടയാളപ്പെടുത്തൂ.' : 'Buyers no longer pick a pickup point. They can add a delivery name and address (optional). After "Ready", mark orders "Delivered".')
            : (ml ? 'വാങ്ങുന്നവർ പിക്കപ്പ് പോയിന്റ് തിരഞ്ഞെടുക്കും.' : 'Buyers choose a pickup point.')}
        </p>
        {s.delivery && (
          <div className="border-t border-border pt-1">
            <Row label={ml ? 'വിലാസം നിർബന്ധം' : 'Address required'} hint={ml ? 'ഓഫ് ആണെങ്കിൽ പേരും വിലാസവും ഒഴിച്ചിടാം.' : 'Off: name and address can be left empty.'}
              checked={s.address_required} onChange={(v) => void save({ address_required: v })} />
          </div>
        )}
        <p className="text-xs text-muted">{ml ? 'ഈ മാറ്റം പുതിയ ഓർഡറുകൾക്ക് മാത്രം ബാധകം.' : 'This applies to new orders only.'}</p>
      </section>
    </div>
  )
}
