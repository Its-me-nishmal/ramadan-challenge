package httpapi

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"time"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

const refAlphabet = "abcdefghjkmnpqrstuvwxyz23456789" // no look-alikes

func newRefCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = refAlphabet[int(b[i])%len(refAlphabet)]
	}
	return string(b)
}

func (s *Server) registerVolunteer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CampaignSlug string `json:"campaign_slug"`
		Name         string `json:"name"`
		Phone        string `json:"phone"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.CampaignSlug == "" || req.Name == "" || len(req.Name) > 60 {
		s.fail(w, r, invalid("campaign_slug and name (max 60 chars) required"))
		return
	}
	id := auth.IdentityFrom(r.Context())
	phone := ports.Last10Digits(id.Phone)
	if phone == "" && id.Dev && req.Phone != "" {
		phone = ports.Last10Digits(req.Phone)
	}
	if phone == "" {
		if !id.Dev {
			s.fail(w, r, invalid("phone sign-in required"))
			return
		}
		phone = id.Phone
	}
	ctx := r.Context()
	camp, err := s.Store.Campaigns.BySlug(ctx, req.CampaignSlug)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !camp.VolunteerRegOpen {
		writeError(w, r, http.StatusForbidden, "reg_closed", "volunteer registration is closed")
		return
	}
	if camp.Status != domain.CampaignApproved && camp.Status != domain.CampaignLive {
		s.fail(w, r, ports.ErrStateLocked)
		return
	}
	// Idempotent: same phone or Firebase user registering again gets the same volunteer.
	if phone != "" {
		if vp, ok := s.Store.Volunteers.(ports.VolunteerByPhone); ok {
			if ex, err := vp.ByPhone(ctx, phone); err == nil && ex != nil {
				if ex.CampaignID != camp.ID {
					s.fail(w, r, ports.ErrConflict)
					return
				}
				writeJSON(w, 200, ex)
				return
			} else if err != nil && !errors.Is(err, ports.ErrNotFound) {
				s.fail(w, r, err)
				return
			}
		}
	}
	if id.UID != "" && id.UID != "dev-uid" && !strings.HasPrefix(id.UID, "phone:") {
		if ex, err := s.Store.Volunteers.ByFirebaseUID(ctx, id.UID); err == nil && ex != nil {
			if ex.CampaignID != camp.ID {
				s.fail(w, r, ports.ErrConflict)
				return
			}
			writeJSON(w, 200, ex)
			return
		} else if err != nil && !errors.Is(err, ports.ErrNotFound) {
			s.fail(w, r, err)
			return
		}
	}
	status := "pending"
	if camp.AutoApproveVolunteers {
		status = "active"
	}
	for attempt := 0; attempt < 5; attempt++ {
		v := &domain.Volunteer{ID: randHex(12), CampaignID: camp.ID, Name: req.Name, Phone: phone,
			RefCode: newRefCode(), FirebaseUID: id.UID, Status: status, CreatedAt: s.Now().UTC()}
		err := s.Store.Volunteers.Create(ctx, v)
		if err == nil {
			writeJSON(w, http.StatusCreated, v)
			return
		}
		if !errors.Is(err, ports.ErrDuplicate) && !errors.Is(err, ports.ErrConflict) {
			s.fail(w, r, err)
			return
		}
		// ref collision or concurrent registration: re-check the uid/phone, else retry with a new code
		if id.UID != "" && id.UID != "dev-uid" && !strings.HasPrefix(id.UID, "phone:") {
			if ex, e2 := s.Store.Volunteers.ByFirebaseUID(ctx, id.UID); e2 == nil && ex != nil {
				writeJSON(w, 200, ex)
				return
			}
		}
	}
	s.fail(w, r, ports.ErrConflict)
}

type volunteerMeResp struct {
	Volunteer   *domain.Volunteer `json:"volunteer"`
	Rank        int               `json:"rank"`
	Packs       int               `json:"packs"`
	AmountPaise domain.Paise      `json:"amount_paise"`
	Orders      int               `json:"orders"`
	CashPending int               `json:"cash_pending"`
	// CampaignSlug is the volunteer's own campaign: the web app must use it (not a build/local default) for links, stream and cash orders.
	CampaignSlug string `json:"campaign_slug"`
}

func (s *Server) volunteerProfile(ctx context.Context, a ports.Actor) (*volunteerMeResp, error) {
	v, err := s.Store.Volunteers.ByID(ctx, a.VolunteerID)
	if err != nil {
		return nil, err
	}
	out := &volunteerMeResp{Volunteer: v}
	if c, err := s.Store.Campaigns.ByID(ctx, v.CampaignID); err == nil {
		out.CampaignSlug = c.Slug
	}
	rows, err := s.Store.Volunteers.Leaderboard(ctx, v.CampaignID, 1000)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.VolunteerID == v.ID {
			out.Rank, out.Packs = row.Rank, row.Packs
		}
	}
	orders, err := s.Store.Orders.List(ctx, ports.OrderFilter{Volunteer: v.ID, Limit: 5000})
	if err != nil {
		return nil, err
	}
	for _, o := range orders {
		switch o.Status {
		case domain.OrderPaid, domain.OrderCashVerified, domain.OrderPacked, domain.OrderReady, domain.OrderCollected, domain.OrderDelivered:
			out.Orders++
			out.AmountPaise += o.AmountPaise
		case domain.OrderCashRecorded:
			out.CashPending++
		}
	}
	return out, nil
}

func (s *Server) volunteerMe(w http.ResponseWriter, r *http.Request) {
	me, err := s.volunteerProfile(r.Context(), auth.ActorFrom(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, me)
}

func (s *Server) cashOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProductID   string    `json:"product_id"`
		Qty         int       `json:"qty"`
		BuyerName   string    `json:"buyer_name"`
		BuyerPhone  string    `json:"buyer_phone"`
		AmountPaise int64     `json:"amount_paise"`
		ClientTS    time.Time `json:"client_ts"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	key, err := idemKey(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	req.BuyerName = strings.TrimSpace(req.BuyerName)
	switch {
	case req.ProductID == "":
		err = invalid("product_id required")
	case req.Qty < 1 || req.Qty > 1000:
		err = invalid("qty must be 1..1000")
	case req.BuyerName == "" || len(req.BuyerName) > 80:
		err = invalid("buyer_name required (max 80 chars)")
	case !validPhone(req.BuyerPhone):
		err = invalid("buyer_phone invalid")
	case req.AmountPaise <= 0:
		err = invalid("amount_paise must be positive")
	case req.ClientTS.IsZero():
		err = invalid("client_ts required (RFC 3339)")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	o, err := s.Orders.RecordCash(r.Context(), auth.ActorFrom(r.Context()), ports.CashInput{
		ProductID: req.ProductID, Qty: req.Qty, BuyerName: req.BuyerName, BuyerPhone: req.BuyerPhone,
		AmountPaise: req.AmountPaise, ClientTS: req.ClientTS, IdempotencyKey: key,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, o)
}
