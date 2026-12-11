import type { OrderStatus } from '@/lib/types'
import type { PendingBoard, PendingKey, StaffOrder } from '@/lib/authed-types'

export type TabKey = PendingKey | 'packed'
export const TAB_ORDER: readonly TabKey[] = ['paid_not_packed', 'cash_to_verify', 'packed', 'ready_not_collected', 'payment_initiated', 'payout_pending']

/** Server statuses behind each pending-board tab. `packed` is a list-only tab (no server count). */
export const TAB_STATUSES: Record<TabKey, OrderStatus[]> = {
  payment_initiated: ['payment_initiated'],
  paid_not_packed: ['paid', 'cash_verified'],
  packed: ['packed'],
  ready_not_collected: ['ready'],
  cash_to_verify: ['cash_recorded'],
  payout_pending: ['collected', 'delivered'],
}

export interface Action { to: OrderStatus | 'verify'; labelKey: 'st.act_pack' | 'st.act_ready' | 'st.act_collect' | 'st.act_deliver' | 'st.act_verify' }
/** One-tap action for an order in a given status (null = nothing to do). */
export function nextAction(s: OrderStatus, delivery = false): Action | null {
  switch (s) {
    case 'paid': case 'cash_verified': return { to: 'packed', labelKey: 'st.act_pack' }
    case 'packed': return { to: 'ready', labelKey: 'st.act_ready' }
    case 'ready': return delivery ? { to: 'delivered', labelKey: 'st.act_deliver' } : { to: 'collected', labelKey: 'st.act_collect' }
    case 'cash_recorded': return { to: 'verify', labelKey: 'st.act_verify' }
    default: return null
  }
}
const afterVerify: OrderStatus = 'cash_verified'

export function countKey(s: OrderStatus, o?: Pick<StaffOrder, 'payout_id'>): PendingKey | null {
  switch (s) {
    case 'payment_initiated': return 'payment_initiated'
    case 'paid': case 'cash_verified': return 'paid_not_packed'
    case 'ready': return 'ready_not_collected'
    case 'cash_recorded': return 'cash_to_verify'
    case 'collected': case 'delivered': return o?.payout_id ? null : 'payout_pending'
    default: return null
  }
}
/** Optimistic count change for moving `o` via action `a`. */
export function applyCounts(c: PendingBoard, o: StaffOrder, a: Action): PendingBoard {
  const to: OrderStatus = a.to === 'verify' ? afterVerify : a.to
  const next = { ...c }
  const from = countKey(o.status, o), dest = countKey(to, o)
  if (from) next[from] = Math.max(0, next[from] - 1)
  if (dest) next[dest] += 1
  return next
}
export const ZERO: PendingBoard = { payment_initiated: 0, paid_not_packed: 0, ready_not_collected: 0, cash_to_verify: 0, payout_pending: 0 }
