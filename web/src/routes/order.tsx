import { useEffect } from 'react'
import { useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { OrderPage } from '@/features/buyer/OrderPage'
import { tokenFor } from '@/lib/orderTokens'

export default function OrderRoute() {
  const { orderId } = useParams({ from: '/o/$orderId' })
  const { t } = useSearch({ from: '/o/$orderId' })
  const navigate = useNavigate()
  const stored = t ? undefined : tokenFor(orderId)
  // restore ?t= into the URL (replace: no history entry) so the link is shareable again
  useEffect(() => { if (stored) void navigate({ to: '/o/$orderId', params: { orderId }, search: { t: stored }, replace: true }) }, [stored, orderId, navigate])
  return <OrderPage orderId={orderId} token={t ?? stored} />
}
