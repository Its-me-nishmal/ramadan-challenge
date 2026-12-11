package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// Refund copy shown on the buyer checkout. Constants: not configurable per campaign (yet).
const (
	refundNoteML = "പായ്ക്ക് ലഭ്യമല്ലെങ്കിൽ മുഴുവൻ തുകയും തിരികെ ലഭിക്കും"
	refundNoteEN = "Full refund if your pack is unavailable"
)

// ---- pickup points ----

// pickupView is the client view of a stored pickup point string. Storage stays []string.
// A stored value may be "Malayalam | English"; a plain value is used for both languages.
// The id is the stored string itself, which is also what POST /orders must send as pickup_point.
type pickupView struct {
	ID     string `json:"id"`
	NameML string `json:"name_ml"`
	NameEN string `json:"name_en"`
}

func toPickupView(s string) pickupView {
	ml, en := s, s
	if a, b, ok := strings.Cut(s, "|"); ok {
		ml, en = strings.TrimSpace(a), strings.TrimSpace(b)
		if ml == "" {
			ml = en
		}
		if en == "" {
			en = ml
		}
	}
	return pickupView{ID: s, NameML: ml, NameEN: en}
}

// pickupNameEN resolves a stored pickup string to its English display name.
func pickupNameEN(s string) string { return toPickupView(s).NameEN }

// ---- campaign view ----

type campaignView struct {
	ID               string                `json:"id"`
	MahalID          string                `json:"mahal_id"`
	MahalName        string                `json:"mahal_name"`
	Slug             string                `json:"slug"`
	TitleML          string                `json:"title_ml"`
	TitleEN          string                `json:"title_en"`
	StateCode        string                `json:"state_code"`
	GoalQty          int                   `json:"goal_qty"`
	StartsAt         *time.Time            `json:"starts_at,omitempty"`
	EndsAt           *time.Time            `json:"ends_at,omitempty"`
	Status           domain.CampaignStatus `json:"status"`
	PickupPoints     []pickupView          `json:"pickup_points"`
	RefundNoteML     string                `json:"refund_note_ml"`
	RefundNoteEN     string                `json:"refund_note_en"`
	Board            domain.BoardSettings  `json:"board"`
	VolunteerRegOpen bool                  `json:"volunteer_reg_open"`
	Page             domain.PageSettings   `json:"page"`
	Fulfilment       publicFulfilment      `json:"fulfilment"`
	CreatedAt        time.Time             `json:"created_at"`
	UpdatedAt        time.Time             `json:"updated_at"`
}

// publicFulfilment is the buyer-visible part of the order-flow setup (auto-pack/ready stay private).
type publicFulfilment struct {
	Delivery        bool `json:"delivery"`
	AddressRequired bool `json:"address_required"`
}

type snapshotView struct {
	Campaign    campaignView        `json:"campaign"`
	TotalPaise  domain.Paise        `json:"total_paise"`
	PacksSold   int                 `json:"packs_sold"`
	GoalQty     int                 `json:"goal_qty"`
	Products    []ports.ProductView `json:"products"`
	Leaderboard []ports.LeaderRow   `json:"leaderboard"`
	Recent      []ports.SaleView    `json:"recent"`
	// Leaderboard v2
	LeaderboardToday []ports.LeaderRow `json:"leaderboard_today"`
	TopBuyers        []ports.LeaderRow `json:"top_buyers"`
	TopBuyersToday   []ports.LeaderRow `json:"top_buyers_today"`
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (s *Server) toSnapshotView(ctx context.Context, snap *ports.CampaignSnapshot) snapshotView {
	c := snap.Campaign
	pp := make([]pickupView, 0, len(c.PickupPoints))
	for _, p := range c.PickupPoints {
		pp = append(pp, toPickupView(p))
	}
	b := s.boardRows(ctx, snap)
	return snapshotView{
		LeaderboardToday: b.TodayRows, TopBuyers: b.Buyers, TopBuyersToday: b.BuyersToday,
		Campaign: campaignView{ID: c.ID, MahalID: c.MahalID, MahalName: s.mahalName(ctx, c.MahalID), Slug: c.Slug,
			TitleML: c.TitleML, TitleEN: c.TitleEN, StateCode: c.StateCode, GoalQty: c.GoalQty,
			StartsAt: optTime(c.StartsAt), EndsAt: optTime(c.EndsAt), Status: c.Status, PickupPoints: pp,
			RefundNoteML: refundNoteML, RefundNoteEN: refundNoteEN, Board: c.Board, VolunteerRegOpen: c.VolunteerRegOpen, Page: c.Page, Fulfilment: publicFulfilment{Delivery: c.Fulfilment.Delivery, AddressRequired: c.Fulfilment.AddressRequired}, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt},
		TotalPaise: snap.TotalPaise, PacksSold: snap.PacksSold, GoalQty: snap.GoalQty,
		Products: snap.Products, Leaderboard: b.Rows, Recent: snap.Recent,
	}
}

// ---- mahal name cache (MahalFlow is read-only and remote; never hit it per request) ----

type mahalCache struct {
	mu sync.Mutex
	m  map[string]mahalEntry
}

type mahalEntry struct {
	name string
	exp  time.Time
}

const (
	mahalNameTTL    = 10 * time.Minute
	mahalNameErrTTL = 30 * time.Second
	mahalCacheMax   = 1024
)

func (s *Server) mahalName(ctx context.Context, id string) string {
	if id == "" || s.Store.Mahals == nil {
		return ""
	}
	now := s.Now()
	s.mahals.mu.Lock()
	if e, ok := s.mahals.m[id]; ok && now.Before(e.exp) {
		s.mahals.mu.Unlock()
		return e.name
	}
	s.mahals.mu.Unlock()
	name, ttl := "", mahalNameErrTTL
	if m, err := s.Store.Mahals.Mahal(ctx, id); err == nil && m != nil {
		name, ttl = m.Name, mahalNameTTL
	}
	s.mahals.mu.Lock()
	if s.mahals.m == nil || len(s.mahals.m) >= mahalCacheMax {
		s.mahals.m = map[string]mahalEntry{}
	}
	s.mahals.m[id] = mahalEntry{name: name, exp: now.Add(ttl)}
	s.mahals.mu.Unlock()
	return name
}

// ---- public order view ----

type orderItem struct {
	ProductID  string       `json:"product_id"`
	NameML     string       `json:"name_ml"`
	NameEN     string       `json:"name_en"`
	Qty        int          `json:"qty"`
	PricePaise domain.Paise `json:"price_paise"`
}

// publicOrder is the buyer-facing order view (no phone, no internals).
type publicOrder struct {
	ID              string             `json:"id"`
	CampaignID      string             `json:"campaign_id"`
	CampaignSlug    string             `json:"campaign_slug,omitempty"`
	ProductID       string             `json:"product_id"`
	Qty             int                `json:"qty"`
	Items           []orderItem        `json:"items"`
	AmountPaise     domain.Paise       `json:"amount_paise"`
	Channel         domain.Channel     `json:"channel"`
	Status          domain.OrderStatus `json:"status"`
	PickupPoint     string             `json:"pickup_point"`
	Delivery        bool               `json:"delivery,omitempty"`
	DeliveryName    string             `json:"delivery_name,omitempty"`
	DeliveryAddress string             `json:"delivery_address,omitempty"`
	PickupAt        *time.Time         `json:"pickup_at,omitempty"` // reserved: no source field yet, always omitted
	ReceiptNo       string             `json:"receipt_no,omitempty"`
	ReceiptURL      string             `json:"receipt_url,omitempty"`
	BuyerName       string             `json:"buyer_name"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

func (s *Server) toPublicOrder(ctx context.Context, o *domain.Order) publicOrder {
	v := publicOrder{ID: o.ID, CampaignID: o.CampaignID, ProductID: o.ProductID, Qty: o.Qty, AmountPaise: o.AmountPaise,
		Channel: o.Channel, Status: o.Status, PickupPoint: pickupNameEN(o.PickupPoint), Delivery: o.Delivery, DeliveryName: o.DeliveryName, DeliveryAddress: o.DeliveryAddress, ReceiptNo: o.ReceiptNo, BuyerName: o.Buyer.Name,
		CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt, Items: []orderItem{}}
	if o.ReceiptNo != "" {
		v.ReceiptURL = s.Cfg.PublicBaseURL + "/o/" + o.ID
	}
	// Enrichment is best effort: a lookup failure degrades the view, never fails it.
	it := orderItem{ProductID: o.ProductID, Qty: o.Qty}
	if o.Qty > 0 {
		it.PricePaise = o.AmountPaise / int64(o.Qty)
	}
	if s.Store.Products != nil {
		if p, err := s.Store.Products.ByID(ctx, o.ProductID); err == nil && p != nil {
			it.NameML, it.NameEN, it.PricePaise = p.NameML, p.NameEN, p.PricePaise
		}
	}
	v.Items = append(v.Items, it)
	if s.Store.Campaigns != nil {
		if c, err := s.Store.Campaigns.ByID(ctx, o.CampaignID); err == nil && c != nil {
			v.CampaignSlug = c.Slug
		}
	}
	return v
}

// ---- GET /v1/refs/{ref} ----

func (s *Server) getRef(w http.ResponseWriter, r *http.Request) {
	ref := strings.ToLower(strings.TrimSpace(r.PathValue("ref")))
	if ref == "" || len(ref) > 40 {
		s.fail(w, r, ports.ErrNotFound)
		return
	}
	v, err := s.Store.Volunteers.ByRef(r.Context(), ref)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	c, err := s.Store.Campaigns.ByID(r.Context(), v.CampaignID)
	if err != nil || c.Status == domain.CampaignDraft {
		s.fail(w, r, ports.ErrNotFound)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, 200, map[string]string{"campaign_slug": c.Slug, "volunteer_name": v.Name})
}

// boardRows returns the four boards for a snapshot (empty arrays if the service has no board support).
func (s *Server) boardRows(ctx context.Context, snap *ports.CampaignSnapshot) ports.BoardRows {
	out := ports.BoardRows{Rows: snap.Leaderboard, TodayRows: []ports.LeaderRow{}, Buyers: []ports.LeaderRow{}, BuyersToday: []ports.LeaderRow{}}
	if out.Rows == nil {
		out.Rows = []ports.LeaderRow{}
	}
	if bs, ok := s.Campaigns.(ports.BoardService); ok {
		if r, err := bs.PublicBoard(ctx, snap.Campaign.ID); err == nil {
			return *r
		}
	}
	return out
}
