import { useSearch } from '@tanstack/react-router'
import { PosterGenerator } from '@/features/poster/PosterGenerator'
export default function PosterRoute() {
  const { name, link, url } = useSearch({ from: '/poster' })
  return <PosterGenerator defaultName={name ?? ''} defaultLink={link ?? url ?? ''} />
}
