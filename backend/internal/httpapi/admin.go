package httpapi

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/ports"
)

func (s *Server) adminCampaigns(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	cs, err := s.Store.Campaigns.ListByMahal(r.Context(), a.MahalID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, nonNil(cs))
}

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

func (s *Server) adminOrders(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	q := r.URL.Query()
	f := ports.OrderFilter{CampaignID: q.Get("campaign_id"), MahalID: a.MahalID, Limit: 500}
	for _, st := range strings.Split(q.Get("status"), ",") {
		if st = strings.TrimSpace(st); st != "" {
			f.Status = append(f.Status, domain.OrderStatus(st))
		}
	}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n <= 1000 {
		f.Limit = n
	}
	// Tenant scope comes from the token (MahalID above); the service re-checks it as well.
	os, err := s.Orders.ListForAdmin(r.Context(), a, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, nonNil(os))
}

func (s *Server) adminPending(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	cid := r.URL.Query().Get("campaign_id")
	var b *ports.PendingBoard
	var err error
	if cid == "" {
		b, err = s.mahalPending(r.Context(), a)
	} else {
		b, err = s.Campaigns.Pending(r.Context(), a, cid)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, b)
}

func (s *Server) adminTransition(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To domain.OrderStatus `json:"to"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	if req.To == "" {
		s.fail(w, r, invalid("to required"))
		return
	}
	o, err := s.Orders.Transition(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id"), req.To)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, o)
}

func (s *Server) adminCashVerify(w http.ResponseWriter, r *http.Request) {
	if err := s.Orders.VerifyCash(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) adminPayouts(w http.ResponseWriter, r *http.Request) {
	ps, err := s.Store.Payouts.ListByMahal(r.Context(), auth.ActorFrom(r.Context()).MahalID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, nonNil(ps))
}

var statementTpl = template.Must(template.New("st").Funcs(template.FuncMap{"inr": func(p domain.Paise) string { return "INR " + payments.FormatAmount(p) }}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Payout statement {{.P.ID}}</title>
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>
body{font:14px/1.5 system-ui,sans-serif;color:#1a1a1a;max-width:760px;margin:2rem auto;padding:0 1rem}
h1{font-size:1.4rem;margin:0}.muted{color:#666}table{width:100%;border-collapse:collapse;margin:1rem 0}
th,td{text-align:left;padding:.4rem .5rem;border-bottom:1px solid #ddd}td.n,th.n{text-align:right;font-variant-numeric:tabular-nums}
tfoot td{font-weight:700;border-top:2px solid #333}@media print{body{margin:0}}
</style></head><body>
<h1>Supplier payout statement</h1>
<p class="muted">{{.MahalName}} &middot; {{.CampaignTitle}}</p>
<table><tr><th>Payout ID</th><td>{{.P.ID}}</td></tr><tr><th>UTR</th><td>{{.P.UTR}}</td></tr>
<tr><th>Paid at</th><td>{{.P.PaidAt.Format "2006-01-02 15:04 MST"}}</td></tr></table>
<table><thead><tr><th>Item</th><th class="n">Amount</th></tr></thead><tbody>
<tr><td>Gross sales ({{len .P.OrderIDs}} orders)</td><td class="n">{{inr .P.GrossPaise}}</td></tr>
<tr><td>Platform fee</td><td class="n">- {{inr .P.OurFeePaise}}</td></tr>
<tr><td>Cash collected by mahal (netted)</td><td class="n">- {{inr .P.CashNetPaise}}</td></tr>
</tbody><tfoot><tr><td>Net payout</td><td class="n">{{inr .P.PayoutPaise}}</td></tr></tfoot></table>
<h2>Orders</h2>
<table><thead><tr><th>Order</th><th>Channel</th><th class="n">Qty</th><th class="n">Amount</th></tr></thead><tbody>
{{range .Orders}}<tr><td>{{.ID}}</td><td>{{.Channel}}</td><td class="n">{{.Qty}}</td><td class="n">{{inr .AmountPaise}}</td></tr>
{{end}}</tbody></table>
<p class="muted">Generated {{.Now.Format "2006-01-02 15:04 MST"}}. Print to PDF from the browser.</p>
</body></html>`))

func (s *Server) adminStatement(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	ctx := r.Context()
	p, err := s.Store.Payouts.ByID(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if p.MahalID != a.MahalID {
		s.fail(w, r, ports.ErrNotFound) // do not reveal other tenants' payouts exist
		return
	}
	data := struct {
		P             *domain.SupplierPayout
		MahalName     string
		CampaignTitle string
		Orders        []domain.Order
		Now           interface{ Format(string) string }
	}{P: p, MahalName: p.MahalID, CampaignTitle: p.CampaignID, Now: s.Now()}
	if m, err := s.Store.Mahals.Mahal(ctx, p.MahalID); err == nil && m != nil {
		data.MahalName = m.Name
	}
	if c, err := s.Store.Campaigns.ByID(ctx, p.CampaignID); err == nil && c != nil {
		data.CampaignTitle = c.TitleEN
	}
	for _, id := range p.OrderIDs {
		o, err := s.Store.Orders.ByID(ctx, id)
		if err != nil || o.MahalID != a.MahalID {
			continue
		}
		data.Orders = append(data.Orders, *o)
	}
	var buf bytes.Buffer
	if err := statementTpl.Execute(&buf, data); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

type adminVolunteerSettings struct {
	VolunteerRegOpen      bool `json:"volunteer_reg_open"`
	AutoApproveVolunteers bool `json:"auto_approve_volunteers"`
}

type adminVolunteerView struct {
	domain.Volunteer
	Packs int `json:"packs"`
}

func (s *Server) adminCampaignCheck(w http.ResponseWriter, r *http.Request, campID string) (*domain.Campaign, bool) {
	a := auth.ActorFrom(r.Context())
	c, err := s.Store.Campaigns.ByID(r.Context(), campID)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if a.Role != ports.RoleSuper && c.MahalID != a.MahalID {
		s.fail(w, r, ports.ErrNotFound)
		return nil, false
	}
	return c, true
}

func (s *Server) adminListVolunteers(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	ctx := r.Context()
	vols, err := s.Store.Volunteers.ListByCampaign(ctx, c.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	packs := map[string]int{}
	if rows, err := s.Store.Volunteers.Leaderboard(ctx, c.ID, 0); err == nil {
		for _, row := range rows {
			packs[row.VolunteerID] = row.Packs
		}
	}
	out := make([]adminVolunteerView, 0, len(vols))
	for _, v := range vols {
		out = append(out, adminVolunteerView{Volunteer: v, Packs: packs[v.ID]})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{
		"settings": adminVolunteerSettings{
			VolunteerRegOpen:      c.VolunteerRegOpen,
			AutoApproveVolunteers: c.AutoApproveVolunteers,
		},
		"volunteers": out,
	})
}

func (s *Server) adminSetVolunteerSettings(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	var req adminVolunteerSettings
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	c.VolunteerRegOpen = req.VolunteerRegOpen
	c.AutoApproveVolunteers = req.AutoApproveVolunteers
	c.UpdatedAt = s.Now().UTC()
	if err := s.Store.Campaigns.Update(r.Context(), c); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, adminVolunteerSettings{
		VolunteerRegOpen:      c.VolunteerRegOpen,
		AutoApproveVolunteers: c.AutoApproveVolunteers,
	})
}

func (s *Server) adminAddVolunteer(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	var req struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	phone := ports.Last10Digits(req.Phone)
	if req.Name == "" || len(req.Name) > 60 {
		s.fail(w, r, invalid("name required (max 60 chars)"))
		return
	}
	if phone == "" {
		s.fail(w, r, invalid("valid 10-digit phone required"))
		return
	}
	ctx := r.Context()
	if vp, ok := s.Store.Volunteers.(ports.VolunteerByPhone); ok {
		if ex, err := vp.ByPhone(ctx, phone); err == nil && ex != nil {
			s.fail(w, r, ports.ErrConflict)
			return
		} else if err != nil && !errors.Is(err, ports.ErrNotFound) {
			s.fail(w, r, err)
			return
		}
	}
	for attempt := 0; attempt < 5; attempt++ {
		v := &domain.Volunteer{
			ID:         randHex(12),
			CampaignID: c.ID,
			Name:       req.Name,
			Phone:      phone,
			RefCode:    newRefCode(),
			Status:     "active",
			CreatedAt:  s.Now().UTC(),
		}
		err := s.Store.Volunteers.Create(ctx, v)
		if err == nil {
			writeJSON(w, http.StatusCreated, v)
			return
		}
		if !errors.Is(err, ports.ErrDuplicate) {
			s.fail(w, r, err)
			return
		}
	}
	s.fail(w, r, ports.ErrConflict)
}

func (s *Server) adminSetVolunteerStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	if req.Status != "active" && req.Status != "rejected" {
		s.fail(w, r, invalid("status must be active or rejected"))
		return
	}
	ctx := r.Context()
	v, err := s.Store.Volunteers.ByID(ctx, r.PathValue("volId"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if _, ok := s.adminCampaignCheck(w, r, v.CampaignID); !ok {
		return
	}
	upd, ok := s.Store.Volunteers.(ports.VolunteerUpdater)
	if !ok {
		writeError(w, r, http.StatusNotImplemented, "not_implemented", "volunteer status update unavailable")
		return
	}
	if err := upd.UpdateStatus(ctx, v.ID, req.Status); err != nil {
		s.fail(w, r, err)
		return
	}
	v.Status = req.Status
	writeJSON(w, 200, v)
}

func (s *Server) adminListProducts(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	ps, err := s.Store.Products.ListByCampaign(r.Context(), c.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, nonNil(ps))
}

func (s *Server) adminProposeProduct(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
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
	p := &domain.Product{
		ID: randHex(12), CampaignID: c.ID, SKU: strings.TrimSpace(q.SKU),
		NameML: strings.TrimSpace(q.NameML), NameEN: strings.TrimSpace(q.NameEN), ImageURL: strings.TrimSpace(q.ImageURL),
		PricePaise: q.PricePaise, SupplierPricePaise: q.PricePaise - domain.FeeOf(q.PricePaise, s.Cfg.FeeBPS),
		StockLimit: q.StockLimit, Active: true, ApprovalStatus: "pending",
	}
	if err := s.Store.Products.Create(ctx, p); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "admin.product.propose", "product:"+p.ID, nil, p)
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) adminUpdateProduct(w http.ResponseWriter, r *http.Request) {
	var q struct {
		PricePaise *domain.Paise `json:"price_paise"`
		StockLimit *int          `json:"stock_limit"`
		Active     *bool         `json:"active"`
	}
	if err := decodeJSON(w, r, &q); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	cur, err := s.Store.Products.ByID(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if _, ok := s.adminCampaignCheck(w, r, cur.CampaignID); !ok {
		return
	}
	before := *cur
	if q.StockLimit != nil {
		if *q.StockLimit < cur.StockReserved+cur.StockSold {
			s.fail(w, r, invalid("stock_limit below reserved+sold"))
			return
		}
		cur.StockLimit = *q.StockLimit
	}
	if q.Active != nil {
		cur.Active = *q.Active
	}
	if q.PricePaise != nil {
		if *q.PricePaise <= 0 {
			s.fail(w, r, invalid("price_paise must be positive"))
			return
		}
		if *q.PricePaise != cur.PricePaise {
			if cur.ApprovalStatus == "pending" {
				cur.PricePaise = *q.PricePaise
				cur.SupplierPricePaise = *q.PricePaise - domain.FeeOf(*q.PricePaise, s.Cfg.FeeBPS)
			} else {
				np := *q.PricePaise
				cur.PendingPricePaise = &np
			}
		} else {
			cur.PendingPricePaise = nil
		}
	}
	if err := s.Store.Products.Update(ctx, cur); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, auth.ActorFrom(ctx), "admin.product.update", "product:"+cur.ID, before, cur)
	writeJSON(w, 200, cur)
}
