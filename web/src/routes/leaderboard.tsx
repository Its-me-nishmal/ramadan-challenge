import { useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { LeaderboardPage } from '@/features/buyer/LeaderboardPage'

export default function LeaderboardRoute() {
  const { slug } = useParams({ from: '/c/$slug/top' })
  const { kind, period } = useSearch({ from: '/c/$slug/top' })
  const navigate = useNavigate()
  return (
    <LeaderboardPage slug={slug} kind={kind ?? 'vol'} period={period ?? 'all'}
      onFilter={(next) => void navigate({ to: '/c/$slug/top', params: { slug }, search: next, replace: true })} />
  )
}
