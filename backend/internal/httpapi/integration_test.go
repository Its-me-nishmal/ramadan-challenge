package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/config"
	"ramadanchallenge/internal/devseed"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/ports"
	"ramadanchallenge/internal/realtime"
	"ramadanchallenge/internal/service"
	"ramadanchallenge/internal/store/storetest"
)

// Real stack (service + in-memory store + hub + PayU gateway), seeded like the dev server.
type renv struct {
	srv  *httptest.Server
	st   *ports.Store
	svc  *service.Services
	hub  *realtime.Hub
	cfg  *config.Config
	logs *syncBuf
	gw   *payments.PayU
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

const (
	rKey  = "devkey"
	rSalt = "devsalt"
)

func newReal(t *testing.T, mod func(*config.Config, *Deps)) *renv {
	t.Helper()
	st := storetest.New()
	ctx := context.Background()
	if err := devseed.Seed(ctx, st, time.Now()); err != nil {
		t.Fatal(err)
	}
	// second tenant with its own campaign + product
	st.Mahals.(*storetest.Directory).AddMahal("mahal-2", "Second Mahal")
	must2(t, st.Campaigns.Create(ctx, &domain.Campaign{ID: "camp-2", MahalID: "mahal-2", Slug: "other", TitleEN: "Other", StateCode: "KL",
		GoalQty: 10, Status: domain.CampaignLive, PickupPoints: []string{"Hall"}, CreatedAt: time.Now()}))
	must2(t, st.Products.Create(ctx, &domain.Product{ID: "prod-2", CampaignID: "camp-2", NameEN: "Other pack", PricePaise: 10000, StockLimit: 50, Active: true}))
	must2(t, st.Volunteers.Create(ctx, &domain.Volunteer{ID: "vol-2", CampaignID: "camp-2", Name: "Other Vol", RefCode: "othervol", FirebaseUID: "u2", Status: "active", CreatedAt: time.Now()}))
	// non-KL campaign (state gate)
	must2(t, st.Campaigns.Create(ctx, &domain.Campaign{ID: "camp-tn", MahalID: "mahal-2", Slug: "tn", StateCode: "TN", Status: domain.CampaignLive, CreatedAt: time.Now()}))
	must2(t, st.Products.Create(ctx, &domain.Product{ID: "prod-tn", CampaignID: "camp-tn", NameEN: "TN", PricePaise: 100, StockLimit: 5, Active: true}))

	hub := realtime.NewHub(realtime.Options{})
	cfg := &config.Config{Env: "dev", CORSOrigins: []string{"http://web.test"}, PublicBaseURL: "http://web.test",
		PGReturnURL: "/v1/payu/return", AuthDevBypass: true, PaymentTest: true, FeeBPS: 500, GatewayBPS: 200, StateCode: "KL",
		PGAPIKey: rKey, PGSalt: rSalt}
	logs := &syncBuf{}
	d := Deps{Cfg: cfg, Log: slog.New(slog.NewTextHandler(logs, nil)), Store: *st, Hub: hub, Heartbeat: 50 * time.Millisecond,
		WriteRatePerMin: 600000, WriteBurst: 100000}
	if mod != nil {
		mod(cfg, &d)
	}
	gw := payments.NewPayU(payments.Config{Key: cfg.PGAPIKey, Salt: cfg.PGSalt, ReturnURL: cfg.PGReturnURL, TestMode: cfg.PaymentTest})
	svc := service.New(st, hub, gw, service.SystemClock{}, service.Config{StateCode: cfg.StateCode, TrackSecret: []byte("s3cret"), PublicBaseURL: cfg.PublicBaseURL})
	must2(t, svc.Campaigns.RebuildCaches(ctx))
	d.Orders, d.Campaigns, d.Payouts, d.GST, d.Gateway = svc.Orders, svc.Campaigns, svc.Payouts, svc.GST, gw
	if d.Auth == nil {
		d.Auth = auth.NewAuthenticator(nil, []string{"boss"}, st.Mahals.(auth.AdminPhoneResolver), st.Volunteers, cfg.Production(), cfg.AuthDevBypass)
	}
	srv := httptest.NewServer(New(d))
	t.Cleanup(srv.Close)
	return &renv{srv: srv, st: st, svc: svc, hub: hub, cfg: cfg, logs: logs, gw: gw}
}

func must2(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

var (
	volShihab = map[string]string{"X-Dev-Role": "volunteer", "X-Dev-Volunteer": "vol-shihab"}
	volFath   = map[string]string{"X-Dev-Role": "volunteer", "X-Dev-Volunteer": "vol-fathima"}
	adm1      = map[string]string{"X-Dev-Role": "mahal_admin", "X-Dev-Mahal": devseed.MahalID}
	adm2      = map[string]string{"X-Dev-Role": "mahal_admin", "X-Dev-Mahal": "mahal-2"}
	superH    = map[string]string{"X-Dev-Role": "super", "X-Dev-UID": "boss"}
)

func (e *renv) do(t *testing.T, method, path string, body any, hdr map[string]string) (int, []byte, http.Header) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	return resp.StatusCode, buf.Bytes(), resp.Header
}

var idemSeq int64

func idem() map[string]string {
	return map[string]string{"Idempotency-Key": fmt.Sprintf("k-%d", atomic.AddInt64(&idemSeq, 1))}
}

func orderBody(slug, product string, qty int) map[string]any {
	return map[string]any{"campaign_slug": slug, "product_id": product, "qty": qty, "buyer_name": "Asha Nair",
		"buyer_phone": "9876543210", "pickup_point": "മഹല്ല് ഓഫീസ് | Mahal Office", "show_name": true}
}

type created struct {
	OrderID    string `json:"order_id"`
	TrackToken string `json:"track_token"`
	Payu       struct {
		ActionURL string            `json:"action_url"`
		Fields    map[string]string `json:"fields"`
	} `json:"payu"`
}

func (e *renv) buy(t *testing.T, product string, qty int) created {
	t.Helper()
	code, b, _ := e.do(t, "POST", "/v1/orders", orderBody("demo", product, qty), idem())
	if code != 201 {
		t.Fatalf("create order: %d %s", code, b)
	}
	var c created
	must2(t, json.Unmarshal(b, &c))
	return c
}

func (e *renv) simulate(t *testing.T, txn, outcome string) int {
	code, b, _ := e.do(t, "POST", "/v1/dev/pay/"+txn, map[string]string{"outcome": outcome}, nil)
	if code != 200 {
		t.Logf("simulate: %s", b)
	}
	return code
}

// ---- contract gaps: campaign view, refs, order view ----

func TestCampaignViewRefsAndOrderView(t *testing.T) {
	e := newReal(t, nil)
	code, b, _ := e.do(t, "GET", "/v1/campaigns/demo", nil, nil)
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	var m map[string]any
	must2(t, json.Unmarshal(b, &m))
	camp := m["campaign"].(map[string]any)
	if camp["mahal_name"] != devseed.MahalName || camp["slug"] != "demo" || camp["goal_qty"].(float64) != 1000 {
		t.Fatalf("campaign view: %v", camp)
	}
	if camp["title_en"] == "" || camp["title_ml"] == "" || camp["refund_note_ml"] == "" || camp["refund_note_en"] == "" {
		t.Fatalf("missing titles/refund notes: %v", camp)
	}
	pp := camp["pickup_points"].([]any)
	if len(pp) != 3 {
		t.Fatalf("pickup points: %v", pp)
	}
	first := pp[0].(map[string]any)
	if first["name_en"] != "Mahal Office" || first["name_ml"] != "മഹല്ല് ഓഫീസ്" || first["id"] == "" {
		t.Fatalf("pickup view: %v", first)
	}
	for _, k := range []string{"total_paise", "packs_sold", "goal_qty", "products", "leaderboard", "recent"} {
		if _, ok := m[k]; !ok {
			t.Errorf("flat key %q missing", k)
		}
	}
	if len(m["products"].([]any)) != 2 {
		t.Errorf("products: %v", m["products"])
	}

	// refs
	code, b, _ = e.do(t, "GET", "/v1/refs/Shihab", nil, nil) // case-insensitive
	var ref map[string]string
	must2(t, json.Unmarshal(b, &ref))
	if code != 200 || ref["campaign_slug"] != "demo" || ref["volunteer_name"] != "Shihab" {
		t.Fatalf("ref: %d %s", code, b)
	}
	if code, _, _ = e.do(t, "GET", "/v1/refs/nobody", nil, nil); code != 404 {
		t.Errorf("unknown ref: %d", code)
	}

	// order view
	c := e.buy(t, devseed.Product5ID, 2)
	code, b, _ = e.do(t, "GET", "/v1/orders/"+c.OrderID+"?t="+url.QueryEscape(c.TrackToken), nil, nil)
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	if strings.Contains(string(b), "9876543210") {
		t.Fatalf("buyer phone leaked in public order view: %s", b)
	}
	var ov map[string]any
	must2(t, json.Unmarshal(b, &ov))
	items := ov["items"].([]any)
	it := items[0].(map[string]any)
	if ov["campaign_slug"] != "demo" || ov["status"] != "payment_initiated" || it["name_en"] != "Dates Pack (5 packs)" ||
		it["qty"].(float64) != 2 || it["price_paise"].(float64) != 50000 || it["name_ml"] == "" || ov["pickup_point"] != "Mahal Office" {
		t.Fatalf("order view: %v", ov)
	}
	if _, has := ov["receipt_no"]; has {
		t.Errorf("receipt before payment: %v", ov)
	}
	// wrong token -> 404
	if code, _, _ = e.do(t, "GET", "/v1/orders/"+c.OrderID+"?t=bad", nil, nil); code != 404 {
		t.Errorf("bad track token: %d", code)
	}
	if e.simulate(t, c.Payu.Fields["txnid"], "success") != 200 {
		t.Fatal("simulate")
	}
	_, b, _ = e.do(t, "GET", "/v1/orders/"+c.OrderID+"?t="+url.QueryEscape(c.TrackToken), nil, nil)
	ov = map[string]any{}
	must2(t, json.Unmarshal(b, &ov))
	if ov["status"] != "paid" || !strings.HasPrefix(fmt.Sprint(ov["receipt_no"]), "RC-R-") || ov["receipt_url"] != "http://web.test/o/"+c.OrderID {
		t.Fatalf("paid order view: %v", ov)
	}
}

// ---- dev simulator ----

func TestSimulatorEndToEndSSE(t *testing.T) {
	e := newReal(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	camp := (&env{srv: e.srv}).openSSE(t, ctx, "/v1/campaigns/demo/stream", nil)
	if f := camp.nextEvent(t); f.Event != "snapshot" {
		t.Fatalf("first frame %v", f)
	}
	c := e.buy(t, devseed.Product10ID, 1)
	if c.Payu.ActionURL != devPayPage {
		t.Errorf("simulator action_url = %q", c.Payu.ActionURL)
	}
	ord := (&env{srv: e.srv}).openSSE(t, ctx, "/v1/orders/"+c.OrderID+"/stream?t="+url.QueryEscape(c.TrackToken), nil)
	if f := ord.nextEvent(t); f.Event != "status" || !strings.Contains(f.Data, "payment_initiated") {
		t.Fatalf("order first %v", f)
	}
	if e.simulate(t, c.Payu.Fields["txnid"], "success") != 200 {
		t.Fatal("simulate failed")
	}
	sawTotal := false
	for i := 0; i < 10 && !sawTotal; i++ {
		if f := camp.nextEvent(t); f.Event == "total" {
			sawTotal = true
			var d struct {
				Total int64 `json:"total_paise"`
				Packs int   `json:"packs_sold"`
			}
			must2(t, json.Unmarshal([]byte(f.Data), &d))
			if d.Total != 100000 || d.Packs != 1 {
				t.Fatalf("total event %s", f.Data)
			}
		}
	}
	if !sawTotal {
		t.Fatal("no total event")
	}
	if f := ord.nextEvent(t); f.Event != "status" || !strings.Contains(f.Data, `"paid"`) {
		t.Fatalf("order status %v", f)
	}
	// failed outcome + replay of a settled order is harmless
	c2 := e.buy(t, devseed.Product5ID, 3)
	if e.simulate(t, c2.Payu.Fields["txnid"], "failed") != 200 || e.simulate(t, c2.Payu.Fields["txnid"], "success") != 200 {
		t.Fatal("simulate 2")
	}
	_, b, _ := e.do(t, "GET", "/v1/orders/"+c2.OrderID+"?t="+url.QueryEscape(c2.TrackToken), nil, nil)
	if !strings.Contains(string(b), `"payment_failed"`) {
		t.Fatalf("failed order flipped: %s", b)
	}
	// bad input
	if code, _, _ := e.do(t, "POST", "/v1/dev/pay/"+c.Payu.Fields["txnid"], map[string]string{"outcome": "maybe"}, nil); code != 400 {
		t.Errorf("bad outcome: %d", code)
	}
	if code, _, _ := e.do(t, "POST", "/v1/dev/pay/RC-NOPE", map[string]string{"outcome": "success"}, nil); code != 404 {
		t.Errorf("unknown txn: %d", code)
	}
	if code, _, _ := e.do(t, "POST", "/v1/dev/pay/other-prefix", map[string]string{"outcome": "success"}, nil); code != 404 {
		t.Errorf("foreign txn: %d", code)
	}
}

func TestSimulatorAbsentUnlessDevTestMode(t *testing.T) {
	for name, mod := range map[string]func(*config.Config, *Deps){
		"test mode off": func(c *config.Config, _ *Deps) { c.PaymentTest = false },
		"production":    func(c *config.Config, _ *Deps) { c.Env, c.AuthDevBypass = "production", false },
	} {
		e := newReal(t, mod)
		if code, _, _ := e.do(t, "POST", "/v1/dev/pay/RC-X", map[string]string{"outcome": "success"}, nil); code != 404 && code != 405 {
			t.Errorf("%s: simulator reachable: %d", name, code)
		}
		if code, _, _ := e.do(t, "GET", devPayPage, nil, nil); code != 404 {
			t.Errorf("%s: pay page reachable: %d", name, code)
		}
	}
}

// ---- dev query params on SSE routes ----

func TestDevQueryParamsOnlyOnSSEAndOnlyInDev(t *testing.T) {
	e := newReal(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := (&env{srv: e.srv}).openSSE(t, ctx, "/v1/volunteers/stream?dev_role=volunteer&dev_volunteer=vol-shihab&dev_uid=x", nil)
	if s.resp.StatusCode != 200 || !strings.HasPrefix(s.resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("dev query SSE: %d", s.resp.StatusCode)
	}
	if f := s.nextEvent(t); f.Event != "rank" {
		t.Fatalf("first frame %v", f)
	}
	a := (&env{srv: e.srv}).openSSE(t, ctx, "/v1/admin/stream?dev_role=mahal_admin&dev_mahal=demo-mahal", nil)
	if f := a.nextEvent(t); f.Event != "pending_counts" {
		t.Fatalf("admin first %v", f)
	}
	sp := (&env{srv: e.srv}).openSSE(t, ctx, "/v1/super/stream?dev_role=super&dev_uid=boss", nil)
	if f := sp.nextEvent(t); f.Event != "gst_meter" {
		t.Fatalf("super first %v", f)
	}
	// wrong role in query -> 403
	if code, _, _ := e.do(t, "GET", "/v1/super/stream?dev_role=volunteer&dev_volunteer=vol-shihab", nil, nil); code != 403 {
		t.Errorf("role mismatch: %d", code)
	}
	// non-SSE routes ignore the query
	if code, _, _ := e.do(t, "GET", "/v1/volunteers/me?dev_role=volunteer&dev_volunteer=vol-shihab", nil, nil); code != 401 {
		t.Errorf("query dev params on a non-SSE route: %d", code)
	}
	// production: dead
	p := newReal(t, func(c *config.Config, d *Deps) {
		c.Env, c.AuthDevBypass, c.PaymentTest = "production", false, false
		d.Auth = auth.NewAuthenticator(nil, nil, nil, nil, true, true) // even a mis-wired bypass flag is forced off
	})
	if code, _, _ := p.do(t, "GET", "/v1/super/stream?dev_role=super&dev_uid=boss", nil, nil); code != 401 {
		t.Errorf("production accepted dev query params: %d", code)
	}
	if code, _, _ := p.do(t, "GET", "/v1/admin/orders", nil, adm1); code != 401 {
		t.Errorf("production accepted dev headers: %d", code)
	}
}

// ---- hardening: concurrency end to end ----

func (e *renv) stockLeft(t *testing.T, product string) int {
	t.Helper()
	_, b, _ := e.do(t, "GET", "/v1/campaigns/demo", nil, nil)
	var m struct {
		Products []struct {
			ID        string `json:"id"`
			StockLeft int    `json:"stock_left"`
		} `json:"products"`
	}
	must2(t, json.Unmarshal(b, &m))
	for _, p := range m.Products {
		if p.ID == product {
			return p.StockLeft
		}
	}
	t.Fatalf("product %s not in snapshot", product)
	return -1
}

func TestNoOversellUnderConcurrentHTTP(t *testing.T) {
	e := newReal(t, nil)
	must2(t, e.st.Products.Create(context.Background(), &domain.Product{ID: "tiny", CampaignID: devseed.CampaignID, NameEN: "Tiny", PricePaise: 100, StockLimit: 5, Active: true}))
	var ok, soldOut, other int32
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _, _ := e.do(t, "POST", "/v1/orders", orderBody("demo", "tiny", 1), idem())
			switch code {
			case 201:
				atomic.AddInt32(&ok, 1)
			case 409:
				atomic.AddInt32(&soldOut, 1)
			default:
				atomic.AddInt32(&other, 1)
			}
		}()
	}
	wg.Wait()
	if ok != 5 || soldOut != 35 || other != 0 {
		t.Fatalf("created=%d out_of_stock=%d other=%d (want 5/35/0)", ok, soldOut, other)
	}
	if left := e.stockLeft(t, "tiny"); left != 0 {
		t.Fatalf("stock_left %d", left)
	}
}

func TestConcurrentDuplicateOrderPostsAreIdempotent(t *testing.T) {
	e := newReal(t, nil)
	hdr := map[string]string{"Idempotency-Key": "same-key-123"}
	ids := make(chan string, 25)
	var wg sync.WaitGroup
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, b, _ := e.do(t, "POST", "/v1/orders", orderBody("demo", devseed.Product5ID, 2), hdr)
			if code != 201 {
				t.Errorf("duplicate POST: %d %s", code, b)
				return
			}
			var c created
			_ = json.Unmarshal(b, &c)
			ids <- c.OrderID + "|" + c.Payu.Fields["txnid"]
		}()
	}
	wg.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		seen[id] = true
	}
	if len(seen) != 1 {
		t.Fatalf("duplicates produced %d distinct orders: %v", len(seen), seen)
	}
	if left := e.stockLeft(t, devseed.Product5ID); left != 400-2 {
		t.Fatalf("stock reserved more than once: left %d", left)
	}
	// same key, different payload -> conflict
	if code, _, _ := e.do(t, "POST", "/v1/orders", orderBody("demo", devseed.Product5ID, 3), hdr); code != 409 {
		t.Errorf("key reuse with other payload: %d", code)
	}
}

func cashBody(product string, qty int, price int64) map[string]any {
	return map[string]any{"product_id": product, "qty": qty, "buyer_name": "Cash Buyer", "buyer_phone": "9123456780",
		"amount_paise": price * int64(qty), "client_ts": time.Now().UTC().Format(time.RFC3339)}
}

func TestCashOrdersIdempotencyOwnershipAndReceiptUniqueness(t *testing.T) {
	e := newReal(t, nil)
	key := map[string]string{"Idempotency-Key": "cash-1"}
	h := func(base map[string]string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range key {
			m[k] = v
		}
		return m
	}
	ids := make(chan string, 20)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, b, _ := e.do(t, "POST", "/v1/cash-orders", cashBody(devseed.Product5ID, 1, 50000), h(volShihab))
			if code != 201 {
				t.Errorf("cash dup: %d %s", code, b)
				return
			}
			var o struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(b, &o)
			ids <- o.ID
		}()
	}
	wg.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		seen[id] = true
	}
	if len(seen) != 1 {
		t.Fatalf("concurrent duplicate cash posts -> %d orders", len(seen))
	}
	if left := e.stockLeft(t, devseed.Product5ID); left != 399 {
		t.Fatalf("cash stock reserved %d times", 400-left)
	}
	// ownership: another volunteer re-using the same key gets their OWN order, never the first one's
	code, b, _ := e.do(t, "POST", "/v1/cash-orders", cashBody(devseed.Product5ID, 1, 50000), h(volFath))
	var o2 struct {
		ID          string `json:"id"`
		VolunteerID string `json:"volunteer_id"`
	}
	_ = json.Unmarshal(b, &o2)
	if code != 201 || seen[o2.ID] || o2.VolunteerID != "vol-fathima" {
		t.Fatalf("cross-volunteer key reuse: %d %s", code, b)
	}
	// a volunteer of another campaign cannot sell this campaign's product
	other := map[string]string{"X-Dev-Role": "volunteer", "X-Dev-Volunteer": "vol-2", "Idempotency-Key": "x1"}
	if code, _, _ := e.do(t, "POST", "/v1/cash-orders", cashBody(devseed.Product5ID, 1, 50000), other); code != 400 {
		t.Errorf("cross-campaign cash sale: %d", code)
	}
	// wrong amount rejected
	if code, _, _ := e.do(t, "POST", "/v1/cash-orders", cashBody(devseed.Product5ID, 1, 1), idemWith(volShihab)); code != 400 {
		t.Errorf("amount mismatch accepted: %d", code)
	}
	// receipts unique across concurrent distinct cash orders
	rec := make(chan string, 30)
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, b, _ := e.do(t, "POST", "/v1/cash-orders", cashBody(devseed.Product10ID, 1, 100000), idemWith(volShihab))
			var o struct {
				ReceiptNo string `json:"receipt_no"`
			}
			_ = json.Unmarshal(b, &o)
			if code != 201 || o.ReceiptNo == "" {
				t.Errorf("cash order: %d %s", code, b)
			}
			rec <- o.ReceiptNo
		}()
	}
	wg.Wait()
	close(rec)
	rs := map[string]bool{}
	for r := range rec {
		rs[r] = true
	}
	if len(rs) != 30 {
		t.Fatalf("duplicate receipt numbers: %d unique of 30", len(rs))
	}
	// volunteer /me is self only; staff routes are closed to volunteers
	code, b, _ = e.do(t, "GET", "/v1/volunteers/me", nil, volFath)
	if code != 200 || !strings.Contains(string(b), "vol-fathima") || strings.Contains(string(b), "vol-shihab") {
		t.Errorf("/me: %d %s", code, b)
	}
	for _, p := range []string{"/v1/admin/orders", "/v1/admin/pending", "/v1/super/audit"} {
		if code, _, _ := e.do(t, "GET", p, nil, volShihab); code != 403 {
			t.Errorf("volunteer on %s: %d", p, code)
		}
	}
}

func idemWith(base map[string]string) map[string]string {
	m := map[string]string{}
	for k, v := range base {
		m[k] = v
	}
	for k, v := range idem() {
		m[k] = v
	}
	return m
}

// ---- hardening: tenant isolation on every /admin route ----

func TestAdminRoutesAreTenantScoped(t *testing.T) {
	e := newReal(t, nil)
	// tenant 1: one online order (paid) + one cash order awaiting verification
	c := e.buy(t, devseed.Product5ID, 1)
	e.simulate(t, c.Payu.Fields["txnid"], "success")
	code, b, _ := e.do(t, "POST", "/v1/cash-orders", cashBody(devseed.Product5ID, 1, 50000), idemWith(volShihab))
	if code != 201 {
		t.Fatalf("cash: %d %s", code, b)
	}
	var cash struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(b, &cash)
	// cash entry id (admin verify takes the cash entry id): find it via the store
	entry, err := e.st.Cash.ByOrderID(context.Background(), cash.ID)
	must2(t, err)
	// a payout for tenant 1
	must2(t, e.st.Payouts.Create(context.Background(), &domain.SupplierPayout{ID: "po-1", MahalID: devseed.MahalID, CampaignID: devseed.CampaignID,
		OrderIDs: []string{c.OrderID}, UTR: "U1", PaidAt: time.Now(), CreatedAt: time.Now()}))

	// tenant 2 admin sees nothing of tenant 1
	_, b, _ = e.do(t, "GET", "/v1/admin/orders", nil, adm2)
	if strings.Contains(string(b), c.OrderID) || strings.Contains(string(b), cash.ID) {
		t.Fatalf("admin2 listed tenant-1 orders: %s", b)
	}
	if _, b, _ = e.do(t, "GET", "/v1/admin/orders?campaign_id="+devseed.CampaignID, nil, adm2); strings.Contains(string(b), c.OrderID) {
		t.Fatalf("campaign_id filter bypassed tenant scope: %s", b)
	}
	if _, b, _ = e.do(t, "GET", "/v1/admin/campaigns", nil, adm2); strings.Contains(string(b), devseed.CampaignID) {
		t.Fatalf("admin2 listed tenant-1 campaigns: %s", b)
	}
	if code, _, _ = e.do(t, "GET", "/v1/admin/pending?campaign_id="+devseed.CampaignID, nil, adm2); code != 403 && code != 404 {
		t.Errorf("pending cross-tenant: %d", code)
	}
	if code, _, _ = e.do(t, "POST", "/v1/admin/orders/"+c.OrderID+"/transition", map[string]string{"to": "packed"}, adm2); code != 403 && code != 404 {
		t.Errorf("transition cross-tenant: %d", code)
	}
	if code, _, _ = e.do(t, "POST", "/v1/admin/cash/"+entry.ID+"/verify", nil, adm2); code != 403 && code != 404 {
		t.Errorf("cash verify cross-tenant: %d", code)
	}
	if _, b, _ = e.do(t, "GET", "/v1/admin/payouts", nil, adm2); strings.Contains(string(b), "po-1") {
		t.Fatalf("admin2 listed tenant-1 payouts: %s", b)
	}
	if code, _, _ = e.do(t, "GET", "/v1/admin/payouts/po-1/statement", nil, adm2); code != 404 {
		t.Errorf("statement cross-tenant: %d", code)
	}
	// nothing changed for tenant 1 by those attempts
	if code, b, _ = e.do(t, "GET", "/v1/admin/orders?status=paid", nil, adm1); code != 200 || !strings.Contains(string(b), c.OrderID) {
		t.Fatalf("admin1 lost its paid order: %d %s", code, b)
	}
	// tenant 1 happy paths
	if code, _, _ = e.do(t, "POST", "/v1/admin/cash/"+entry.ID+"/verify", nil, adm1); code != 200 {
		t.Errorf("admin1 verify: %d", code)
	}
	if code, _, _ = e.do(t, "POST", "/v1/admin/orders/"+c.OrderID+"/transition", map[string]string{"to": "packed"}, adm1); code != 200 {
		t.Errorf("admin1 transition: %d", code)
	}
	// system-only targets cannot be forced by an admin
	if code, _, _ = e.do(t, "POST", "/v1/admin/orders/"+c.OrderID+"/transition", map[string]string{"to": "refunded"}, adm1); code != 409 {
		t.Errorf("admin forced refunded: %d", code)
	}
	if code, _, _ = e.do(t, "GET", "/v1/admin/payouts/po-1/statement", nil, adm1); code != 200 {
		t.Errorf("admin1 statement: %d", code)
	}
	// admin cannot reach super routes
	if code, _, _ = e.do(t, "GET", "/v1/super/campaigns", nil, adm1); code != 403 {
		t.Errorf("admin on super route: %d", code)
	}
	// admin SSE scope is the caller's mahal only: tenant 2 stream never sees tenant 1's events
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s2 := (&env{srv: e.srv}).openSSE(t, ctx, "/v1/admin/stream", adm2)
	s2.nextEvent(t) // pending_counts snapshot for tenant 2
	c2 := e.buy(t, devseed.Product5ID, 1)
	e.simulate(t, c2.Payu.Fields["txnid"], "success")
	lines := make(chan string, 64)
	go func() {
		for {
			l, err := s2.rd.ReadString('\n')
			if err != nil {
				close(lines)
				return
			}
			lines <- l
		}
	}()
	deadline := time.After(700 * time.Millisecond)
loop:
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				break loop
			}
			if strings.Contains(l, c2.OrderID) {
				t.Fatalf("tenant-2 admin stream leaked a tenant-1 event: %s", l)
			}
		case <-deadline:
			break loop
		}
	}
}

// ---- hardening: webhook replay, amount mismatch, bad hash ----

func signedForm(txn, status, amount, mih string) url.Values {
	f := map[string]string{"key": rKey, "txnid": txn, "amount": amount, "productinfo": "x", "firstname": "A",
		"email": "n@e.com", "udf1": "", "status": status, "mihpayid": mih}
	f["hash"] = payments.ResponseHash(rSalt, f)
	v := url.Values{}
	for k, val := range f {
		v.Set(k, val)
	}
	return v
}

func (e *renv) postForm(t *testing.T, v url.Values) int {
	resp, err := http.PostForm(e.srv.URL+"/v1/webhooks/payu", v)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func (e *renv) totals(t *testing.T) (int64, int) {
	_, b, _ := e.do(t, "GET", "/v1/campaigns/demo", nil, nil)
	var m struct {
		Total int64 `json:"total_paise"`
		Packs int   `json:"packs_sold"`
	}
	must2(t, json.Unmarshal(b, &m))
	return m.Total, m.Packs
}

func TestWebhookReplayAmountMismatchAndBadHash(t *testing.T) {
	e := newReal(t, nil)
	c := e.buy(t, devseed.Product5ID, 2) // 1000.00
	txn := c.Payu.Fields["txnid"]
	if code := e.postForm(t, signedForm(txn, "success", "1.00", "m1")); code != 200 {
		t.Fatalf("mismatch webhook code %d (must answer 200, never explain)", code)
	}
	if tot, _ := e.totals(t); tot != 0 {
		t.Fatalf("amount mismatch credited %d", tot)
	}
	_, b, _ := e.do(t, "GET", "/v1/orders/"+c.OrderID+"?t="+url.QueryEscape(c.TrackToken), nil, nil)
	if !strings.Contains(string(b), "payment_initiated") {
		t.Fatalf("mismatched payment moved the order: %s", b)
	}
	bad := signedForm(txn, "success", "1000.00", "m2")
	bad.Set("hash", strings.Repeat("0", 128))
	if code := e.postForm(t, bad); code != 400 {
		t.Fatalf("bad hash: %d", code)
	}
	good := signedForm(txn, "success", "1000.00", "m3")
	for i := 0; i < 4; i++ { // replay x4 (PayU retries)
		if code := e.postForm(t, good); code != 200 {
			t.Fatalf("replay %d: %d", i, code)
		}
	}
	if tot, packs := e.totals(t); tot != 100000 || packs != 2 {
		t.Fatalf("replay double counted: total=%d packs=%d", tot, packs)
	}
	rows, _ := e.st.Ledger.ListByMahal(context.Background(), devseed.MahalID, devseed.CampaignID)
	sales := 0
	for _, r := range rows {
		if r.Type == domain.LedgerSale {
			sales++
		}
	}
	if sales != 1 {
		t.Fatalf("%d sale ledger rows", sales)
	}
	// a late "failure" for an already paid order must not undo it
	e.postForm(t, signedForm(txn, "failure", "1000.00", "m4"))
	if _, b, _ = e.do(t, "GET", "/v1/orders/"+c.OrderID+"?t="+url.QueryEscape(c.TrackToken), nil, nil); !strings.Contains(string(b), `"paid"`) {
		t.Fatalf("late failure flipped paid order: %s", b)
	}
	// foreign txnid is ignored with 200
	if code := e.postForm(t, url.Values{"txnid": {"OTHER-1"}, "status": {"success"}}); code != 200 {
		t.Errorf("foreign txn: %d", code)
	}
}

// ---- hardening: rate limiter, logs, limits, error text ----

func TestRateLimiterIgnoresSpoofedForwardedFor(t *testing.T) {
	e := newReal(t, func(c *config.Config, d *Deps) { d.WriteRatePerMin, d.WriteBurst = 1, 3 })
	limited := 0
	for i := 0; i < 12; i++ {
		h := idem()
		h["X-Forwarded-For"] = fmt.Sprintf("10.9.8.%d", i) // fresh "client" each time
		if code, _, _ := e.do(t, "POST", "/v1/orders", orderBody("demo", devseed.Product5ID, 1), h); code == 429 {
			limited++
		}
	}
	if limited < 8 {
		t.Fatalf("X-Forwarded-For bypassed the limiter without TRUST_PROXY (%d limited of 12)", limited)
	}
	// behind a trusted proxy the right-most entry (appended by the proxy) is the key
	p := newReal(t, func(c *config.Config, d *Deps) { c.TrustProxy = true; d.WriteRatePerMin, d.WriteBurst = 1, 3 })
	limited = 0
	for i := 0; i < 12; i++ {
		h := idem()
		h["X-Forwarded-For"] = fmt.Sprintf("1.2.3.%d, 203.0.113.9", i) // spoofed left part, same real client
		if code, _, _ := p.do(t, "POST", "/v1/orders", orderBody("demo", devseed.Product5ID, 1), h); code == 429 {
			limited++
		}
	}
	if limited < 8 {
		t.Fatalf("trusted-proxy limiter keyed on spoofable entry (%d limited)", limited)
	}
}

func TestAccessTokenAndDevParamsNeverLogged(t *testing.T) {
	e := newReal(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.srv.URL+"/v1/volunteers/stream?access_token=SUPERSECRETTOKEN123&dev_uid=SECRETUID", nil)
	resp, err := http.DefaultClient.Do(req)
	if err == nil {
		resp.Body.Close()
	}
	e.do(t, "GET", "/v1/admin/stream?access_token=SUPERSECRETTOKEN123", nil, nil)
	e.do(t, "GET", "/v1/orders/x?t=TRACKSECRETVALUE", nil, nil)
	time.Sleep(100 * time.Millisecond)
	logs := e.logs.String()
	for _, s := range []string{"SUPERSECRETTOKEN123", "SECRETUID", "TRACKSECRETVALUE"} {
		if strings.Contains(logs, s) {
			t.Fatalf("secret %q reached the logs:\n%s", s, logs)
		}
	}
	// Access logs (method/path/ip) are intentionally off; only errors and auth diagnostics are logged.
	if strings.Contains(logs, "/v1/admin/stream") {
		t.Fatalf("request paths must not be logged:\n%s", logs)
	}
}

func TestBodyLimitsAndErrorTextDoNotLeak(t *testing.T) {
	e := newReal(t, nil)
	big := orderBody("demo", devseed.Product5ID, 1)
	big["buyer_name"] = strings.Repeat("a", 100<<10)
	if code, _, _ := e.do(t, "POST", "/v1/orders", big, idem()); code != 400 {
		t.Errorf("oversized JSON: %d", code)
	}
	resp, err := http.Post(e.srv.URL+"/v1/webhooks/payu", "application/x-www-form-urlencoded", strings.NewReader("txnid=RC-X&junk="+strings.Repeat("z", 300<<10)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("oversized webhook: %d", resp.StatusCode)
	}
	// campaign in another state: error must not reveal the configured state code
	code, b, _ := e.do(t, "POST", "/v1/orders", orderBody("tn", "prod-tn", 1), idem())
	if code != 400 || strings.Contains(string(b), "KL") || strings.Contains(string(b), "TN") {
		t.Errorf("state gate: %d %s", code, b)
	}
	// unknown campaign / malformed JSON / unknown routes: generic envelopes
	if code, b, _ = e.do(t, "GET", "/v1/campaigns/nope", nil, nil); code != 404 || !strings.Contains(string(b), `"not_found"`) {
		t.Errorf("unknown campaign: %d %s", code, b)
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/v1/orders", strings.NewReader("{not json"))
	req.Header.Set("Idempotency-Key", "k-mal")
	r2, _ := http.DefaultClient.Do(req)
	var bb bytes.Buffer
	_, _ = bb.ReadFrom(r2.Body)
	r2.Body.Close()
	if r2.StatusCode != 400 || strings.Contains(bb.String(), "invalid character") {
		t.Errorf("malformed JSON leaks decoder text: %d %s", r2.StatusCode, bb.String())
	}
}

func TestHubScopesAreReclaimed(t *testing.T) {
	now := time.Now()
	var mu sync.Mutex
	h := realtime.NewHub(realtime.Options{IdleTTL: time.Minute, Now: func() time.Time { mu.Lock(); defer mu.Unlock(); return now }})
	for i := 0; i < 500; i++ {
		h.Publish(fmt.Sprintf("order:%d", i), "status", map[string]string{"status": "paid"})
	}
	if n, _, _ := h.Stats(); n != 500 {
		t.Fatalf("scopes %d", n)
	}
	mu.Lock()
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	if removed := h.GC(); removed != 500 {
		t.Fatalf("GC removed %d", removed)
	}
	if n, _, _ := h.Stats(); n != 0 {
		t.Fatalf("scopes after GC %d", n)
	}
}
