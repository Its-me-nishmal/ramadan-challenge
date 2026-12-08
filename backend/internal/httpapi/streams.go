package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
	"ramadanchallenge/internal/realtime"
)

func (s *Server) stream(w http.ResponseWriter, r *http.Request, scope string, snap func(context.Context) (*realtime.Snapshot, error), term func(domain.Event) bool) {
	realtime.Serve(w, r, realtime.Stream{Hub: s.Hub, Scope: scope, Snapshot: snap, Terminal: term, Heartbeat: s.Heartbeat})
}

func (s *Server) campaignStream(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	first, err := s.Campaigns.Snapshot(r.Context(), slug)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.stream(w, r, "camp:"+first.Campaign.ID, func(ctx context.Context) (*realtime.Snapshot, error) {
		snap, err := s.Campaigns.Snapshot(ctx, slug)
		if err != nil {
			return nil, err
		}
		return &realtime.Snapshot{Type: "snapshot", Data: s.campSnapshotData(ctx, snap)}, nil
	}, nil)
}

// campSnapshotData is the `snapshot` event shape from CONTRACT section 5.
// Leaderboard v2 adds leaderboard_today, top_buyers, top_buyers_today (and settings-filtered leaderboard).
func (s *Server) campSnapshotData(ctx context.Context, c *ports.CampaignSnapshot) map[string]any {
	b := s.boardRows(ctx, c)
	return map[string]any{
		"total_paise": c.TotalPaise, "packs_sold": c.PacksSold, "goal_qty": c.GoalQty,
		"products": c.Products, "leaderboard": b.Rows, "recent": c.Recent,
		"leaderboard_today": b.TodayRows, "top_buyers": b.Buyers, "top_buyers_today": b.BuyersToday,
	}
}

func isTerminal(st domain.OrderStatus) bool {
	switch st {
	case domain.OrderCollected, domain.OrderDelivered, domain.OrderPaymentFailed, domain.OrderCancelled, domain.OrderRefunded:
		return true
	}
	return false
}

func (s *Server) orderStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tok := r.URL.Query().Get("t")
	if _, err := s.Orders.GetPublic(r.Context(), id, tok); err != nil {
		s.fail(w, r, err)
		return
	}
	s.stream(w, r, "order:"+id, func(ctx context.Context) (*realtime.Snapshot, error) {
		o, err := s.Orders.GetPublic(ctx, id, tok)
		if err != nil {
			return nil, err
		}
		// Initial state uses the native `status` event so the client needs one handler.
		return &realtime.Snapshot{Type: "status", Data: map[string]any{"status": o.Status, "at": o.UpdatedAt}, Done: isTerminal(o.Status)}, nil
	}, func(ev domain.Event) bool {
		if ev.Type != "status" {
			return false
		}
		var d struct {
			Status domain.OrderStatus `json:"status"`
		}
		return json.Unmarshal(ev.Data, &d) == nil && isTerminal(d.Status)
	})
}

func (s *Server) volunteerStream(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	s.stream(w, r, "vol:"+a.VolunteerID, func(ctx context.Context) (*realtime.Snapshot, error) {
		me, err := s.volunteerProfile(ctx, a)
		if err != nil {
			return nil, err
		}
		return &realtime.Snapshot{Type: "rank", Data: map[string]any{"rank": me.Rank, "delta": 0}}, nil
	}, nil)
}

func (s *Server) adminStream(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	s.stream(w, r, "admin:"+a.MahalID, func(ctx context.Context) (*realtime.Snapshot, error) {
		b, err := s.mahalPending(ctx, a)
		if err != nil {
			return nil, err
		}
		return &realtime.Snapshot{Type: "pending_counts", Data: b}, nil
	}, nil)
}

func (s *Server) superStream(w http.ResponseWriter, r *http.Request) {
	s.stream(w, r, "super", func(ctx context.Context) (*realtime.Snapshot, error) {
		g, err := s.GST.Status(ctx)
		if err != nil {
			return nil, err
		}
		return &realtime.Snapshot{Type: "gst_meter", Data: g}, nil
	}, nil)
}

// mahalPending sums the pending board over all campaigns of the actor's mahal.
func (s *Server) mahalPending(ctx context.Context, a ports.Actor) (*ports.PendingBoard, error) {
	cs, err := s.Store.Campaigns.ListByMahal(ctx, a.MahalID)
	if err != nil {
		return nil, err
	}
	sum := &ports.PendingBoard{}
	for _, c := range cs {
		b, err := s.Campaigns.Pending(ctx, a, c.ID)
		if err != nil {
			return nil, err
		}
		sum.PaymentInitiated += b.PaymentInitiated
		sum.PaidNotPacked += b.PaidNotPacked
		sum.ReadyNotCollected += b.ReadyNotCollected
		sum.CashToVerify += b.CashToVerify
		sum.PayoutPending += b.PayoutPending
	}
	return sum, nil
}
