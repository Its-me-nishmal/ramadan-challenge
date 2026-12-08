import { Link, useParams } from '@tanstack/react-router'
import { useI18n, type Key } from '@/lib/i18n'
const DOCS = ['refund', 'privacy', 'terms'] as const
export default function Legal() {
  const { doc } = useParams({ from: '/legal/$doc' })
  const { t } = useI18n()
  const known = (DOCS as readonly string[]).includes(doc)
  const key = (known ? `legal.${doc}` : 'common.not_found') as Key
  return (
    <div className="space-y-4 pt-6">
      <h1 className="text-2xl font-semibold">{t(key)}</h1>
      <p className="text-muted">{t('legal.placeholder')}</p>
      <nav className="flex flex-wrap gap-4 text-sm text-muted">
        {DOCS.filter((d) => d !== doc).map((d) => <Link key={d} to="/legal/$doc" params={{ doc: d }} className="underline-offset-2 hover:underline">{t(`legal.${d}` as Key)}</Link>)}
      </nav>
    </div>
  )
}
