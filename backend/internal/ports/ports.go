// Package ports defines the interfaces between layers. FROZEN: see CONTRACT.md.
// Agents may ADD new interfaces/methods in a separate file named ports_ext_<agent>.go and must report it.
package ports

import (
	"context"
	"errors"
	"time"

	"ramadanchallenge/internal/domain"
)

var (
	ErrNotFound    = errors.New("not found")
	ErrConflict    = errors.New("conflict")
	ErrOutOfStock  = errors.New("out of stock")
	ErrForbidden   = errors.New("forbidden")
	ErrInvalid     = errors.New("invalid input")
	ErrStateLocked = errors.New("state not allowed")
	ErrDuplicate   = errors.New("duplicate")
)

type OrderFilter struct {
	CampaignID string
	MahalID    string
	Status     []domain.OrderStatus
	Volunteer  string
	Limit      int
}

type LeaderRow struct {
	Rank        int    `json:"rank"`
	Name        string `json:"name"`
	Packs       int    `json:"packs"`
	VolunteerID string `json:"-"`
}

type LedgerTotals struct {
	SalePaise       domain.Paise
	GatewayFeePaise domain.Paise
	RefundPaise     domain.Paise
	PacksSold       int
}

type CampaignRepo interface {
	BySlug(ctx context.Context, slug string) (*domain.Campaign, error)
	ByID(ctx context.Context, id string) (*domain.Campaign, error)
	Create(ctx context.Context, c *domain.Campaign) error
	Update(ctx context.Context, c *domain.Campaign) error
	ListByMahal(ctx context.Context, mahalID string) ([]domain.Campaign, error)
	ListAll(ctx context.Context) ([]domain.Campaign, error)
}

type ProductRepo interface {
	ByID(ctx context.Context, id string) (*domain.Product, error)
	ListByCampaign(ctx context.Context, campaignID string) ([]domain.Product, error)
	Create(ctx context.Context, p *domain.Product) error
	Update(ctx context.Context, p *domain.Product) error
	// ReserveStock is atomic; returns ErrOutOfStock if limit would be exceeded.
	ReserveStock(ctx context.Context, productID string, qty int) error
	ReleaseStock(ctx context.Context, productID string, qty int) error
	// ConfirmSold moves reserved -> sold.
	ConfirmSold(ctx context.Context, productID string, qty int) error
}

type OrderRepo interface {
	Create(ctx context.Context, o *domain.Order) error
	ByID(ctx context.Context, id string) (*domain.Order, error)
	ByIdempotencyKey(ctx context.Context, key string) (*domain.Order, error)
	// CompareAndSetStatus changes status only if current status is in from; else ErrConflict.
	CompareAndSetStatus(ctx context.Context, id string, from []domain.OrderStatus, to domain.OrderStatus) (*domain.Order, error)
	List(ctx context.Context, f OrderFilter) ([]domain.Order, error)
	CountsByStatus(ctx context.Context, campaignID string) (map[domain.OrderStatus]int, error)
	MarkPaidOut(ctx context.Context, orderIDs []string, payoutID string) error
}

type PaymentRepo interface {
	Create(ctx context.Context, p *domain.Payment) error
	ByTxnID(ctx context.Context, txnid string) (*domain.Payment, error)
	ByOrderID(ctx context.Context, orderID string) (*domain.Payment, error)
	SetStatus(ctx context.Context, txnid string, status domain.PaymentStatus, payuRef string) error
	// MarkEventSeen returns first=true only the first time (txnid,eventID) is recorded.
	MarkEventSeen(ctx context.Context, txnid, eventID string) (first bool, err error)
	ListStaleInitiated(ctx context.Context, before time.Time) ([]domain.Payment, error)
}

type LedgerRepo interface {
	Append(ctx context.Context, entries ...domain.LedgerEntry) error
	TotalsByCampaign(ctx context.Context, campaignID string) (LedgerTotals, error)
	// SalesTotalBetween sums LedgerSale entries in [from,to) across all campaigns (GST meter).
	SalesTotalBetween(ctx context.Context, from, to time.Time) (domain.Paise, error)
	ListByMahal(ctx context.Context, mahalID, campaignID string) ([]domain.LedgerEntry, error)
}

type VolunteerRepo interface {
	Create(ctx context.Context, v *domain.Volunteer) error
	ByID(ctx context.Context, id string) (*domain.Volunteer, error)
	ByRef(ctx context.Context, ref string) (*domain.Volunteer, error)
	ByFirebaseUID(ctx context.Context, uid string) (*domain.Volunteer, error)
	ListByCampaign(ctx context.Context, campaignID string) ([]domain.Volunteer, error)
	Leaderboard(ctx context.Context, campaignID string, limit int) ([]LeaderRow, error)
}

type CashRepo interface {
	Create(ctx context.Context, c *domain.CashEntry) error
	ByID(ctx context.Context, id string) (*domain.CashEntry, error)
	ByOrderID(ctx context.Context, orderID string) (*domain.CashEntry, error)
	Verify(ctx context.Context, id, verifiedBy string, at time.Time) error
}

type PayoutRepo interface {
	Create(ctx context.Context, p *domain.SupplierPayout) error
	ListByMahal(ctx context.Context, mahalID string) ([]domain.SupplierPayout, error)
	ByID(ctx context.Context, id string) (*domain.SupplierPayout, error)
}

type AuditRepo interface {
	Append(ctx context.Context, a *domain.AuditLog) error
	List(ctx context.Context, limit int) ([]domain.AuditLog, error)
}

type SequenceRepo interface {
	Next(ctx context.Context, name string) (int64, error) // receipt numbers etc.
}

// MahalDirectory is READ-ONLY access to MahalFlow's mahals/admins.
type MahalDirectory interface {
	Mahal(ctx context.Context, mahalID string) (*domain.MahalRef, error)
	ResolveAdmin(ctx context.Context, firebaseUID string) (*domain.AdminRef, error)
}

// Store bundles repos. RunTx runs fn atomically where supported (fake: just runs fn).
type Store struct {
	Campaigns  CampaignRepo
	Products   ProductRepo
	Orders     OrderRepo
	Payments   PaymentRepo
	Ledger     LedgerRepo
	Volunteers VolunteerRepo
	Cash       CashRepo
	Payouts    PayoutRepo
	Audit      AuditRepo
	Sequences  SequenceRepo
	Mahals     MahalDirectory
	RunTx      func(ctx context.Context, fn func(ctx context.Context) error) error
}

// Hub is the in-process SSE broadcast hub (no Redis).
type Hub interface {
	Publish(scope, eventType string, data any)
	// Subscribe returns events after lastID (replayed from ring buffer if possible). replayGap=true means lastID was too old.
	Subscribe(scope string, lastID int64) (events <-chan domain.Event, replayGap bool, cancel func())
}

type Clock interface{ Now() time.Time }

// ---- Actors and service inputs ----

type Role string

const (
	RolePublic     Role = "public"
	RoleVolunteer  Role = "volunteer"
	RoleMahalAdmin Role = "mahal_admin"
	RoleSuper      Role = "super"
)

type Actor struct {
	Role        Role
	UID         string
	MahalID     string
	VolunteerID string
}

type CreateOrderInput struct {
	CampaignSlug    string
	ProductID       string
	Qty             int
	BuyerName       string
	BuyerPhone      string
	PickupPoint     string
	DeliveryName    string // optional; only used when the campaign is in delivery mode
	DeliveryAddress string
	VolunteerRef    string
	ShowName        bool
	IdempotencyKey  string
}

type CreateOrderResult struct {
	Order      domain.Order
	Payment    domain.Payment
	TrackToken string // plaintext, returned once
}

type CashInput struct {
	ProductID      string
	Qty            int
	BuyerName      string
	BuyerPhone     string
	AmountPaise    domain.Paise
	ClientTS       time.Time
	IdempotencyKey string
}

type PaymentEventKind string

const (
	PayEventSuccess PaymentEventKind = "success"
	PayEventFailed  PaymentEventKind = "failed"
	PayEventRefund  PaymentEventKind = "refund"
	PayEventDispute PaymentEventKind = "dispute"
)

type PaymentEvent struct {
	TxnID       string
	EventID     string
	Kind        PaymentEventKind
	AmountPaise domain.Paise
	PayURef     string
	Detail      *domain.PaymentDetails // how it was paid, when the gateway said so
}

type OrderService interface {
	Create(ctx context.Context, in CreateOrderInput) (*CreateOrderResult, error)
	// OnPayment is idempotent per (TxnID, EventID). Called by webhook and reconciliation.
	OnPayment(ctx context.Context, ev PaymentEvent) error
	Transition(ctx context.Context, a Actor, orderID string, to domain.OrderStatus) (*domain.Order, error)
	RecordCash(ctx context.Context, a Actor, in CashInput) (*domain.Order, error)
	VerifyCash(ctx context.Context, a Actor, cashID string) error
	// Public view requires the plaintext track token.
	GetPublic(ctx context.Context, orderID, trackToken string) (*domain.Order, error)
	ListForAdmin(ctx context.Context, a Actor, f OrderFilter) ([]domain.Order, error)
}

type SaleView struct {
	FirstName *string   `json:"first_name"`
	Qty       int       `json:"qty"`
	ProductID string    `json:"product_id"`
	Area      *string   `json:"area"`
	At        time.Time `json:"at"`
}

type ProductView struct {
	ID         string       `json:"id"`
	NameML     string       `json:"name_ml"`
	NameEN     string       `json:"name_en"`
	ImageURL   string       `json:"image_url,omitempty"`
	PricePaise domain.Paise `json:"price_paise"`
	StockLeft  int          `json:"stock_left"`
}

type CampaignSnapshot struct {
	Campaign    domain.Campaign `json:"campaign"`
	TotalPaise  domain.Paise    `json:"total_paise"`
	PacksSold   int             `json:"packs_sold"`
	GoalQty     int             `json:"goal_qty"`
	Products    []ProductView   `json:"products"`
	Leaderboard []LeaderRow     `json:"leaderboard"`
	Recent      []SaleView      `json:"recent"`
}

type PendingBoard struct {
	PaymentInitiated  int `json:"payment_initiated"`
	PaidNotPacked     int `json:"paid_not_packed"`
	ReadyNotCollected int `json:"ready_not_collected"`
	CashToVerify      int `json:"cash_to_verify"`
	PayoutPending     int `json:"payout_pending"`
}

type CampaignService interface {
	Snapshot(ctx context.Context, slug string) (*CampaignSnapshot, error)
	Pending(ctx context.Context, a Actor, campaignID string) (*PendingBoard, error)
	// RebuildCaches recomputes in-memory totals/leaderboards from the ledger (call on boot).
	RebuildCaches(ctx context.Context) error
}

type PayoutPreview struct {
	OrderIDs     []string     `json:"order_ids"`
	GrossPaise   domain.Paise `json:"gross_paise"`
	OurFeePaise  domain.Paise `json:"our_fee_paise"`
	CashNetPaise domain.Paise `json:"cash_net_paise"`
	PayoutPaise  domain.Paise `json:"payout_paise"`
}

type PayoutCreateInput struct {
	MahalID    string
	CampaignID string
	UTR        string
	OrderIDs   []string
}

type PayoutService interface {
	Preview(ctx context.Context, a Actor, mahalID, campaignID string) (*PayoutPreview, error)
	Create(ctx context.Context, a Actor, in PayoutCreateInput) (*domain.SupplierPayout, error)
}

type GSTStatus struct {
	FY             string       `json:"fy"`
	TotalPaise     domain.Paise `json:"total_paise"`
	ThresholdPaise domain.Paise `json:"threshold_paise"`
	Pct            float64      `json:"pct"`
	Level          string       `json:"level"` // ok|warn|danger
}

type GSTMeter interface {
	Status(ctx context.Context) (*GSTStatus, error)
}

// PaymentGateway builds PayU request params and queries status.
type PaymentGateway interface {
	BuildRequest(order domain.Order, p domain.Payment, buyer domain.Buyer) (actionURL string, fields map[string]string, err error)
	// VerifyWebhook validates the hash on a raw form payload and returns the parsed event.
	VerifyWebhook(form map[string]string) (PaymentEvent, error)
	// Status polls PayU for a txnid (reconciliation).
	Status(ctx context.Context, txnid string) (PaymentEvent, error)
}
