/** Wire types mirrored from CONTRACT.md sections 4 and 5. Money is int paise. */
export interface PickupPoint { id: string; name_ml: string; name_en: string }
export interface PageSettings { about_ml?: string; about_en?: string; notice_ml?: string; notice_en?: string; accent?: string }
export interface PublicFulfilment { delivery?: boolean; address_required?: boolean }
export interface Campaign {
  id: string
  slug: string
  title_ml: string
  title_en: string
  mahal_name: string
  mahal_verified?: boolean
  goal_qty: number
  pickup_points: PickupPoint[]
  refund_note_ml?: string
  refund_note_en?: string
  ends_at?: string
  volunteer_reg_open?: boolean
  page?: PageSettings
  fulfilment?: PublicFulfilment
  board?: BoardFlags
}
export interface Product {
  id: string
  name_ml: string
  name_en: string
  image_url?: string
  desc_ml?: string
  desc_en?: string
  price_paise: number
  stock_left: number
}
export interface BoardFlags { enabled: boolean; show_volunteers: boolean; show_buyers: boolean }
export interface LeaderPage { rows: LeaderRow[]; total: number; page: number; pages: number; limit: number }
export interface LeaderRow { rank: number; name: string; packs: number }
export interface Sale { first_name: string | null; qty: number; product_id: string; area: string | null; at: string }
export interface CampaignSnapshot {
  campaign: Campaign
  products: Product[]
  total_paise: number
  packs_sold: number
  goal_qty: number
  leaderboard: LeaderRow[]
  leaderboard_today: LeaderRow[]
  top_buyers: LeaderRow[]
  top_buyers_today: LeaderRow[]
  recent: Sale[]
}

export type OrderStatus =
  | 'created' | 'payment_initiated' | 'payment_failed' | 'cancelled'
  | 'paid' | 'packed' | 'ready' | 'collected' | 'delivered'
  | 'refund_pending' | 'refunded' | 'disputed'
  | 'cash_recorded' | 'cash_verified'

export interface OrderView {
  id: string
  status: OrderStatus
  items: { product_id: string; name_ml: string; name_en: string; qty: number; price_paise: number }[]
  amount_paise: number
  pickup_point: string
  delivery?: boolean
  delivery_name?: string
  delivery_address?: string
  campaign_slug?: string
  buyer_name?: string
  receipt_no?: string | null
  receipt_url?: string | null
  /** optional ISO time the pack can be collected */
  pickup_at?: string | null
  created_at?: string
  updated_at?: string
}

export interface CreateOrderBody {
  campaign_slug: string
  product_id: string
  qty: number
  buyer_name: string
  buyer_phone: string
  pickup_point: string
  delivery_name?: string
  delivery_address?: string
  volunteer_ref?: string
  show_name?: boolean
}
export interface CreateOrderResult {
  order_id: string
  track_token: string
  payu: { action_url: string; fields: Record<string, string> }
}
export interface RefInfo { campaign_slug: string; volunteer_name: string }

/** SSE payloads */
export type CampaignEvent =
  | { type: 'snapshot'; data: Omit<CampaignSnapshot, 'campaign'> & { campaign?: Campaign } }
  | { type: 'total'; data: { total_paise: number; packs_sold: number; delta_paise: number } }
  | { type: 'sale'; data: Sale }
  | { type: 'stock'; data: { product_id: string; stock_left: number } }
  | { type: 'leaderboard'; data: { rows: LeaderRow[]; today_rows?: LeaderRow[]; buyers?: LeaderRow[]; buyers_today?: LeaderRow[] } }
  | { type: 'milestone'; data: { kind: 'percent' | 'packs'; value: number } }
export const CAMPAIGN_EVENTS = ['snapshot', 'total', 'sale', 'stock', 'leaderboard', 'milestone'] as const
export const ORDER_EVENTS = ['status', 'receipt', 'snapshot'] as const
