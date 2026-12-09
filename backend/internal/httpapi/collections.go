package httpapi

import (
	"encoding/csv"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/ports"
)

// settledStatuses are orders whose money has actually been received (online paid, or cash recorded).
var settledStatuses = []domain.OrderStatus{
	domain.OrderPaid, domain.OrderCashRecorded, domain.OrderCashVerified, domain.OrderPacked,
	domain.OrderReady, domain.OrderCollected, domain.OrderDelivered,
}

type collectionRow struct {
	At            time.Time `json:"at"`
	OrderID       string    `json:"order_id"`
	ReceiptNo     string    `json:"receipt_no,omitempty"`
	MahalID       string    `json:"mahal_id"`
	MahalName     string    `json:"mahal_name"`
	CampaignID    string    `json:"campaign_id"`
	CampaignSlug  string    `json:"campaign_slug"`
	Channel       string    `json:"channel"`
	Status        string    `json:"status"`
	BuyerName     string    `json:"buyer_name"`
	VolunteerID   string    `json:"volunteer_id,omitempty"`
	Qty           int       `json:"qty"`
	AmountPaise   int64     `json:"amount_paise"`
	FeePaise      int64     `json:"fee_paise"`
	TxnID         string    `json:"txnid,omitempty"`
	PayURef       string    `json:"payu_ref,omitempty"`
	PaymentStatus string    `json:"payment_status,omitempty"`
	PayoutID      string    `json:"payout_id,omitempty"`
	// How it was paid (online only; cash orders report method "cash").
	Method   string    `json:"method"`
	Mode     string    `json:"mode,omitempty"`
	BankCode string    `json:"bank_code,omitempty"`
	Source   string    `json:"source,omitempty"`
	BankRef  string    `json:"bank_ref,omitempty"`
	PayerVPA string    `json:"payer_vpa,omitempty"`
	PaidAt   time.Time `json:"paid_at,omitempty"`
}

type collectionTotals struct {
	Orders       int   `json:"orders"`
	Qty          int   `json:"qty"`
	GrossPaise   int64 `json:"gross_paise"`
	OnlinePaise  int64 `json:"online_paise"`
	CashPaise    int64 `json:"cash_paise"`
	FeePaise     int64 `json:"fee_paise"`
	PaidOutPaise int64 `json:"paid_out_paise"`
	// PayablePaise: collected/delivered orders not yet paid out, gross - fee - cash (same math as a payout).
	PayablePaise int64 `json:"payable_paise"`
}

type collectionMahal struct {
	MahalID   string `json:"mahal_id"`
	MahalName string `json:"mahal_name"`
	collectionTotals
}

type collectionsView struct {
	Totals  collectionTotals  `json:"totals"`
	ByMahal []collectionMahal `json:"by_mahal"`
	Rows    []collectionRow   `json:"rows"`
}

func (t *collectionTotals) add(r collectionRow) {
	t.Orders++
	t.Qty += r.Qty
	t.GrossPaise += r.AmountPaise
	t.FeePaise += r.FeePaise
	if r.Channel == string(domain.ChannelCash) {
		t.CashPaise += r.AmountPaise
	} else {
		t.OnlinePaise += r.AmountPaise
	}
	if r.PayoutID != "" {
		t.PaidOutPaise += r.AmountPaise - r.FeePaise
		if r.Channel == string(domain.ChannelCash) {
			t.PaidOutPaise -= r.AmountPaise
		}
	} else if r.Status == string(domain.OrderCollected) || r.Status == string(domain.OrderDelivered) {
		t.PayablePaise += r.AmountPaise - r.FeePaise
		if r.Channel == string(domain.ChannelCash) {
			t.PayablePaise -= r.AmountPaise
		}
	}
}

// buildCollections turns settled orders into rows + totals (overall and per mahal). Pure: easy to test.
func buildCollections(rows []collectionRow) collectionsView {
	v := collectionsView{Rows: rows, ByMahal: []collectionMahal{}}
	idx := map[string]int{}
	for _, r := range rows {
		v.Totals.add(r)
		i, ok := idx[r.MahalID]
		if !ok {
			i = len(v.ByMahal)
			idx[r.MahalID] = i
			v.ByMahal = append(v.ByMahal, collectionMahal{MahalID: r.MahalID, MahalName: r.MahalName})
		}
		v.ByMahal[i].add(r)
	}
	sort.Slice(v.ByMahal, func(i, j int) bool { return v.ByMahal[i].GrossPaise > v.ByMahal[j].GrossPaise })
	return v
}

func parseDay(s string, endOfDay bool) (time.Time, bool, error) {
	if s == "" {
		return time.Time{}, false, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false, err
	}
	if endOfDay {
		t = t.Add(24 * time.Hour)
	}
	return t, true, nil
}

// superCollections: money received per mahal / campaign, with the transaction list.
// Query: mahal_id, campaign_id, channel (online|cash), method, from, to (YYYY-MM-DD, UTC), format=csv.
func (s *Server) superCollections(w http.ResponseWriter, r *http.Request) {
	s.collections(w, r, r.URL.Query().Get("mahal_id"), false)
}

// adminCollections is the same view locked to the signed-in admin's own mahal.
func (s *Server) adminCollections(w http.ResponseWriter, r *http.Request) {
	s.collections(w, r, auth.ActorFrom(r.Context()).MahalID, true)
}

// methodMatches: "upi" matches every upi_* method; otherwise exact.
func methodMatches(want, got string) bool {
	return want == "" || want == got || want == "upi" && strings.HasPrefix(got, "upi")
}

// collections builds the view. maskPayer hides all but the first two characters of the payer UPI ID
// (mahal admins); super admins get it in full.
func (s *Server) collections(w http.ResponseWriter, r *http.Request, mahalID string, maskPayer bool) {
	q := r.URL.Query()
	if mahalID == "" && s.Auth != nil && auth.ActorFrom(r.Context()).Role == ports.RoleMahalAdmin {
		s.fail(w, r, ports.ErrForbidden) // never fall back to "all mahals" for a mahal admin
		return
	}
	method := q.Get("method")
	from, hasFrom, err := parseDay(q.Get("from"), false)
	if err != nil {
		s.fail(w, r, invalid("from must be YYYY-MM-DD"))
		return
	}
	to, hasTo, err := parseDay(q.Get("to"), true)
	if err != nil {
		s.fail(w, r, invalid("to must be YYYY-MM-DD"))
		return
	}
	ch := q.Get("channel")
	if ch != "" && ch != string(domain.ChannelOnline) && ch != string(domain.ChannelCash) {
		s.fail(w, r, invalid("channel must be online or cash"))
		return
	}
	ctx := r.Context()
	orders, err := s.Store.Orders.List(ctx, ports.OrderFilter{
		MahalID: mahalID, CampaignID: q.Get("campaign_id"), Status: settledStatuses, Limit: 5000,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	mahalName := map[string]string{}
	slug := map[string]string{}
	rows := make([]collectionRow, 0, len(orders))
	for _, o := range orders {
		if ch != "" && string(o.Channel) != ch {
			continue
		}
		om := "cash"
		if o.Channel == domain.ChannelOnline {
			om = "unknown"
		}
		if hasFrom && o.CreatedAt.Before(from) || hasTo && !o.CreatedAt.Before(to) {
			continue
		}
		if _, ok := mahalName[o.MahalID]; !ok {
			mahalName[o.MahalID] = o.MahalID
			if m, err := s.Store.Mahals.Mahal(ctx, o.MahalID); err == nil && m != nil {
				mahalName[o.MahalID] = m.Name
			}
		}
		if _, ok := slug[o.CampaignID]; !ok {
			if c, err := s.Store.Campaigns.ByID(ctx, o.CampaignID); err == nil && c != nil {
				slug[o.CampaignID] = c.Slug
			}
		}
		row := collectionRow{
			At: o.CreatedAt, OrderID: o.ID, ReceiptNo: o.ReceiptNo, MahalID: o.MahalID, MahalName: mahalName[o.MahalID],
			CampaignID: o.CampaignID, CampaignSlug: slug[o.CampaignID], Channel: string(o.Channel), Status: string(o.Status),
			BuyerName: o.Buyer.Name, VolunteerID: o.VolunteerID, Qty: o.Qty, AmountPaise: int64(o.AmountPaise),
			FeePaise: int64(domain.FeeOf(o.AmountPaise, s.Cfg.FeeBPS)), PayoutID: o.PayoutID,
		}
		if o.Channel == domain.ChannelOnline {
			if p, err := s.Store.Payments.ByOrderID(ctx, o.ID); err == nil && p != nil {
				row.TxnID, row.PayURef, row.PaymentStatus = p.TxnID, p.PayURef, string(p.Status)
				if d := p.Detail; d != nil {
					om = d.Method
					row.Mode, row.BankCode, row.Source, row.BankRef, row.PayerVPA, row.PaidAt = d.Mode, d.BankCode, d.Source, d.BankRef, d.PayerVPA, d.PaidAt
					if maskPayer {
						row.PayerVPA = payments.MaskVPA(d.PayerVPA)
					}
				}
			}
		}
		row.Method = om
		if !methodMatches(method, om) {
			continue
		}
		rows = append(rows, row)
	}
	v := buildCollections(rows)
	w.Header().Set("Cache-Control", "no-store")
	if q.Get("format") != "csv" {
		writeJSON(w, 200, v)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="collections.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"date_utc", "mahal", "mahal_id", "campaign", "order_id", "receipt", "channel", "method", "status", "buyer", "qty",
		"amount_inr", "fee_inr", "txnid", "payu_ref", "bank_ref", "payer_vpa", "payment_status", "payout_id"})
	inr := func(p int64) string { return payments.FormatAmount(domain.Paise(p)) }
	safe := func(x string) string { // neutralise spreadsheet formula injection from buyer-supplied text
		if x != "" && (x[0] == '=' || x[0] == '+' || x[0] == '-' || x[0] == '@') {
			return "'" + x
		}
		return x
	}
	for _, r := range v.Rows {
		_ = cw.Write([]string{r.At.UTC().Format("2006-01-02 15:04:05"), safe(r.MahalName), r.MahalID, r.CampaignSlug, r.OrderID, r.ReceiptNo,
			r.Channel, r.Method, r.Status, safe(r.BuyerName), strconv.Itoa(r.Qty), inr(r.AmountPaise), inr(r.FeePaise), r.TxnID, r.PayURef, r.BankRef, r.PayerVPA, r.PaymentStatus, r.PayoutID})
	}
	_ = cw.Write([]string{"TOTAL", "", "", "", "", "", "", "", "", "", strconv.Itoa(v.Totals.Qty), inr(v.Totals.GrossPaise), inr(v.Totals.FeePaise)})
	cw.Flush()
}
