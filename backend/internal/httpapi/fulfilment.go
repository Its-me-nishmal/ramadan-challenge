package httpapi

import (
	"net/http"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

func (s *Server) adminFulfilmentGet(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, c.Fulfilment)
}

// adminFulfilmentPut replaces the order-flow setup of one campaign. Turning auto-pack/auto-ready on
// also moves orders that were already sold (paid / cash_verified) forward once.
func (s *Server) adminFulfilmentPut(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	var req domain.Fulfilment
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	before := c.Fulfilment
	c.Fulfilment = req
	c.UpdatedAt = s.Now().UTC()
	if err := s.Store.Campaigns.Update(r.Context(), c); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), auth.ActorFrom(r.Context()), "campaign.fulfilment.update", "campaign:"+c.ID, before, req)
	swept := 0
	if (req.AutoPack || req.AutoReady) && (req.AutoPack != before.AutoPack || req.AutoReady != before.AutoReady) {
		if sw, ok := s.Orders.(ports.AutoSweeper); ok {
			swept = sw.SweepAuto(r.Context(), c.ID)
		}
	}
	writeJSON(w, 200, map[string]any{"auto_pack": req.AutoPack, "auto_ready": req.AutoReady, "delivery": req.Delivery, "address_required": req.AddressRequired, "swept": swept})
}
