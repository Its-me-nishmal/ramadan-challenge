package service

import (
	"context"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// CampaignSvc implements ports.CampaignService.
type CampaignSvc struct{ c *core }

var _ ports.CampaignService = (*CampaignSvc)(nil)
var _ ports.BoardService = (*CampaignSvc)(nil)

func (s *CampaignSvc) Snapshot(ctx context.Context, slug string) (*ports.CampaignSnapshot, error) {
	c := s.c
	camp, err := c.st.Campaigns.BySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if camp.Status == domain.CampaignDraft {
		return nil, ports.ErrNotFound
	}
	if err := c.ensureCache(ctx, camp.ID); err != nil {
		return nil, err
	}
	prods, err := c.st.Products.ListByCampaign(ctx, camp.ID)
	if err != nil {
		return nil, err
	}
	views := []ports.ProductView{}
	for i := range prods {
		p := &prods[i]
		if p.IsSellable() {
			views = append(views, ports.ProductView{ID: p.ID, NameML: p.NameML, NameEN: p.NameEN, ImageURL: p.ImageURL, PricePaise: p.PricePaise, StockLeft: stockLeft(p)})
		}
	}
	c.mu.Lock()
	cc := c.camps[camp.ID]
	cc.rollLocked(c.now())
	snap := &ports.CampaignSnapshot{
		Campaign: *camp, TotalPaise: cc.totalPaise, PacksSold: cc.packs, GoalQty: camp.GoalQty, Products: views,
		Leaderboard: cc.boardRows().Rows, Recent: append([]ports.SaleView{}, cc.recent...),
	}
	c.mu.Unlock()
	return snap, nil
}

func (s *CampaignSvc) Pending(ctx context.Context, a ports.Actor, campaignID string) (*ports.PendingBoard, error) {
	camp, err := s.c.st.Campaigns.ByID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if err := s.c.requireAdmin(a, camp.MahalID); err != nil {
		return nil, err
	}
	return s.c.pendingBoard(ctx, campaignID)
}

func (s *CampaignSvc) RebuildCaches(ctx context.Context) error {
	c := s.c
	all, err := c.st.Campaigns.ListAll(ctx)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.camps = map[string]*campCache{}
	for i := range all {
		if _, err := c.loadCacheLocked(ctx, &all[i]); err != nil {
			return err
		}
	}
	return nil
}
