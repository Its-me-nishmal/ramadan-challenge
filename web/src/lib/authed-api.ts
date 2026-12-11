import { API_BASE, ApiError, apiRequest } from './api'
import { getAuthMaterial } from '@/features/auth/store'
import type {
  AdminProductUpdateInput, AdminVolunteer, AdminVolunteersView, AuditRow, AuthMe, BoardAdminView, BoardSettings, CampaignInput, CashOrderBody,
  CreateMahalInput, GstMeter, Mahal, OtpSendResult, OtpVerifyResult, Payout, PayoutPreview, PendingBoard, PendingProductView, ProductInput,
  CollectionsQuery, CollectionsView, FulfilmentSettings, StaffCampaign, StaffOrder, StaffProduct, UpdateMahalInput, Volunteer, VolunteerMe, VolunteerSettings,
} from './authed-types'
import type { PageSettings } from './types'

type Init = { method?: string; body?: unknown; idem?: string }

/** Authed JSON request: bearer token (Firebase) or X-Dev-* headers (dev auth). One forced-refresh retry on 401. */
export async function authedRequest<T>(path: string, init: Init = {}): Promise<T> {
  const run = async (force: boolean) => {
    const a = await getAuthMaterial(force)
    return apiRequest<T>(path, {
      method: init.method, idem: init.idem, token: a.token ?? undefined, headers: a.headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
    })
  }
  try { return await run(false) }
  catch (e) {
    if (e instanceof ApiError && e.status === 401) return run(true)
    throw e
  }
}

/** Fetch an authed HTML document and open it in a new tab via a blob URL (works when a bearer token is required). */
export async function openAuthedDocument(path: string): Promise<void> {
  const win = window.open('', '_blank') // open synchronously so popup blockers allow it
  try {
    const a = await getAuthMaterial(false)
    const h = new Headers(a.headers)
    if (a.token) h.set('Authorization', `Bearer ${a.token}`)
    const res = await fetch(`${API_BASE}/v1${path}`, { headers: h })
    if (!res.ok) throw new ApiError(res.status, 'http_' + res.status, res.statusText)
    const url = URL.createObjectURL(new Blob([await res.text()], { type: 'text/html' }))
    if (win) win.location.href = url; else window.open(url, '_blank')
    setTimeout(() => URL.revokeObjectURL(url), 120_000)
  } catch (e) { win?.close(); throw e }
}

/** Fetch an authed file and save it through a temporary download link. */
export async function downloadAuthedFile(path: string, filename: string): Promise<void> {
  const a = await getAuthMaterial(false)
  const h = new Headers(a.headers)
  if (a.token) h.set('Authorization', `Bearer ${a.token}`)
  const res = await fetch(`${API_BASE}/v1${path}`, { headers: h })
  if (!res.ok) throw new ApiError(res.status, 'http_' + res.status, res.statusText)
  const url = URL.createObjectURL(await res.blob())
  const el = document.createElement('a')
  el.href = url; el.download = filename; document.body.appendChild(el); el.click(); el.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

const q = (o: Record<string, string | undefined>) => {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(o)) if (v) p.set(k, v)
  const s = p.toString()
  return s ? `?${s}` : ''
}
const j = (method: string, body: unknown) => ({ method, body })

function normBoard(r: BoardAdminView): BoardAdminView {
  const s = r?.settings
  return {
    settings: { enabled: s?.enabled !== false, show_volunteers: s?.show_volunteers !== false, show_buyers: s?.show_buyers !== false, hidden_volunteer_ids: Array.isArray(s?.hidden_volunteer_ids) ? s.hidden_volunteer_ids : [] },
    volunteers: Array.isArray(r?.volunteers) ? r.volunteers : [],
    buyers: Array.isArray(r?.buyers) ? r.buyers : [],
  }
}

export const authed = {
  auth: {
    sendOtp: (phone: string) => apiRequest<OtpSendResult>('/auth/otp/send', { method: 'POST', body: JSON.stringify({ phone }) }),
    verifyOtp: (phone: string, otp: string) => apiRequest<OtpVerifyResult>('/auth/otp/verify', { method: 'POST', body: JSON.stringify({ phone, otp }) }),
    me: () => authedRequest<AuthMe>('/auth/me'),
  },
  volunteer: {
    register: (campaign_slug: string, name: string, phone?: string) => authedRequest<Volunteer>('/volunteers/register', j('POST', phone ? { campaign_slug, name, phone } : { campaign_slug, name })),
    me: () => authedRequest<VolunteerMe>('/volunteers/me'),
    cashOrder: (b: CashOrderBody, idem: string) => authedRequest<StaffOrder>('/cash-orders', { ...j('POST', b), idem }),
  },
  admin: {
    campaigns: () => authedRequest<StaffCampaign[]>('/admin/campaigns'),
    orders: (campaign_id: string, status: string[]) => authedRequest<StaffOrder[]>(`/admin/orders${q({ campaign_id, status: status.join(',') })}`),
    pending: (campaign_id: string) => authedRequest<PendingBoard>(`/admin/pending${q({ campaign_id })}`),
    transition: (id: string, to: string) => authedRequest<StaffOrder>(`/admin/orders/${encodeURIComponent(id)}/transition`, j('POST', { to })),
    verifyCash: (id: string) => authedRequest<{ ok: boolean }>(`/admin/cash/${encodeURIComponent(id)}/verify`, j('POST', {})),
    board: (cid: string) => authedRequest<BoardAdminView>(`/admin/campaigns/${encodeURIComponent(cid)}/board`).then(normBoard),
    saveBoard: (cid: string, b: BoardSettings) => authedRequest<unknown>(`/admin/campaigns/${encodeURIComponent(cid)}/board`, j('PUT', b)),
    fulfilment: (campId: string) => authedRequest<FulfilmentSettings>(`/admin/campaigns/${encodeURIComponent(campId)}/fulfilment`),
    saveFulfilment: (campId: string, b: FulfilmentSettings) => authedRequest<FulfilmentSettings & { swept: number }>(`/admin/campaigns/${encodeURIComponent(campId)}/fulfilment`, j('PUT', b)),
    page: (campId: string) => authedRequest<PageSettings>(`/admin/campaigns/${encodeURIComponent(campId)}/page`),
    savePage: (campId: string, b: PageSettings) => authedRequest<PageSettings>(`/admin/campaigns/${encodeURIComponent(campId)}/page`, j('PUT', b)),
    volunteers: (campId: string) => authedRequest<AdminVolunteersView>(`/admin/campaigns/${encodeURIComponent(campId)}/volunteers`),
    setVolunteerSettings: (campId: string, b: VolunteerSettings) => authedRequest<VolunteerSettings>(`/admin/campaigns/${encodeURIComponent(campId)}/volunteer-settings`, j('PUT', b)),
    addVolunteer: (campId: string, b: { name: string; phone: string }) => authedRequest<AdminVolunteer>(`/admin/campaigns/${encodeURIComponent(campId)}/volunteers`, j('POST', b)),
    setVolunteerStatus: (volId: string, status: 'active' | 'rejected') => authedRequest<AdminVolunteer>(`/admin/volunteers/${encodeURIComponent(volId)}/status`, j('POST', { status })),
    products: (campId: string) => authedRequest<StaffProduct[]>(`/admin/campaigns/${encodeURIComponent(campId)}/products`),
    proposeProduct: (campId: string, b: ProductInput) => authedRequest<StaffProduct>(`/admin/campaigns/${encodeURIComponent(campId)}/products`, j('POST', b)),
    updateProduct: (id: string, b: AdminProductUpdateInput) => authedRequest<StaffProduct>(`/admin/products/${encodeURIComponent(id)}`, j('PUT', b)),
    collections: (f: CollectionsQuery) => authedRequest<CollectionsView>(`/admin/collections${q({ ...f })}`),
    downloadCollections: (f: CollectionsQuery) => downloadAuthedFile(`/admin/collections${q({ ...f, format: 'csv' })}`, 'collections.csv'),
    payouts: () => authedRequest<Payout[]>('/admin/payouts'),
    openStatement: (id: string) => openAuthedDocument(`/admin/payouts/${encodeURIComponent(id)}/statement`),
  },
  super: {
    mahals: () => authedRequest<Mahal[] | { mahals: Mahal[] }>('/super/mahals').then((r) => (Array.isArray(r) ? r : r?.mahals ?? [])),
    createMahal: (b: CreateMahalInput) => authedRequest<Mahal>('/super/mahals', j('POST', b)),
    updateMahal: (id: string, patch: UpdateMahalInput) => authedRequest<Mahal>(`/super/mahals/${encodeURIComponent(id)}`, j('PATCH', patch)),
    campaigns: () => authedRequest<StaffCampaign[]>('/super/campaigns'),
    createCampaign: (b: CampaignInput) => authedRequest<StaffCampaign>('/super/campaigns', j('POST', b)),
    updateCampaign: (id: string, b: CampaignInput) => authedRequest<StaffCampaign>(`/super/campaigns/${encodeURIComponent(id)}`, j('PUT', b)),
    products: (cid: string) => authedRequest<StaffProduct[]>(`/super/campaigns/${encodeURIComponent(cid)}/products`),
    createProduct: (cid: string, b: ProductInput) => authedRequest<StaffProduct>(`/super/campaigns/${encodeURIComponent(cid)}/products`, j('POST', b)),
    updateProduct: (id: string, b: ProductInput) => authedRequest<StaffProduct>(`/super/products/${encodeURIComponent(id)}`, j('PUT', b)),
    pendingProducts: () => authedRequest<PendingProductView[]>('/super/products/pending'),
    approveProduct: (id: string, action: 'approve' | 'reject') => authedRequest<StaffProduct>(`/super/products/${encodeURIComponent(id)}/approve`, j('POST', { action })),
    approveMahal: (id: string) => authedRequest<{ mahal_id: string; campaigns_approved: string[] }>(`/super/mahals/${encodeURIComponent(id)}/approve`, j('POST', {})),
    gst: () => authedRequest<GstMeter>('/super/gst-meter'),
    payoutPreview: (mahal_id: string, campaign_id: string) => authedRequest<PayoutPreview>(`/super/payouts/preview${q({ mahal_id, campaign_id })}`),
    createPayout: (b: { mahal_id: string; campaign_id: string; utr: string; order_ids: string[] }) => authedRequest<Payout>('/super/payouts', j('POST', b)),
    collections: (f: CollectionsQuery) => authedRequest<CollectionsView>(`/super/collections${q({ ...f })}`),
    downloadCollections: (f: CollectionsQuery) => downloadAuthedFile(`/super/collections${q({ ...f, format: 'csv' })}`, 'collections.csv'),
    audit: (limit = 100) => authedRequest<AuditRow[]>(`/super/audit?limit=${limit}`),
  },
}
