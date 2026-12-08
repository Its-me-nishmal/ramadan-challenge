package service

import (
	"context"
	"fmt"
	"strings"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// PayoutSvc implements ports.PayoutService.
//
// Math per order (amt = order amount, fee = FeeOf(amt, FeeBPS)):
//   - gross += amt, ourFee += fee
//   - cash orders: the mahal already holds amt in cash -> cashNet += amt
//   - payout = gross - ourFee - cashNet (may be negative: mahal owes us)
type PayoutSvc struct{ c *core }

var _ ports.PayoutService = (*PayoutSvc)(nil)

func (s *PayoutSvc) eligible(ctx context.Context, mahalID, campaignID string) ([]domain.Order, error) {
	camp, err := s.c.st.Campaigns.ByID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if camp.MahalID != mahalID {
		return nil, fmt.Errorf("%w: campaign does not belong to mahal", ports.ErrInvalid)
	}
	all, err := s.c.st.Orders.List(ctx, ports.OrderFilter{CampaignID: campaignID, MahalID: mahalID, Status: []domain.OrderStatus{domain.OrderCollected, domain.OrderDelivered}})
	if err != nil {
		return nil, err
	}
	out := []domain.Order{}
	for _, o := range all {
		if o.PayoutID == "" {
			out = append(out, o)
		}
	}
	return out, nil
}

func (s *PayoutSvc) calc(orders []domain.Order) ports.PayoutPreview {
	p := ports.PayoutPreview{OrderIDs: []string{}}
	for _, o := range orders {
		p.OrderIDs = append(p.OrderIDs, o.ID)
		p.GrossPaise += o.AmountPaise
		p.OurFeePaise += domain.FeeOf(o.AmountPaise, s.c.cfg.FeeBPS)
		if o.Channel == domain.ChannelCash {
			p.CashNetPaise += o.AmountPaise
		}
	}
	p.PayoutPaise = p.GrossPaise - p.OurFeePaise - p.CashNetPaise
	return p
}

func (s *PayoutSvc) Preview(ctx context.Context, a ports.Actor, mahalID, campaignID string) (*ports.PayoutPreview, error) {
	if err := s.c.requireAdmin(a, mahalID); err != nil {
		return nil, err
	}
	orders, err := s.eligible(ctx, mahalID, campaignID)
	if err != nil {
		return nil, err
	}
	p := s.calc(orders)
	return &p, nil
}

func (s *PayoutSvc) Create(ctx context.Context, a ports.Actor, in ports.PayoutCreateInput) (*domain.SupplierPayout, error) {
	c := s.c
	if a.Role != ports.RoleSuper {
		return nil, ports.ErrForbidden
	}
	utr := strings.TrimSpace(in.UTR)
	if utr == "" || len(in.OrderIDs) == 0 {
		return nil, fmt.Errorf("%w: utr and order_ids required", ports.ErrInvalid)
	}
	elig, err := s.eligible(ctx, in.MahalID, in.CampaignID)
	if err != nil {
		return nil, err
	}
	byID := map[string]domain.Order{}
	for _, o := range elig {
		byID[o.ID] = o
	}
	seen := map[string]bool{}
	selected := []domain.Order{}
	for _, id := range in.OrderIDs {
		o, ok := byID[id]
		if !ok || seen[id] {
			return nil, fmt.Errorf("%w: order %s not eligible for payout", ports.ErrInvalid, id)
		}
		seen[id] = true
		selected = append(selected, o)
	}
	pc := s.calc(selected)
	now := c.now()
	payout := &domain.SupplierPayout{
		ID: newID(), MahalID: in.MahalID, CampaignID: in.CampaignID, OrderIDs: pc.OrderIDs, GrossPaise: pc.GrossPaise,
		OurFeePaise: pc.OurFeePaise, CashNetPaise: pc.CashNetPaise, PayoutPaise: pc.PayoutPaise, UTR: utr, PaidAt: now, CreatedAt: now,
	}
	err = c.st.RunTx(ctx, func(ctx context.Context) error {
		if err := c.st.Payouts.Create(ctx, payout); err != nil {
			return err
		}
		if err := c.st.Orders.MarkPaidOut(ctx, payout.OrderIDs, payout.ID); err != nil {
			return err
		}
		var rows []domain.LedgerEntry
		for _, o := range selected {
			fee := domain.FeeOf(o.AmountPaise, c.cfg.FeeBPS)
			base := domain.LedgerEntry{CampaignID: o.CampaignID, MahalID: o.MahalID, OrderID: o.ID, Ref: payout.ID, CreatedAt: now}
			e1, e2 := base, base
			e1.ID, e1.Type, e1.AmountPaise = "ourfee-"+o.ID, domain.LedgerOurFee, fee
			e2.ID, e2.Type, e2.AmountPaise = "payout-"+o.ID, domain.LedgerSupplierPayout, -(o.AmountPaise - fee)
			rows = append(rows, e1, e2)
			if o.Channel == domain.ChannelCash {
				e3 := base
				e3.ID, e3.Type, e3.AmountPaise = "cashnet-"+o.ID, domain.LedgerAdjustment, o.AmountPaise // cash already held by mahal
				rows = append(rows, e3)
			}
		}
		return c.st.Ledger.Append(ctx, rows...)
	})
	if err != nil {
		return nil, err
	}
	c.alert(in.MahalID, "payout", fmt.Sprintf("payout %d paise recorded, UTR %s", payout.PayoutPaise, utr))
	c.publishPending(ctx, in.CampaignID, in.MahalID)
	c.audit(ctx, a, "payout.create", "payout:"+payout.ID, nil, payout)
	return payout, nil
}
