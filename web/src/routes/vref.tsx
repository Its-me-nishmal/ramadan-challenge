import { Link, useParams, useSearch } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { CampaignPage } from '@/features/buyer/CampaignPage'
import { CampaignSkeleton } from '@/features/buyer/LiveBits'
import { Button, Icon } from '@/ui'
import { useI18n } from '@/lib/i18n'

/** Volunteer-attributed campaign page. Slug comes from GET /v1/refs/{ref} (contract addition) or ?c=<slug>. */
export default function VolunteerRefRoute() {
  const { ref } = useParams({ from: '/v/$ref' })
  const { c } = useSearch({ from: '/v/$ref' })
  const { t } = useI18n()
  const q = useQuery({ queryKey: ['ref', ref], queryFn: () => api.ref(ref), retry: false })
  if (q.isError) {
    const fallbackSlug = c ?? (import.meta.env.VITE_DEFAULT_SLUG as string | undefined)
    return (
      <div className="space-y-4 py-24 text-center">
        <Icon name="alert" size={28} className="mx-auto text-muted" />
        <p className="text-muted">{t('ref.invalid')}</p>
        {fallbackSlug ? (
          <Link to="/c/$slug" params={{ slug: fallbackSlug }}>
            <Button variant="secondary">{t('ref.open_campaign')}</Button>
          </Link>
        ) : (
          <Link to="/">
            <Button variant="secondary">{t('ord.to_home')}</Button>
          </Link>
        )}
      </div>
    )
  }
  if (q.isLoading) return <CampaignSkeleton />
  const slug = q.data?.campaign_slug ?? c // the ref knows its campaign; ?c= is only a hint (old links carry a stale one)
  if (!slug) return q.isLoading ? <CampaignSkeleton /> : <p className="py-24 text-center text-muted">{t('camp.not_found')}</p>
  return <CampaignPage slug={slug} refCode={ref} volunteerName={q.data?.volunteer_name} />
}
