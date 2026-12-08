import { useParams } from '@tanstack/react-router'
import { CampaignPage } from '@/features/buyer/CampaignPage'
export default function CampaignRoute() {
  const { slug } = useParams({ from: '/c/$slug' })
  return <CampaignPage slug={slug} />
}
