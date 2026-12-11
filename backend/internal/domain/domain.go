// Package domain holds storage-agnostic types. FROZEN: see CONTRACT.md.
package domain

import (
	"encoding/json"
	"time"
)

// Paise is an integer amount in paise. Never use floats for money.
type Paise = int64

// FeeOf returns amount*bps/10000 rounded half up.
func FeeOf(amount Paise, bps int64) Paise {
	return (amount*bps + 5000) / 10000
}

type OrderStatus string

const (
	OrderCreated          OrderStatus = "created"
	OrderPaymentInitiated OrderStatus = "payment_initiated"
	OrderPaid             OrderStatus = "paid"
	OrderCashRecorded     OrderStatus = "cash_recorded"
	OrderCashVerified     OrderStatus = "cash_verified"
	OrderPacked           OrderStatus = "packed"
	OrderReady            OrderStatus = "ready"
	OrderCollected        OrderStatus = "collected"
	OrderDelivered        OrderStatus = "delivered"
	OrderPaymentFailed    OrderStatus = "payment_failed"
	OrderCancelled        OrderStatus = "cancelled"
	OrderRefundPending    OrderStatus = "refund_pending"
	OrderRefunded         OrderStatus = "refunded"
	OrderDisputed         OrderStatus = "disputed"
)

type Channel string

const (
	ChannelOnline Channel = "online"
	ChannelCash   Channel = "cash"
)

type LedgerType string

const (
	LedgerSale           LedgerType = "sale"
	LedgerGatewayFee     LedgerType = "gateway_fee"
	LedgerOurFee         LedgerType = "our_fee"
	LedgerRefund         LedgerType = "refund"
	LedgerSupplierPayout LedgerType = "supplier_payout"
	LedgerAdjustment     LedgerType = "adjustment"
)

type CampaignStatus string

const (
	CampaignDraft    CampaignStatus = "draft"
	CampaignApproved CampaignStatus = "approved"
	CampaignLive     CampaignStatus = "live"
	CampaignClosed   CampaignStatus = "closed"
)

type Campaign struct {
	ID                    string         `json:"id" bson:"_id"`
	MahalID               string         `json:"mahal_id" bson:"mahal_id"`
	Slug                  string         `json:"slug" bson:"slug"`
	TitleML               string         `json:"title_ml" bson:"title_ml"`
	TitleEN               string         `json:"title_en" bson:"title_en"`
	StateCode             string         `json:"state_code" bson:"state_code"`
	GoalQty               int            `json:"goal_qty" bson:"goal_qty"`
	StartsAt              time.Time      `json:"starts_at" bson:"starts_at"`
	EndsAt                time.Time      `json:"ends_at" bson:"ends_at"`
	Status                CampaignStatus `json:"status" bson:"status"`
	PickupPoints          []string       `json:"pickup_points" bson:"pickup_points"`
	Board                 BoardSettings  `json:"board" bson:"board"`
	VolunteerRegOpen      bool           `json:"volunteer_reg_open" bson:"volunteer_reg_open"`
	AutoApproveVolunteers bool           `json:"auto_approve_volunteers" bson:"auto_approve_volunteers"`
	Page                  PageSettings   `json:"page" bson:"page"`
	Fulfilment            Fulfilment     `json:"fulfilment" bson:"fulfilment"`
	CreatedAt             time.Time      `json:"created_at" bson:"created_at"`
	UpdatedAt             time.Time      `json:"updated_at" bson:"updated_at"`
}

// Fulfilment is the mahal admin's order-flow setup for a campaign.
// AutoPack: a sold order moves to "packed" by itself. AutoReady: it also moves on to "ready" (implies packing first).
// Delivery: orders are delivered instead of picked up; the buyer may leave a delivery name/address
// (optional unless AddressRequired) and no pickup point is asked.
type Fulfilment struct {
	AutoPack        bool `json:"auto_pack" bson:"auto_pack"`
	AutoReady       bool `json:"auto_ready" bson:"auto_ready"`
	Delivery        bool `json:"delivery" bson:"delivery"`
	AddressRequired bool `json:"address_required" bson:"address_required"`
}

// PageSettings is the mahal admin's small customisation of the public campaign page.
// All fields are optional plain text (rendered escaped); zero value = default page.
type PageSettings struct {
	AboutML  string `json:"about_ml" bson:"about_ml,omitempty"`
	AboutEN  string `json:"about_en" bson:"about_en,omitempty"`
	NoticeML string `json:"notice_ml" bson:"notice_ml,omitempty"`
	NoticeEN string `json:"notice_en" bson:"notice_en,omitempty"`
	Accent   string `json:"accent" bson:"accent,omitempty"` // "" (default) or one of PageAccents
}

const (
	PageAboutMax  = 400
	PageNoticeMax = 140
)

// PageAccents is the allow-list of accent presets (keys mirrored in the web app).
var PageAccents = map[string]bool{"emerald": true, "teal": true, "blue": true, "plum": true, "maroon": true}

// BoardSettings controls the public leaderboards. Zero value (old documents without a
// "board" field) means: enabled, volunteers shown, buyers hidden. Flags are stored
// inverted where the default is "on" so that missing fields keep old campaigns enabled.
type BoardSettings struct {
	Disabled         bool     `bson:"disabled"`
	HideVolunteers   bool     `bson:"hide_volunteers"`
	ShowBuyers       bool     `bson:"show_buyers"`
	HiddenVolunteers []string `bson:"hidden_volunteers,omitempty"`
}

func (b BoardSettings) Enabled() bool        { return !b.Disabled }
func (b BoardSettings) ShowVolunteers() bool { return !b.HideVolunteers }
func (b BoardSettings) IsHidden(id string) bool {
	for _, h := range b.HiddenVolunteers {
		if h == id {
			return true
		}
	}
	return false
}

// MarshalJSON is the PUBLIC shape: hidden volunteer ids are never exposed here.
func (b BoardSettings) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Enabled        bool `json:"enabled"`
		ShowVolunteers bool `json:"show_volunteers"`
		ShowBuyers     bool `json:"show_buyers"`
	}{b.Enabled(), b.ShowVolunteers(), b.ShowBuyers})
}

type Product struct {
	ID                 string `json:"id" bson:"_id"`
	CampaignID         string `json:"campaign_id" bson:"campaign_id"`
	SKU                string `json:"sku" bson:"sku"`
	NameML             string `json:"name_ml" bson:"name_ml"`
	NameEN             string `json:"name_en" bson:"name_en"`
	ImageURL           string `json:"image_url,omitempty" bson:"image_url,omitempty"`
	PricePaise         Paise  `json:"price_paise" bson:"price_paise"`
	SupplierPricePaise Paise  `json:"-" bson:"supplier_price_paise"` // price minus our fee, informational
	StockLimit         int    `json:"stock_limit" bson:"stock_limit"`
	StockReserved      int    `json:"-" bson:"stock_reserved"`
	StockSold          int    `json:"-" bson:"stock_sold"`
	Active             bool   `json:"active" bson:"active"`
	ApprovalStatus     string `json:"approval_status,omitempty" bson:"approval_status,omitempty"`
	PendingPricePaise  *Paise `json:"pending_price_paise,omitempty" bson:"pending_price_paise,omitempty"`
}

// IsSellable reports whether buyers/volunteers can order this product.
func (p *Product) IsSellable() bool {
	return p.Active && (p.ApprovalStatus == "" || p.ApprovalStatus == "approved")
}

type Buyer struct {
	Name     string `json:"name" bson:"name"`
	Phone    string `json:"phone" bson:"phone"`
	ShowName bool   `json:"show_name" bson:"show_name"`
}

type Order struct {
	ID              string      `json:"id" bson:"_id"`
	CampaignID      string      `json:"campaign_id" bson:"campaign_id"`
	MahalID         string      `json:"mahal_id" bson:"mahal_id"`
	ProductID       string      `json:"product_id" bson:"product_id"`
	Qty             int         `json:"qty" bson:"qty"`
	AmountPaise     Paise       `json:"amount_paise" bson:"amount_paise"`
	Buyer           Buyer       `json:"buyer" bson:"buyer"`
	VolunteerID     string      `json:"volunteer_id,omitempty" bson:"volunteer_id,omitempty"`
	Channel         Channel     `json:"channel" bson:"channel"`
	PickupPoint     string      `json:"pickup_point" bson:"pickup_point"`
	Delivery        bool        `json:"delivery,omitempty" bson:"delivery,omitempty"` // fulfilled by delivery (campaign mode at order time)
	DeliveryName    string      `json:"delivery_name,omitempty" bson:"delivery_name,omitempty"`
	DeliveryAddress string      `json:"delivery_address,omitempty" bson:"delivery_address,omitempty"`
	DeliveryState   string      `json:"delivery_state" bson:"delivery_state"`
	Status          OrderStatus `json:"status" bson:"status"`
	TrackTokenHash  string      `json:"-" bson:"track_token_hash"`
	IdempotencyKey  string      `json:"-" bson:"idempotency_key,omitempty"`
	ReceiptNo       string      `json:"receipt_no,omitempty" bson:"receipt_no,omitempty"`
	PayoutID        string      `json:"payout_id,omitempty" bson:"payout_id,omitempty"`
	CollectedAt     *time.Time  `json:"collected_at,omitempty" bson:"collected_at,omitempty"`
	CreatedAt       time.Time   `json:"created_at" bson:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at" bson:"updated_at"`
}

type PaymentStatus string

const (
	PaymentInitiated PaymentStatus = "initiated"
	PaymentSuccess   PaymentStatus = "success"
	PaymentFailed    PaymentStatus = "failed"
	PaymentRefunded  PaymentStatus = "refunded"
	PaymentDisputed  PaymentStatus = "disputed"
)

type Payment struct {
	ID          string          `json:"id" bson:"_id"`
	OrderID     string          `json:"order_id" bson:"order_id"`
	MahalID     string          `json:"mahal_id,omitempty" bson:"mahal_id,omitempty"`
	CampaignID  string          `json:"campaign_id,omitempty" bson:"campaign_id,omitempty"`
	TxnID       string          `json:"txnid" bson:"txnid"` // unique, prefix RC-
	PayURef     string          `json:"payu_ref" bson:"payu_ref"`
	AmountPaise Paise           `json:"amount_paise" bson:"amount_paise"`
	Status      PaymentStatus   `json:"status" bson:"status"`
	EventsSeen  []string        `json:"-" bson:"events_seen"`
	Detail      *PaymentDetails `json:"-" bson:"detail,omitempty"` // never serialised by accident; exposed only via collections
	CreatedAt   time.Time       `json:"created_at" bson:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at" bson:"updated_at"`
}

// LedgerEntry is append-only. AmountPaise is signed.
type LedgerEntry struct {
	ID          string     `json:"id" bson:"_id"`
	Type        LedgerType `json:"type" bson:"type"`
	CampaignID  string     `json:"campaign_id" bson:"campaign_id"`
	MahalID     string     `json:"mahal_id" bson:"mahal_id"`
	OrderID     string     `json:"order_id,omitempty" bson:"order_id,omitempty"`
	AmountPaise Paise      `json:"amount_paise" bson:"amount_paise"`
	Ref         string     `json:"ref,omitempty" bson:"ref,omitempty"`
	CreatedAt   time.Time  `json:"created_at" bson:"created_at"`
}

type Volunteer struct {
	ID          string    `json:"id" bson:"_id"`
	CampaignID  string    `json:"campaign_id" bson:"campaign_id"`
	Name        string    `json:"name" bson:"name"`
	Phone       string    `json:"phone" bson:"phone"`
	RefCode     string    `json:"ref_code" bson:"ref_code"` // unique
	FirebaseUID string    `json:"-" bson:"firebase_uid"`
	Status      string    `json:"status" bson:"status"`
	CreatedAt   time.Time `json:"created_at" bson:"created_at"`
}

type CashEntry struct {
	ID          string     `json:"id" bson:"_id"`
	OrderID     string     `json:"order_id" bson:"order_id"`
	VolunteerID string     `json:"volunteer_id" bson:"volunteer_id"`
	AmountPaise Paise      `json:"amount_paise" bson:"amount_paise"`
	ReceiptNo   string     `json:"receipt_no" bson:"receipt_no"`
	ClientTS    time.Time  `json:"client_ts" bson:"client_ts"`
	VerifiedBy  string     `json:"verified_by,omitempty" bson:"verified_by,omitempty"`
	VerifiedAt  *time.Time `json:"verified_at,omitempty" bson:"verified_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at" bson:"created_at"`
}

type SupplierPayout struct {
	ID           string    `json:"id" bson:"_id"`
	MahalID      string    `json:"mahal_id" bson:"mahal_id"`
	CampaignID   string    `json:"campaign_id" bson:"campaign_id"`
	OrderIDs     []string  `json:"order_ids" bson:"order_ids"`
	GrossPaise   Paise     `json:"gross_paise" bson:"gross_paise"`
	OurFeePaise  Paise     `json:"our_fee_paise" bson:"our_fee_paise"`
	CashNetPaise Paise     `json:"cash_net_paise" bson:"cash_net_paise"` // cash collected by mahal netted out
	PayoutPaise  Paise     `json:"payout_paise" bson:"payout_paise"`
	UTR          string    `json:"utr" bson:"utr"`
	PaidAt       time.Time `json:"paid_at" bson:"paid_at"`
	CreatedAt    time.Time `json:"created_at" bson:"created_at"`
}

type AuditLog struct {
	ID     string          `json:"id" bson:"_id"`
	Actor  string          `json:"actor" bson:"actor"`
	Action string          `json:"action" bson:"action"`
	Entity string          `json:"entity" bson:"entity"`
	Before json.RawMessage `json:"before,omitempty" bson:"before,omitempty"`
	After  json.RawMessage `json:"after,omitempty" bson:"after,omitempty"`
	At     time.Time       `json:"at" bson:"at"`
}

// MahalRef / AdminRef are read-only projections of MahalFlow data.
type MahalRef struct {
	ID         string `json:"id" bson:"_id"`
	Name       string `json:"name" bson:"name"`
	City       string `json:"city,omitempty" bson:"city,omitempty"`
	State      string `json:"state,omitempty" bson:"state,omitempty"`
	AdminPhone string `json:"admin_phone,omitempty" bson:"admin_phone,omitempty"`
	AdminName  string `json:"admin_name,omitempty" bson:"admin_name,omitempty"`
	Approved   bool   `json:"approved" bson:"approved"`
}

type AdminRef struct {
	FirebaseUID string `json:"firebase_uid"`
	MahalID     string `json:"mahal_id"`
	Name        string `json:"name"`
}

// Event is an SSE event. ID is monotonic per scope.
type Event struct {
	ID   int64           `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// PaymentDetails is what the gateway told us about HOW a payment was made. The payer UPI ID is
// stored in full (super admin may see it); mahal-admin responses must mask it (payments.MaskVPA).
// Card numbers are never available in full: PayU sends them already masked.
type PaymentDetails struct {
	Method        string    `json:"method" bson:"method"`                                     // upi_qr | upi_intent | upi_collect | upi | card | netbanking | wallet | emi | other
	Mode          string    `json:"mode,omitempty" bson:"mode,omitempty"`                     // PayU "mode": UPI, CC, DC, NB, ...
	BankCode      string    `json:"bank_code,omitempty" bson:"bank_code,omitempty"`           // PayU "bankcode": INTENT, UPI, HDFB, ...
	PGType        string    `json:"pg_type,omitempty" bson:"pg_type,omitempty"`               // PayU "PG_TYPE": UPI-PG, CC-PG, ...
	Source        string    `json:"source,omitempty" bson:"source,omitempty"`                 // PayU "field8" (e.g. QR) for UPI
	BankRef       string    `json:"bank_ref,omitempty" bson:"bank_ref,omitempty"`             // bank reference number (UTR/RRN)
	PayerVPA      string    `json:"payer_vpa,omitempty" bson:"payer_vpa,omitempty"`           // full UPI ID as sent by PayU
	CardMask      string    `json:"card_mask,omitempty" bson:"card_mask,omitempty"`           // as sent by PayU (already masked)
	UnmappedState string    `json:"gateway_status,omitempty" bson:"gateway_status,omitempty"` // PayU "unmappedstatus": captured, failed, ...
	ErrorCode     string    `json:"error_code,omitempty" bson:"error_code,omitempty"`
	ErrorMessage  string    `json:"error_message,omitempty" bson:"error_message,omitempty"`
	PaidAt        time.Time `json:"paid_at,omitempty" bson:"paid_at,omitempty"`
}
