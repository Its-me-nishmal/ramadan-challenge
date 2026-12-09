import { useState, type FormEvent } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { Button, Icon } from '@/ui'
import { MyOrderLink } from '@/features/buyer/LiveBits'
import { useI18n, type Key } from '@/lib/i18n'

const STEPS = [
  { icon: 'package', t: 'land.s1_t', d: 'land.s1_d' },
  { icon: 'shield', t: 'land.s2_t', d: 'land.s2_d' },
  { icon: 'receipt', t: 'land.s3_t', d: 'land.s3_d' },
] as const
const FEATURES = [
  { icon: 'trophy', t: 'land.f1_t', d: 'land.f1_d' },
  { icon: 'shield', t: 'land.f2_t', d: 'land.f2_d' },
  { icon: 'users', t: 'land.f3_t', d: 'land.f3_d' },
  { icon: 'sparkle', t: 'land.f4_t', d: 'land.f4_d' },
] as const

/** Accepts a bare slug or a pasted campaign link (".../c/<slug>"). */
const toSlug = (raw: string) => {
  const m = raw.trim().match(/\/c\/([^/?#\s]+)/)
  return decodeURIComponent((m ? m[1] : raw.trim().replace(/^\/+|\/+$/g, '')) || '')
}

export default function Home() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [code, setCode] = useState('')
  const go = (e: FormEvent) => {
    e.preventDefault()
    const slug = toSlug(code)
    if (slug) void navigate({ to: '/c/$slug', params: { slug } })
  }
  return (
    <div className="space-y-9 pt-2 min-[400px]:space-y-12 sm:space-y-16">
      <section className="hero-card relative overflow-hidden rounded-xl text-white">
        <div className="relative z-10 grid gap-8 p-4 min-[360px]:p-6 sm:min-h-[30rem] sm:p-10 grid-cols-1 md:grid-cols-[1.2fr_1fr] md:items-end">
          <div className="flex min-w-0 flex-col justify-end gap-4 pt-20 min-[360px]:pt-28 sm:pt-40">
            <span className="inline-flex w-fit items-center gap-2 rounded-full bg-black/35 px-3 py-1.5 text-sm font-semibold backdrop-blur-md">
              <Icon name="crescent" size={18} />{t('land.badge')}
            </span>
            <h1 className="text-[1.75rem] font-extrabold leading-[1.15] drop-shadow-lg min-[400px]:text-4xl sm:text-5xl">{t('land.title')}</h1>
            <p className="max-w-md text-[0.9375rem] text-white/85 min-[400px]:text-base sm:text-lg">{t('land.sub')}</p>
          </div>
          <form onSubmit={go} className="min-w-0 rounded-lg bg-black/40 p-4 backdrop-blur-md">
            <label htmlFor="code" className="mb-2 block text-sm font-bold">{t('land.code_label')}</label>
            <div className="flex flex-col gap-2 min-[400px]:flex-row">
              <input
                id="code" value={code} onChange={(e) => setCode(e.target.value)} placeholder={t('land.code_ph')}
                autoCapitalize="none" autoCorrect="off" spellCheck={false}
                className="min-h-14 min-w-0 flex-1 rounded-2xl border border-white/20 bg-white/95 px-4 text-base text-neutral-900 placeholder:text-neutral-500 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              />
              <Button type="submit" size="lg" className="shrink-0 max-[399px]:w-full">{t('land.code_go')}</Button>
            </div>
            <p className="mt-2 text-xs text-white/75">{t('land.code_hint')}</p>
          </form>
        </div>
      </section>

      <section aria-labelledby="how">
        <h2 id="how" className="mb-5 text-xl font-extrabold text-fg min-[400px]:text-2xl sm:text-3xl">{t('land.how_title')}</h2>
        <ol className="grid gap-4 sm:grid-cols-3">
          {STEPS.map((s, i) => (
            <li key={s.t} className="relative rounded-xl border border-border bg-surface p-5 shadow-card">
              <span className="absolute right-4 top-3 text-5xl font-extrabold text-primary/10" aria-hidden="true">{i + 1}</span>
              <span className="mb-3 grid size-12 place-items-center rounded-full bg-primary/10 text-primary"><Icon name={s.icon} size={24} /></span>
              <h3 className="text-lg font-bold text-fg">{t(s.t as Key)}</h3>
              <p className="mt-1 text-muted">{t(s.d as Key)}</p>
            </li>
          ))}
        </ol>
      </section>

      <section aria-labelledby="feat">
        <h2 id="feat" className="mb-5 text-xl font-extrabold text-fg min-[400px]:text-2xl sm:text-3xl">{t('land.f_title')}</h2>
        <ul className="grid gap-4 sm:grid-cols-2">
          {FEATURES.map((f) => (
            <li key={f.t} className="flex gap-3 rounded-xl border border-border bg-surface p-4 shadow-card min-[400px]:gap-4 min-[400px]:p-5">
              <span className="grid size-12 shrink-0 place-items-center rounded-full bg-gold/15 text-gold"><Icon name={f.icon} size={24} /></span>
              <div>
                <h3 className="text-lg font-bold text-fg">{t(f.t as Key)}</h3>
                <p className="mt-0.5 text-muted">{t(f.d as Key)}</p>
              </div>
            </li>
          ))}
        </ul>
      </section>

      <section aria-labelledby="join">
        <h2 id="join" className="mb-5 text-xl font-extrabold text-fg min-[400px]:text-2xl sm:text-3xl">{t('land.join_title')}</h2>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="flex flex-col gap-3 rounded-xl bg-primary p-5 text-white min-[400px]:p-6 shadow-card">
            <Icon name="handheart" size={32} />
            <h3 className="text-xl font-bold">{t('land.vol_t')}</h3>
            <p className="flex-1 text-white/85">{t('land.vol_d')}</p>
            <a href="/volunteer" className="block"><Button variant="secondary" size="lg" className="w-full">{t('land.vol_cta')}</Button></a>
          </div>
          <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface p-5 shadow-card min-[400px]:p-6">
            <Icon name="users" size={32} className="text-primary" />
            <h3 className="text-xl font-bold text-fg">{t('land.adm_t')}</h3>
            <p className="flex-1 text-muted">{t('land.adm_d')}</p>
            <a href="/admin" className="block"><Button size="lg" className="w-full">{t('land.adm_cta')}</Button></a>
          </div>
        </div>
      </section>

      <div className="relative isolate pb-4 pt-10"><div className="skyline-fade" aria-hidden="true" /><MyOrderLink /></div>
    </div>
  )
}
