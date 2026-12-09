import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Button, Field, toast } from '@/ui'
import { ErrorBox, ListSkeleton } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'
import type { PageSettings } from '@/lib/types'

const ABOUT_MAX = 400
const NOTICE_MAX = 140
const ACCENTS: { key: string; hue: number; ml: string; en: string }[] = [
  { key: '', hue: 155, ml: 'പച്ച', en: 'Emerald' },
  { key: 'teal', hue: 195, ml: 'ടീൽ', en: 'Teal' },
  { key: 'blue', hue: 250, ml: 'നീല', en: 'Blue' },
  { key: 'plum', hue: 330, ml: 'പ്ലം', en: 'Plum' },
  { key: 'maroon', hue: 20, ml: 'മറൂൺ', en: 'Maroon' },
]
const EMPTY: Required<PageSettings> = { about_ml: '', about_en: '', notice_ml: '', notice_en: '', accent: '' }
const norm = (p?: PageSettings): Required<PageSettings> => ({ ...EMPTY, ...p })

const areaCls = 'block w-full rounded-md border border-border bg-surface px-3 py-2.5 text-base text-fg placeholder:text-muted focus-visible:outline-2 focus-visible:outline-ring'

/** Mahal admin: small customisation of the public campaign page (about text, notice banner, accent colour). */
export function PageEditor({ campaignId }: { campaignId: string }) {
  const { lang } = useI18n()
  const ml = lang === 'ml'
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['adm-page', campaignId], queryFn: () => authed.admin.page(campaignId), retry: false, staleTime: 10_000 })
  const [f, setF] = useState<Required<PageSettings>>(EMPTY)
  const [busy, setBusy] = useState(false)
  useEffect(() => { if (q.data) setF(norm(q.data)) }, [q.data])

  if (q.isLoading) return <ListSkeleton />
  if (q.error || !q.data) return <ErrorBox error={q.error} onRetry={() => void q.refetch()} />
  const saved = norm(q.data)
  const dirty = (Object.keys(EMPTY) as (keyof PageSettings)[]).some((k) => f[k] !== saved[k])
  const set = (k: keyof PageSettings) => (v: string) => setF((p) => ({ ...p, [k]: v }))

  async function save() {
    setBusy(true)
    try {
      const out = await authed.admin.savePage(campaignId, f)
      qc.setQueryData(['adm-page', campaignId], out)
      void qc.invalidateQueries({ queryKey: ['campaign'] })
      toast({ title: ml ? 'സേവ് ചെയ്തു' : 'Saved', tone: 'success', icon: 'check', duration: 1500 })
    } catch {
      toast({ title: ml ? 'സേവ് ചെയ്യാനായില്ല' : 'Could not save', tone: 'danger', icon: 'alert' })
    } finally { setBusy(false) }
  }

  return (
    <div className="space-y-5">
      <p className="text-sm text-muted">{ml ? 'ഇവിടെ മാറ്റുന്നത് പൊതു ക്യാമ്പെയ്ൻ പേജിൽ ഉടൻ കാണും. ഒഴിച്ചിട്ടാൽ ആ ഭാഗം കാണിക്കില്ല.' : 'Changes show on the public campaign page right away. Leave a field empty to hide it.'}</p>

      <section className="space-y-4 rounded-lg border border-border bg-surface p-4">
        <h2 className="text-base font-semibold">{ml ? 'മഹല്ലിനെക്കുറിച്ച്' : 'About'}</h2>
        <Field label="മലയാളം" hint={String([...f.about_ml].length) + '/' + ABOUT_MAX}>
          {(a) => <textarea id={a.id} aria-describedby={a.describedBy} rows={4} maxLength={ABOUT_MAX} className={areaCls} value={f.about_ml} onChange={(e) => set('about_ml')(e.target.value)} />}
        </Field>
        <Field label="English" hint={String([...f.about_en].length) + '/' + ABOUT_MAX}>
          {(a) => <textarea id={a.id} aria-describedby={a.describedBy} rows={4} maxLength={ABOUT_MAX} className={areaCls} value={f.about_en} onChange={(e) => set('about_en')(e.target.value)} />}
        </Field>
      </section>

      <section className="space-y-4 rounded-lg border border-border bg-surface p-4">
        <h2 className="text-base font-semibold">{ml ? 'അറിയിപ്പ് (ബാനർ)' : 'Notice banner'}</h2>
        <Field label="മലയാളം" hint={String([...f.notice_ml].length) + '/' + NOTICE_MAX}>
          {(a) => <input id={a.id} aria-describedby={a.describedBy} maxLength={NOTICE_MAX} className={areaCls + ' min-h-12'} value={f.notice_ml} onChange={(e) => set('notice_ml')(e.target.value)} />}
        </Field>
        <Field label="English" hint={String([...f.notice_en].length) + '/' + NOTICE_MAX}>
          {(a) => <input id={a.id} aria-describedby={a.describedBy} maxLength={NOTICE_MAX} className={areaCls + ' min-h-12'} value={f.notice_en} onChange={(e) => set('notice_en')(e.target.value)} />}
        </Field>
      </section>

      <section className="space-y-3 rounded-lg border border-border bg-surface p-4">
        <h2 className="text-base font-semibold">{ml ? 'നിറം' : 'Accent colour'}</h2>
        <div role="radiogroup" aria-label={ml ? 'നിറം' : 'Accent colour'} className="flex flex-wrap gap-2">
          {ACCENTS.map((a) => {
            const on = f.accent === a.key
            return (
              <button key={a.key || 'default'} type="button" role="radio" aria-checked={on} onClick={() => set('accent')(a.key)}
                className={`flex min-h-11 items-center gap-2 rounded-full border px-3 text-sm font-medium ${on ? 'border-primary ring-2 ring-primary' : 'border-border'}`}>
                <span className="size-5 rounded-full" style={{ background: `oklch(0.4 0.09 ${a.hue})` }} aria-hidden="true" />
                {ml ? a.ml : a.en}
              </button>
            )
          })}
        </div>
      </section>

      <Button className="w-full" disabled={!dirty || busy} onClick={() => void save()}>{busy ? (ml ? 'സേവ് ചെയ്യുന്നു…' : 'Saving…') : (ml ? 'സേവ് ചെയ്യുക' : 'Save')}</Button>
    </div>
  )
}
