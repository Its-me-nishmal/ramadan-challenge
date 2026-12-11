package service

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// cleanLine trims, drops control characters (newlines kept when multi) and enforces a rune limit.
func cleanLine(in string, max int, multi bool) (string, bool) {
	in = strings.ReplaceAll(strings.TrimSpace(in), "\r\n", "\n")
	var b strings.Builder
	for _, r := range in {
		if r == '\n' && multi {
			b.WriteRune(r)
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	return out, utf8.RuneCountInString(out) <= max
}

// autoAdvance applies the campaign's auto-pack / auto-ready settings to a freshly sold order
// (paid or cash_verified). It never fails the caller: a lost race simply leaves the order where it is.
func (c *core) autoAdvance(ctx context.Context, o *domain.Order) {
	camp, err := c.st.Campaigns.ByID(ctx, o.CampaignID)
	if err != nil || !(camp.Fulfilment.AutoPack || camp.Fulfilment.AutoReady) {
		return
	}
	steps := []S{domain.OrderPacked}
	if camp.Fulfilment.AutoReady {
		steps = append(steps, domain.OrderReady)
	}
	cur := o
	moved := false
	for _, to := range steps {
		if !CanTransition(cur.Channel, cur.Status, to) {
			break
		}
		u, err := c.st.Orders.CompareAndSetStatus(ctx, cur.ID, []S{cur.Status}, to)
		if err != nil {
			break // someone else moved it first
		}
		c.publishOrderStatus(u)
		c.audit(ctx, ports.Actor{Role: "system"}, "order.auto_transition", "order:"+u.ID, map[string]any{"status": cur.Status}, map[string]any{"status": to})
		cur, moved = u, true
	}
	if moved {
		c.publishPending(ctx, cur.CampaignID, cur.MahalID)
	}
}

// SweepAuto applies the auto settings to orders that were already sold before the admin switched them on.
// Returns how many orders were looked at (bounded); orders already past "paid" are untouched.
func (s *OrderSvc) SweepAuto(ctx context.Context, campaignID string) int {
	c := s.c
	list, err := c.st.Orders.List(ctx, ports.OrderFilter{CampaignID: campaignID, Status: []domain.OrderStatus{domain.OrderPaid, domain.OrderCashVerified}, Limit: 1000})
	if err != nil {
		return 0
	}
	for i := range list {
		c.autoAdvance(ctx, &list[i])
	}
	return len(list)
}
