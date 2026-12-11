package httpapi

import (
	"net/http"
	"net/url"
	"os"
	"runtime/debug"
	"strings"

	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/ports"
)

// buildVersion is the deployed git commit: Render sets RENDER_GIT_COMMIT at runtime; otherwise the VCS
// revision embedded by `go build` (when built inside a git checkout); else "dev".
var buildVersion = func() string {
	if v := os.Getenv("RENDER_GIT_COMMIT"); v != "" {
		return shortSHA(v)
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, kv := range bi.Settings {
			if kv.Key == "vcs.revision" && kv.Value != "" {
				return shortSHA(kv.Value)
			}
		}
	}
	return "dev"
}()

func shortSHA(v string) string {
	if len(v) > 7 {
		return v[:7]
	}
	return v
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "version": buildVersion, "time": s.Now().UTC()})
}

func (s *Server) getCampaign(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Campaigns.Snapshot(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, 200, s.toSnapshotView(r.Context(), snap))
}

type createOrderReq struct {
	CampaignSlug    string `json:"campaign_slug"`
	ProductID       string `json:"product_id"`
	Qty             int    `json:"qty"`
	BuyerName       string `json:"buyer_name"`
	BuyerPhone      string `json:"buyer_phone"`
	PickupPoint     string `json:"pickup_point"`
	DeliveryName    string `json:"delivery_name"`
	DeliveryAddress string `json:"delivery_address"`
	VolunteerRef    string `json:"volunteer_ref"`
	ShowName        bool   `json:"show_name"`
}

func idemKey(r *http.Request) (string, error) {
	k := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if k == "" || len(k) > 128 {
		return "", invalid("Idempotency-Key header required (max 128 chars)")
	}
	return k, nil
}

func validPhone(p string) bool {
	d := 0
	for _, r := range p {
		switch {
		case r >= '0' && r <= '9':
			d++
		case r == '+' || r == ' ' || r == '-':
		default:
			return false
		}
	}
	return d >= 10 && d <= 15
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderReq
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
	case req.CampaignSlug == "" || req.ProductID == "":
		err = invalid("campaign_slug and product_id required")
	case req.Qty < 1 || req.Qty > 1000:
		err = invalid("qty must be 1..1000")
	case req.BuyerName == "" || len(req.BuyerName) > 80:
		err = invalid("buyer_name required (max 80 chars)")
	case !validPhone(req.BuyerPhone):
		err = invalid("buyer_phone invalid")
	case len(req.DeliveryName) > 400 || len(req.DeliveryAddress) > 1200:
		err = invalid("delivery details too long")
	case len(req.PickupPoint) > 120 || len(req.VolunteerRef) > 40:
		err = invalid("field too long")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	res, err := s.Orders.Create(r.Context(), ports.CreateOrderInput{
		CampaignSlug: req.CampaignSlug, ProductID: req.ProductID, Qty: req.Qty,
		BuyerName: req.BuyerName, BuyerPhone: req.BuyerPhone, PickupPoint: strings.TrimSpace(req.PickupPoint), DeliveryName: req.DeliveryName, DeliveryAddress: req.DeliveryAddress,
		VolunteerRef: strings.TrimSpace(req.VolunteerRef), ShowName: req.ShowName, IdempotencyKey: key,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	action, fields, err := s.Gateway.BuildRequest(res.Order, res.Payment, res.Order.Buyer)
	if err != nil {
		s.fail(w, r, err) // logged, generic 500
		return
	}
	// Carry order id + track token through PayU's surl/furl (not part of the request hash) so the
	// browser lands on the right tracking page even after PayU POSTs back.
	if base := s.Cfg.PGReturnURL; base != "" && res.TrackToken != "" {
		ret := base + sep(base) + "o=" + url.QueryEscape(res.Order.ID) + "&t=" + url.QueryEscape(res.TrackToken)
		fields["surl"], fields["furl"] = ret, ret
	}
	if s.devSimulatorOn() {
		action = devPayPage // stand-in hosted page; real PayU is never contacted in simulator mode
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"order_id":    res.Order.ID,
		"track_token": res.TrackToken,
		"payu":        map[string]any{"action_url": action, "fields": fields},
	})
}

func sep(u string) string {
	if strings.Contains(u, "?") {
		return "&"
	}
	return "?"
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	o, err := s.Orders.GetPublic(r.Context(), r.PathValue("id"), r.URL.Query().Get("t"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, s.toPublicOrder(r.Context(), o))
}

const maxWebhookBody = 256 << 10

func (s *Server) payuWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBody)
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	form := make(map[string]string, len(r.PostForm))
	for k := range r.PostForm {
		form[k] = r.PostForm.Get(k)
	}
	// Never ignore silently on bad input, but never explain either: bare status codes only.
	w.WriteHeader(s.webhook.Handle(r.Context(), form))
}

// payuReturn is the surl/furl landing. The webhook (or reconciliation) decides payment state;
// this only sends the buyer to the tracking page.
func (s *Server) payuReturn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBody)
	_ = r.ParseForm()
	id, tok := r.URL.Query().Get("o"), r.URL.Query().Get("t")
	if id == "" {
		if txn := r.Form.Get("txnid"); strings.HasPrefix(txn, payments.TxnPrefix) {
			if p, err := s.Store.Payments.ByTxnID(r.Context(), txn); err == nil {
				id = p.OrderID
			}
		}
	}
	dest := s.Cfg.PublicBaseURL + "/"
	if id != "" {
		dest = s.Cfg.PublicBaseURL + "/o/" + url.PathEscape(id)
		if tok != "" {
			dest += "?t=" + url.QueryEscape(tok)
		}
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}
