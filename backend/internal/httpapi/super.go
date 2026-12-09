package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (s *Server) audit(ctx context.Context, a ports.Actor, action, entity string, before, after any) {
	rb, _ := json.Marshal(before)
	ra, _ := json.Marshal(after)
	if before == nil {
		rb = nil
	}
	if err := s.Store.Audit.Append(ctx, &domain.AuditLog{ID: randHex(12), Actor: a.UID, Action: action, Entity: entity,
		Before: rb, After: ra, At: s.Now().UTC()}); err != nil {
		s.Log.Error("audit append failed", "action", action, "entity", entity, "err", err)
	}
}

func (s *Server) superListCampaigns(w http.ResponseWriter, r *http.Request) {
	cs, err := s.Store.Campaigns.ListAll(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, nonNil(cs))
}

type campaignReq struct {
	MahalID      string                `json:"mahal_id"`
	Slug         string                `json:"slug"`
	TitleML      string                `json:"title_ml"`
	TitleEN      string                `json:"title_en"`
	StateCode    string                `json:"state_code"`
	GoalQty      int                   `json:"goal_qty"`
	StartsAt     time.Time             `json:"starts_at"`
	EndsAt       time.Time             `json:"ends_at"`
	Status       domain.CampaignStatus `json:"status"`
	PickupPoints []string              `json:"pickup_points"`
}

func (q *campaignReq) validate(create bool) error {
	switch {
	case create && q.MahalID == "":
		return invalid("mahal_id required")
	case !slugRe.MatchString(q.Slug) || len(q.Slug) > 60:
		return invalid("slug must be lowercase letters, digits and dashes")
	case q.TitleEN == "" && q.TitleML == "":
		return invalid("title required")
	case q.GoalQty < 0:
		return invalid("goal_qty must not be negative")
	case !q.StartsAt.IsZero() && !q.EndsAt.IsZero() && q.EndsAt.Before(q.StartsAt):
		return invalid("ends_at before starts_at")
	}
	switch q.Status {
	case "", domain.CampaignDraft, domain.CampaignApproved, domain.CampaignLive, domain.CampaignClosed:
	default:
		return invalid("unknown status")
	}
	return nil
}

func (s *Server) superCreateCampaign(w http.ResponseWriter, r *http.Request) {
	var q campaignReq
	if err := decodeJSON(w, r, &q); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := q.validate(true); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	if m, err := s.Store.Mahals.Mahal(ctx, q.MahalID); err != nil || m == nil {
		s.fail(w, r, invalid("unknown mahal_id"))
		return
	}
	now := s.Now().UTC()
	c := &domain.Campaign{ID: randHex(12), MahalID: q.MahalID, Slug: q.Slug, TitleML: q.TitleML, TitleEN: q.TitleEN,
		StateCode: q.StateCode, GoalQty: q.GoalQty, StartsAt: q.StartsAt, EndsAt: q.EndsAt,
		Status: domain.CampaignDraft, PickupPoints: nonNil(q.PickupPoints), CreatedAt: now, UpdatedAt: now}
	if c.StateCode == "" {
		c.StateCode = s.Cfg.StateCode
	}
	if err := s.Store.Campaigns.Create(ctx, c); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "campaign.create", "campaign:"+c.ID, nil, c)
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) superUpdateCampaign(w http.ResponseWriter, r *http.Request) {
	var q campaignReq
	if err := decodeJSON(w, r, &q); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := q.validate(false); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	cur, err := s.Store.Campaigns.ByID(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	before := *cur
	// mahal_id and id are immutable here.
	cur.Slug, cur.TitleML, cur.TitleEN, cur.GoalQty = q.Slug, q.TitleML, q.TitleEN, q.GoalQty
	cur.StartsAt, cur.EndsAt, cur.PickupPoints = q.StartsAt, q.EndsAt, nonNil(q.PickupPoints)
	if q.StateCode != "" {
		cur.StateCode = q.StateCode
	}
	if q.Status != "" {
		cur.Status = q.Status
	}
	cur.UpdatedAt = s.Now().UTC()
	if err := s.Store.Campaigns.Update(ctx, cur); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "campaign.update", "campaign:"+cur.ID, before, cur)
	writeJSON(w, 200, cur)
}

type productReq struct {
	SKU        string       `json:"sku"`
	NameML     string       `json:"name_ml"`
	NameEN     string       `json:"name_en"`
	ImageURL   string       `json:"image_url"`
	PricePaise domain.Paise `json:"price_paise"`
	StockLimit int          `json:"stock_limit"`
	Active     *bool        `json:"active"`
}

func (q *productReq) validate() error {
	switch {
	case q.NameEN == "" && q.NameML == "":
		return invalid("name required")
	case q.PricePaise <= 0:
		return invalid("price_paise must be positive")
	case q.StockLimit < 0:
		return invalid("stock_limit must not be negative")
	}
	return nil
}

func (s *Server) superListProducts(w http.ResponseWriter, r *http.Request) {
	ps, err := s.Store.Products.ListByCampaign(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, nonNil(ps))
}

func (s *Server) superCreateProduct(w http.ResponseWriter, r *http.Request) {
	var q productReq
	if err := decodeJSON(w, r, &q); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := q.validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	c, err := s.Store.Campaigns.ByID(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := &domain.Product{ID: randHex(12), CampaignID: c.ID, SKU: q.SKU, NameML: q.NameML, NameEN: q.NameEN, ImageURL: strings.TrimSpace(q.ImageURL),
		PricePaise: q.PricePaise, SupplierPricePaise: q.PricePaise - domain.FeeOf(q.PricePaise, s.Cfg.FeeBPS),
		StockLimit: q.StockLimit, Active: q.Active == nil || *q.Active}
	if err := s.Store.Products.Create(ctx, p); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "product.create", "product:"+p.ID, nil, p)
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) superUpdateProduct(w http.ResponseWriter, r *http.Request) {
	var q productReq
	if err := decodeJSON(w, r, &q); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := q.validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	cur, err := s.Store.Products.ByID(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	before := *cur
	if q.StockLimit < cur.StockReserved+cur.StockSold {
		s.fail(w, r, invalid("stock_limit below reserved+sold"))
		return
	}
	cur.SKU, cur.NameML, cur.NameEN, cur.ImageURL, cur.StockLimit = q.SKU, q.NameML, q.NameEN, strings.TrimSpace(q.ImageURL), q.StockLimit
	cur.PricePaise = q.PricePaise
	cur.SupplierPricePaise = q.PricePaise - domain.FeeOf(q.PricePaise, s.Cfg.FeeBPS)
	if q.Active != nil {
		cur.Active = *q.Active
	}
	if err := s.Store.Products.Update(ctx, cur); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "product.update", "product:"+cur.ID, before, cur)
	writeJSON(w, 200, cur)
}

type pendingProductView struct {
	domain.Product
	CampaignSlug    string `json:"campaign_slug"`
	CampaignTitleEN string `json:"campaign_title_en"`
	CampaignTitleML string `json:"campaign_title_ml"`
	MahalID         string `json:"mahal_id"`
}

func (s *Server) superListPendingProducts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	camps, err := s.Store.Campaigns.ListAll(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []pendingProductView{}
	for _, c := range camps {
		ps, err := s.Store.Products.ListByCampaign(ctx, c.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, p := range ps {
			if p.ApprovalStatus == "pending" || p.PendingPricePaise != nil {
				out = append(out, pendingProductView{
					Product:         p,
					CampaignSlug:    c.Slug,
					CampaignTitleEN: c.TitleEN,
					CampaignTitleML: c.TitleML,
					MahalID:         c.MahalID,
				})
			}
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) superApproveProduct(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	if req.Action != "approve" && req.Action != "reject" {
		s.fail(w, r, invalid("action must be approve or reject"))
		return
	}
	ctx := r.Context()
	cur, err := s.Store.Products.ByID(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	before := *cur
	if req.Action == "approve" {
		if cur.PendingPricePaise != nil {
			cur.PricePaise = *cur.PendingPricePaise
			cur.SupplierPricePaise = cur.PricePaise - domain.FeeOf(cur.PricePaise, s.Cfg.FeeBPS)
			cur.PendingPricePaise = nil
		}
		cur.ApprovalStatus = "approved"
		cur.Active = true
	} else {
		if cur.PendingPricePaise != nil {
			cur.PendingPricePaise = nil
		} else if cur.ApprovalStatus == "pending" {
			cur.ApprovalStatus = "rejected"
			cur.Active = false
		}
	}
	if err := s.Store.Products.Update(ctx, cur); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "super.product."+req.Action, "product:"+cur.ID, before, cur)
	writeJSON(w, 200, cur)
}

// superApproveMahal approves a mahal for the season: every draft campaign of that mahal
// becomes `approved` (publishable). Idempotent.
func (s *Server) superApproveMahal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	mid := r.PathValue("id")
	if m, err := s.Store.Mahals.Mahal(ctx, mid); err != nil || m == nil {
		s.fail(w, r, ports.ErrNotFound)
		return
	}
	cs, err := s.Store.Campaigns.ListByMahal(ctx, mid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	approved := []string{}
	for i := range cs {
		if cs[i].Status != domain.CampaignDraft {
			continue
		}
		cs[i].Status, cs[i].UpdatedAt = domain.CampaignApproved, s.Now().UTC()
		if err := s.Store.Campaigns.Update(ctx, &cs[i]); err != nil {
			s.fail(w, r, err)
			return
		}
		approved = append(approved, cs[i].ID)
	}
	s.audit(ctx, auth.ActorFrom(ctx), "mahal.approve", "mahal:"+mid, nil, map[string]any{"campaigns_approved": approved})
	writeJSON(w, 200, map[string]any{"mahal_id": mid, "campaigns_approved": approved})
}

func (s *Server) superGST(w http.ResponseWriter, r *http.Request) {
	g, err := s.GST.Status(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, g)
}

func (s *Server) superPayoutPreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("mahal_id") == "" || q.Get("campaign_id") == "" {
		s.fail(w, r, invalid("mahal_id and campaign_id required"))
		return
	}
	p, err := s.Payouts.Preview(r.Context(), auth.ActorFrom(r.Context()), q.Get("mahal_id"), q.Get("campaign_id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) superCreatePayout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MahalID    string   `json:"mahal_id"`
		CampaignID string   `json:"campaign_id"`
		UTR        string   `json:"utr"`
		OrderIDs   []string `json:"order_ids"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	req.UTR = strings.TrimSpace(req.UTR)
	if req.MahalID == "" || req.CampaignID == "" || req.UTR == "" || len(req.UTR) > 64 || len(req.OrderIDs) == 0 || len(req.OrderIDs) > 5000 {
		s.fail(w, r, invalid("mahal_id, campaign_id, utr and order_ids required"))
		return
	}
	p, err := s.Payouts.Create(r.Context(), auth.ActorFrom(r.Context()), ports.PayoutCreateInput{
		MahalID: req.MahalID, CampaignID: req.CampaignID, UTR: req.UTR, OrderIDs: req.OrderIDs})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) superAudit(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 1000 {
		limit = n
	}
	l, err := s.Store.Audit.List(r.Context(), limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, nonNil(l))
}

func (s *Server) mahalMgr(w http.ResponseWriter, r *http.Request) (ports.MahalAdminManager, bool) {
	mgr, ok := s.Store.Mahals.(ports.MahalAdminManager)
	if !ok {
		writeError(w, r, http.StatusNotImplemented, "not_implemented", "mahal management unavailable")
	}
	return mgr, ok
}

func (s *Server) superListMahals(w http.ResponseWriter, r *http.Request) {
	mgr, ok := s.mahalMgr(w, r)
	if !ok {
		return
	}
	ms, err := mgr.ListMahals(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"mahals": nonNil(ms)})
}

func (s *Server) superCreateMahal(w http.ResponseWriter, r *http.Request) {
	mgr, ok := s.mahalMgr(w, r)
	if !ok {
		return
	}
	var req struct {
		Name       string `json:"name"`
		City       string `json:"city"`
		State      string `json:"state"`
		AdminPhone string `json:"admin_phone"`
		AdminName  string `json:"admin_name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.City = strings.TrimSpace(req.City)
	req.State = strings.TrimSpace(req.State)
	req.AdminName = strings.TrimSpace(req.AdminName)
	phone := ports.Last10Digits(req.AdminPhone)
	if req.Name == "" || len(req.Name) > 120 {
		s.fail(w, r, invalid("name required (max 120 chars)"))
		return
	}
	if phone == "" {
		s.fail(w, r, invalid("valid 10-digit admin_phone required"))
		return
	}
	ctx := r.Context()
	m, err := mgr.CreateMahal(ctx, ports.CreateMahalInput{
		Name:       req.Name,
		City:       req.City,
		State:      req.State,
		AdminPhone: phone,
		AdminName:  req.AdminName,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "mahal.create", "mahal:"+m.ID, nil, m)
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) superUpdateMahal(w http.ResponseWriter, r *http.Request) {
	mgr, ok := s.mahalMgr(w, r)
	if !ok {
		return
	}
	var req struct {
		Name       *string `json:"name"`
		City       *string `json:"city"`
		State      *string `json:"state"`
		AdminPhone *string `json:"admin_phone"`
		AdminName  *string `json:"admin_name"`
		Approved   *bool   `json:"approved"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	var in ports.UpdateMahalInput
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" || len(n) > 120 {
			s.fail(w, r, invalid("name required (max 120 chars)"))
			return
		}
		in.Name = &n
	}
	if req.City != nil {
		c := strings.TrimSpace(*req.City)
		in.City = &c
	}
	if req.State != nil {
		st := strings.TrimSpace(*req.State)
		in.State = &st
	}
	if req.AdminPhone != nil {
		p := ports.Last10Digits(*req.AdminPhone)
		if p == "" {
			s.fail(w, r, invalid("valid 10-digit admin_phone required"))
			return
		}
		in.AdminPhone = &p
	}
	if req.AdminName != nil {
		n := strings.TrimSpace(*req.AdminName)
		in.AdminName = &n
	}
	in.Approved = req.Approved
	ctx := r.Context()
	m, err := mgr.UpdateMahal(ctx, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "mahal.update", "mahal:"+m.ID, nil, m)
	writeJSON(w, 200, m)
}
