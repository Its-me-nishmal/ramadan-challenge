/** Staff-side wire types (volunteer / mahal admin / super). Mirrors backend domain JSON. Money is int paise. */
import type { OrderStatus } from './types'

export type StaffRole = 'volunteer' | 'mahal_admin' | 'super'

export interface AuthMe {
  role: StaffRole | null
  phone: string
  mahal_id?: string
  mahal_name?: string
  volunteer?: { id: string; name: string; ref_code: string; status: string }
}
export interface OtpSendResult { ok: boolean; dev_otp?: string }
export interface OtpVerifyResult {
  ok: boolean
  phone: string
  role?: StaffRole | null
  mahal_id?: string
  mahal_name?: string
  volunteer?: { id: string; name: string; ref_code: string; status: string }
}

export interface Volunteer { id: string; campaign_id: string; name: string; phone: string; ref_code: string; status: string; created_at: string }
export interface VolunteerMe { volunteer: Volunteer; rank: number; packs: number; amount_paise: number; orders: number; cash_pending: number; campaign_slug?: string }
export interface VolunteerSettings { volunteer_reg_open: boolean; auto_approve_volunteers: boolean }
export interface AdminVolunteer extends Volunteer { packs?: number }
export interface AdminVolunteersView { settings: VolunteerSettings; volunteers: AdminVolunteer[] }

export interface Mahal {
  id: string
  name: string
  city: string
  state: string
  admin_phone?: string
  admin_name?: string
  approved?: boolean
  created_at?: string
  updated_at?: string
}
export interface CreateMahalInput { name: string; city: string; state: string; admin_phone: string; admin_name: string }
export interface UpdateMahalInput { name?: string; city?: string; state?: string; admin_phone?: string; admin_name?: string; approved?: boolean }

export interface CashOrderBody { product_id: string; qty: number; buyer_name: string; buyer_phone: string; amount_paise: number; client_ts: string }

export interface StaffOrder {
  id: string
  campaign_id: string
  mahal_id?: string
  product_id: string
  qty: number
  amount_paise: number
  buyer: { name: string; phone: string; show_name?: boolean }
  volunteer_id?: string
  channel: 'online' | 'cash'
  pickup_point: string
  delivery?: boolean
  delivery_name?: string
  delivery_address?: string
  status: OrderStatus
  receipt_no?: string
  payout_id?: string
  collected_at?: string | null
  created_at: string
  updated_at: string
}

export interface PendingBoard { payment_initiated: number; paid_not_packed: number; ready_not_collected: number; cash_to_verify: number; payout_pending: number }
export type PendingKey = keyof PendingBoard
export const PENDING_KEYS: readonly PendingKey[] = ['payment_initiated', 'paid_not_packed', 'ready_not_collected', 'cash_to_verify', 'payout_pending']

export type CampaignStatus = 'draft' | 'approved' | 'live' | 'closed'
export interface StaffCampaign {
  id: string; mahal_id: string; slug: string; title_ml: string; title_en: string; state_code: string; goal_qty: number
  starts_at: string; ends_at: string; status: CampaignStatus; pickup_points: string[]; created_at?: string; updated_at?: string
  fulfilment?: FulfilmentSettings
}
export interface FulfilmentSettings { auto_pack: boolean; auto_ready: boolean; delivery: boolean; address_required: boolean }
export interface CampaignInput {
  mahal_id?: string; slug: string; title_ml: string; title_en: string; state_code?: string; goal_qty: number
  starts_at?: string; ends_at?: string; status?: CampaignStatus; pickup_points: string[]
}
export interface StaffProduct {
  id: string; campaign_id: string; sku: string; name_ml: string; name_en: string; image_url?: string
  price_paise: number; stock_limit: number; active: boolean
  approval_status?: 'approved' | 'pending' | 'rejected'; pending_price_paise?: number
}
export interface ProductInput { sku: string; name_ml: string; name_en: string; image_url?: string; price_paise: number; stock_limit: number; active?: boolean }
export interface AdminProductUpdateInput { price_paise?: number; stock_limit?: number; active?: boolean }
export interface PendingProductView extends StaffProduct { campaign_slug: string; campaign_title_en: string; campaign_title_ml: string; mahal_id: string }

export interface Payout {
  id: string; mahal_id: string; campaign_id: string; order_ids: string[]; gross_paise: number; our_fee_paise: number
  cash_net_paise: number; payout_paise: number; utr: string; paid_at: string; created_at: string
}
export interface PayoutPreview { order_ids: string[]; gross_paise: number; our_fee_paise: number; cash_net_paise: number; payout_paise: number }
export interface GstMeter { fy: string; total_paise: number; threshold_paise: number; pct: number; level: 'ok' | 'warn' | 'danger' }
export interface AuditRow { id: string; actor: string; action: string; entity: string; before?: unknown; after?: unknown; at: string }

/** SSE */
export const VOLUNTEER_EVENTS = ['my_sale', 'rank', 'cash_state'] as const
export const ADMIN_EVENTS = ['pending_counts', 'order', 'alert'] as const
export const SUPER_EVENTS = ['gst_meter', 'campaign_totals'] as const

export interface BoardSettings { enabled: boolean; show_volunteers: boolean; show_buyers: boolean; hidden_volunteer_ids: string[] }
export interface BoardAdminView {
  settings: BoardSettings
  volunteers: { id: string; name: string; packs: number; packs_today: number; hidden: boolean }[]
  buyers: { name: string; packs: number; packs_today: number; shown: boolean }[]
}

export interface CollectionRow {
  at: string; order_id: string; receipt_no?: string; mahal_id: string; mahal_name: string; campaign_id: string; campaign_slug: string
  channel: 'online' | 'cash'; status: string; buyer_name: string; volunteer_id?: string; qty: number; amount_paise: number; fee_paise: number
  txnid?: string; payu_ref?: string; payment_status?: string; payout_id?: string
  method: string; mode?: string; bank_code?: string; source?: string; bank_ref?: string; payer_vpa?: string; paid_at?: string
}
export interface CollectionTotals {
  orders: number; qty: number; gross_paise: number; online_paise: number; cash_paise: number; fee_paise: number; paid_out_paise: number; payable_paise: number
}
export interface CollectionsView { totals: CollectionTotals; by_mahal: Array<CollectionTotals & { mahal_id: string; mahal_name: string }>; rows: CollectionRow[] }
export interface CollectionsQuery { mahal_id?: string; campaign_id?: string; channel?: string; method?: string; from?: string; to?: string }
