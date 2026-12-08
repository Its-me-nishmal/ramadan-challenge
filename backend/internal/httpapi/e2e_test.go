package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/config"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/ports"
	"ramadanchallenge/internal/realtime"
)

const (
	tKey  = "mkey"
	tSalt = "msalt"
)

// ---- fakes (only ports types) ----

type fakeCampaigns struct {
	ports.CampaignRepo
	c domain.Campaign
}

func (f *fakeCampaigns) BySlug(ctx context.Context, slug string) (*domain.Campaign, error) {
	if slug != f.c.Slug {
		return nil, ports.ErrNotFound
	}
	c := f.c
	return &c, nil
}
func (f *fakeCampaigns) ByID(ctx context.Context, id string) (*domain.Campaign, error) {
	return f.BySlug(ctx, f.c.Slug)
}
func (f *fakeCampaigns) ListByMahal(ctx context.Context, m string) ([]domain.Campaign, error) {
	if m == f.c.MahalID {
		return []domain.Campaign{f.c}, nil
	}
	return nil, nil
}

type fakePayments struct {
	ports.PaymentRepo
	mu sync.Mutex
	m  map[string]domain.Payment
}

func (f *fakePayments) ByTxnID(ctx context.Context, t string) (*domain.Payment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.m[t]; ok {
		return &p, nil
	}
	return nil, ports.ErrNotFound
}

type fakeVols struct {
	ports.VolunteerRepo
	mu sync.Mutex
	vs []domain.Volunteer
}

func (f *fakeVols) Create(ctx context.Context, v *domain.Volunteer) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range f.vs {
		if e.RefCode == v.RefCode {
			return ports.ErrDuplicate
		}
	}
	f.vs = append(f.vs, *v)
	return nil
}
func (f *fakeVols) find(fn func(domain.Volunteer) bool) (*domain.Volunteer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range f.vs {
		if fn(v) {
			v := v
			return &v, nil
		}
	}
	return nil, ports.ErrNotFound
}
func (f *fakeVols) ByRef(ctx context.Context, r string) (*domain.Volunteer, error) {
	return f.find(func(v domain.Volunteer) bool { return v.RefCode == r })
}
func (f *fakeVols) ByFirebaseUID(ctx context.Context, u string) (*domain.Volunteer, error) {
	return f.find(func(v domain.Volunteer) bool { return v.FirebaseUID == u })
}
func (f *fakeVols) ByID(ctx context.Context, id string) (*domain.Volunteer, error) {
	return f.find(func(v domain.Volunteer) bool { return v.ID == id })
}
func (f *fakeVols) Leaderboard(ctx context.Context, c string, n int) ([]ports.LeaderRow, error) {
	return nil, nil
}

type fakeOrderRepo struct{ ports.OrderRepo }

func (fakeOrderRepo) List(ctx context.Context, f ports.OrderFilter) ([]domain.Order, error) {
	return nil, nil
}

type fakePayouts struct {
	ports.PayoutRepo
	p domain.SupplierPayout
}

func (f fakePayouts) ByID(ctx context.Context, id string) (*domain.SupplierPayout, error) {
	if id != f.p.ID {
		return nil, ports.ErrNotFound
	}
	p := f.p
	return &p, nil
}

type fakeMahals struct{ ports.MahalDirectory }

func (fakeMahals) ResolveAdminByPhone(ctx context.Context, phone string) (*domain.AdminRef, error) {
	return nil, ports.ErrNotFound
}

func (fakeMahals) Mahal(ctx context.Context, id string) (*domain.MahalRef, error) {
	return &domain.MahalRef{ID: id, Name: "Test Mahal"}, nil
}

type fakeAudit struct {
	ports.AuditRepo
}

// fakeOrders is a minimal OrderService: enough lifecycle to prove HTTP + webhook + SSE wiring.
type fakeOrders struct {
	ports.OrderService
	hub  ports.Hub
	pay  *fakePayments
	camp domain.Campaign

	mu     sync.Mutex
	orders map[string]*domain.Order
	tokens map[string]string
	seen   map[string]bool
	total  int64
	seq    int
}

func (f *fakeOrders) Create(ctx context.Context, in ports.CreateOrderInput) (*ports.CreateOrderResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	id := fmt.Sprintf("ord%d", f.seq)
	o := &domain.Order{ID: id, CampaignID: f.camp.ID, MahalID: f.camp.MahalID, ProductID: in.ProductID, Qty: in.Qty,
		AmountPaise: int64(in.Qty) * 50000, Buyer: domain.Buyer{Name: in.BuyerName, Phone: in.BuyerPhone, ShowName: in.ShowName},
		Channel: domain.ChannelOnline, Status: domain.OrderPaymentInitiated, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	f.orders[id] = o
	f.tokens[id] = "tok-" + id
	p := domain.Payment{ID: "pay" + id, OrderID: id, TxnID: "RC-t-" + id, AmountPaise: o.AmountPaise, Status: domain.PaymentInitiated}
	f.pay.mu.Lock()
	f.pay.m[p.TxnID] = p
	f.pay.mu.Unlock()
	return &ports.CreateOrderResult{Order: *o, Payment: p, TrackToken: f.tokens[id]}, nil
}

func (f *fakeOrders) OnPayment(ctx context.Context, ev ports.PaymentEvent) error {
	f.mu.Lock()
	if f.seen[ev.EventID] {
		f.mu.Unlock()
		return nil
	}
	f.seen[ev.EventID] = true
	var o *domain.Order
	for _, c := range f.orders {
		if "RC-t-"+c.ID == ev.TxnID {
			o = c
		}
	}
	if o == nil {
		f.mu.Unlock()
		return ports.ErrNotFound
	}
	if ev.AmountPaise != o.AmountPaise {
		f.mu.Unlock()
		return ports.ErrInvalid
	}
	now := time.Now().UTC()
	o.Status, o.UpdatedAt = domain.OrderPaid, now
	f.total += o.AmountPaise
	total, qty := f.total, o.Qty
	f.mu.Unlock()
	f.hub.Publish("order:"+o.ID, "status", map[string]any{"status": "paid", "at": now})
	f.hub.Publish("camp:"+f.camp.ID, "total", map[string]any{"total_paise": total, "packs_sold": qty, "delta_paise": o.AmountPaise})
	return nil
}

func (f *fakeOrders) GetPublic(ctx context.Context, id, tok string) (*domain.Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.orders[id]
	if !ok || tok == "" || tok != f.tokens[id] {
		return nil, ports.ErrNotFound
	}
	c := *o
	return &c, nil
}

type fakeCampSvc struct {
	ports.CampaignService
	camp domain.Campaign
}

func (f fakeCampSvc) Snapshot(ctx context.Context, slug string) (*ports.CampaignSnapshot, error) {
	if slug != f.camp.Slug {
		return nil, ports.ErrNotFound
	}
	return &ports.CampaignSnapshot{Campaign: f.camp, GoalQty: 100, Products: []ports.ProductView{{ID: "p1", NameEN: "Pack", PricePaise: 50000, StockLeft: 10}}}, nil
}

func (f fakeCampSvc) Pending(ctx context.Context, a ports.Actor, cid string) (*ports.PendingBoard, error) {
	return &ports.PendingBoard{PaidNotPacked: 2}, nil
}

type env struct {
	srv    *httptest.Server
	hub    *realtime.Hub
	orders *fakeOrders
	cfg    *config.Config
	gw     *payments.PayU
}

func newEnv(t *testing.T, mod func(*Deps)) *env {
	t.Helper()
	camp := domain.Campaign{ID: "c1", MahalID: "m1", Slug: "abc", TitleEN: "ABC Mahal", Status: domain.CampaignLive, VolunteerRegOpen: true}
	hub := realtime.NewHub(realtime.Options{})
	pay := &fakePayments{m: map[string]domain.Payment{}}
	orders := &fakeOrders{hub: hub, pay: pay, camp: camp, orders: map[string]*domain.Order{}, tokens: map[string]string{}, seen: map[string]bool{}}
	cfg := &config.Config{Env: "dev", CORSOrigins: []string{"http://web.test"}, PublicBaseURL: "http://web.test",
		PGReturnURL: "http://api.test/v1/payu/return", AuthDevBypass: true, FeeBPS: 500, StateCode: "KL"}
	gw := payments.NewPayU(payments.Config{Key: tKey, Salt: tSalt, ReturnURL: cfg.PGReturnURL, TestMode: true})
	vols := &fakeVols{}
	st := ports.Store{Campaigns: &fakeCampaigns{c: camp}, Payments: pay, Volunteers: vols, Orders: fakeOrderRepo{},
		Payouts: fakePayouts{p: domain.SupplierPayout{ID: "po1", MahalID: "m1", CampaignID: "c1", UTR: "UTR1", GrossPaise: 100000, OurFeePaise: 5000, PayoutPaise: 95000, OrderIDs: []string{}}},
		Mahals:  fakeMahals{}, Audit: fakeAudit{}}
	d := Deps{Cfg: cfg, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Orders: orders, Campaigns: fakeCampSvc{camp: camp},
		Hub: hub, Gateway: gw, Heartbeat: 50 * time.Millisecond,
		Auth: auth.NewAuthenticator(nil, []string{"boss"}, fakeMahals{}, vols, false, true)}
	if mod != nil {
		mod(&d)
	}
	srv := httptest.NewServer(New(d))
	t.Cleanup(srv.Close)
	return &env{srv: srv, hub: hub, orders: orders, cfg: cfg, gw: gw}
}

func (e *env) do(t *testing.T, method, path string, body any, hdr map[string]string) (*http.Response, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

type sse struct {
	resp *http.Response
	rd   *bufio.Reader
}

func (e *env) openSSE(t *testing.T, ctx context.Context, path string, hdr map[string]string) *sse {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.srv.URL+path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return &sse{resp, bufio.NewReader(resp.Body)}
}

type frame struct {
	ID, Event, Data string
}

// next returns the next non-comment frame.
func (s *sse) next(t *testing.T) frame {
	t.Helper()
	var f frame
	got := false
	for {
		l, err := s.rd.ReadString('\n')
		if err != nil {
			t.Fatalf("sse read: %v", err)
		}
		l = strings.TrimRight(l, "\n")
		switch {
		case l == "":
			if got {
				return f
			}
		case strings.HasPrefix(l, ":"):
		case strings.HasPrefix(l, "id: "):
			f.ID, got = l[4:], true
		case strings.HasPrefix(l, "event: "):
			f.Event, got = l[7:], true
		case strings.HasPrefix(l, "data: "):
			f.Data, got = l[6:], true
		case strings.HasPrefix(l, "retry: "):
			got = true
			f.Event = "retry"
		}
	}
}

func (s *sse) nextEvent(t *testing.T) frame {
	for {
		if f := s.next(t); f.Event != "retry" {
			return f
		}
	}
}

func signedWebhook(txnid, status, amount, mih string) url.Values {
	f := map[string]string{"key": tKey, "txnid": txnid, "amount": amount, "productinfo": "Dates pack x2", "firstname": "Asha",
		"email": "noreply@example.com", "udf1": "x", "status": status, "mihpayid": mih}
	f["hash"] = payments.ResponseHash(tSalt, f)
	v := url.Values{}
	for k, val := range f {
		v.Set(k, val)
	}
	return v
}

func (e *env) webhook(t *testing.T, v url.Values) int {
	resp, err := http.PostForm(e.srv.URL+"/v1/webhooks/payu", v)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// ---- tests ----

func TestE2ECreateOrderWebhookSSEAndReplay(t *testing.T) {
	e := newEnv(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	campStream := e.openSSE(t, ctx, "/v1/campaigns/abc/stream", nil)
	if f := campStream.nextEvent(t); f.Event != "snapshot" || !strings.Contains(f.Data, `"goal_qty":100`) || !strings.Contains(f.Data, `"products"`) {
		t.Fatalf("camp snapshot: %+v", f)
	}

	// create order
	resp, body := e.do(t, "POST", "/v1/orders", map[string]any{"campaign_slug": "abc", "product_id": "p1", "qty": 2,
		"buyer_name": "Asha", "buyer_phone": "9876543210", "pickup_point": "Main gate", "show_name": true}, map[string]string{"Idempotency-Key": "k1"})
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	var created struct {
		OrderID    string `json:"order_id"`
		TrackToken string `json:"track_token"`
		Payu       struct {
			ActionURL string            `json:"action_url"`
			Fields    map[string]string `json:"fields"`
		} `json:"payu"`
	}
	json.Unmarshal(body, &created)
	if created.OrderID == "" || created.TrackToken == "" || created.Payu.Fields["hash"] == "" || created.Payu.Fields["amount"] != "1000.00" {
		t.Fatalf("bad create body: %s", body)
	}
	if !strings.Contains(created.Payu.Fields["surl"], "o="+created.OrderID) || !strings.Contains(created.Payu.Fields["surl"], "t="+created.TrackToken) {
		t.Fatalf("surl missing order context: %s", created.Payu.Fields["surl"])
	}
	txn := created.Payu.Fields["txnid"]

	// buyer tracking stream (token required)
	if r, _ := e.do(t, "GET", "/v1/orders/"+created.OrderID+"/stream?t=wrong", nil, nil); r.StatusCode != 404 {
		t.Fatalf("stream with bad token: %d", r.StatusCode)
	}
	orderStream := e.openSSE(t, ctx, "/v1/orders/"+created.OrderID+"/stream?t="+created.TrackToken, nil)
	if f := orderStream.nextEvent(t); f.Event != "status" || !strings.Contains(f.Data, "payment_initiated") {
		t.Fatalf("order initial: %+v", f)
	}

	// tampered webhook is rejected, no state change
	bad := signedWebhook(txn, "success", "1000.00", "7001")
	bad.Set("amount", "1.00")
	if c := e.webhook(t, bad); c != 400 {
		t.Fatalf("tampered webhook: %d", c)
	}
	// foreign txnid ignored with 200
	if c := e.webhook(t, url.Values{"txnid": {"ORD-1"}, "hash": {"x"}}); c != 200 {
		t.Fatalf("foreign: %d", c)
	}
	// valid success webhook
	good := signedWebhook(txn, "success", "1000.00", "7001")
	if c := e.webhook(t, good); c != 200 {
		t.Fatalf("webhook: %d", c)
	}

	of := orderStream.nextEvent(t)
	if of.Event != "status" || !strings.Contains(of.Data, `"paid"`) || of.ID == "" {
		t.Fatalf("order stream: %+v", of)
	}
	cf := campStream.nextEvent(t)
	if cf.Event != "total" || !strings.Contains(cf.Data, `"total_paise":100000`) {
		t.Fatalf("camp stream: %+v", cf)
	}

	// webhook replay: still 200, no second event
	if c := e.webhook(t, good); c != 200 {
		t.Fatalf("replay: %d", c)
	}

	// replay via Last-Event-ID: publish two more, reconnect from the first id
	e.hub.Publish("camp:c1", "stock", map[string]any{"product_id": "p1", "stock_left": 8})
	e.hub.Publish("camp:c1", "stock", map[string]any{"product_id": "p1", "stock_left": 7})
	if f := campStream.nextEvent(t); f.Event != "stock" { // drain what this client already got
		t.Fatalf("%+v", f)
	}
	campStream.nextEvent(t)
	re := e.openSSE(t, ctx, "/v1/campaigns/abc/stream", map[string]string{"Last-Event-ID": cf.ID})
	r1, r2 := re.nextEvent(t), re.nextEvent(t)
	if r1.Event != "stock" || !strings.Contains(r1.Data, `"stock_left":8`) || r2.Event != "stock" || !strings.Contains(r2.Data, `"stock_left":7`) {
		t.Fatalf("replay frames: %+v %+v", r1, r2)
	}

	// tracking page read + terminal status closes the stream
	r, b := e.do(t, "GET", "/v1/orders/"+created.OrderID+"?t="+created.TrackToken, nil, nil)
	if r.StatusCode != 200 || !strings.Contains(string(b), `"status":"paid"`) || strings.Contains(string(b), "9876543210") {
		t.Fatalf("get order: %d %s", r.StatusCode, b)
	}
	e.hub.Publish("order:"+created.OrderID, "status", map[string]any{"status": "collected", "at": time.Now()})
	if f := orderStream.nextEvent(t); !strings.Contains(f.Data, "collected") {
		t.Fatalf("%+v", f)
	}
	if _, err := orderStream.rd.ReadString('\n'); err == nil {
		t.Fatal("order stream should close after terminal status")
	}
}

func TestOrderValidationAndIdempotencyHeader(t *testing.T) {
	e := newEnv(t, nil)
	cases := []struct {
		name string
		body map[string]any
		hdr  map[string]string
	}{
		{"no idem", map[string]any{"campaign_slug": "abc", "product_id": "p", "qty": 1, "buyer_name": "A", "buyer_phone": "9876543210"}, nil},
		{"bad qty", map[string]any{"campaign_slug": "abc", "product_id": "p", "qty": 0, "buyer_name": "A", "buyer_phone": "9876543210"}, map[string]string{"Idempotency-Key": "a"}},
		{"bad phone", map[string]any{"campaign_slug": "abc", "product_id": "p", "qty": 1, "buyer_name": "A", "buyer_phone": "12"}, map[string]string{"Idempotency-Key": "a"}},
	}
	for _, c := range cases {
		r, b := e.do(t, "POST", "/v1/orders", c.body, c.hdr)
		var eb errBody
		json.Unmarshal(b, &eb)
		if r.StatusCode != 400 || eb.Error.Code != "invalid_input" || r.Header.Get("X-Request-Id") == "" {
			t.Errorf("%s: %d %s", c.name, r.StatusCode, b)
		}
	}
	if r, b := e.do(t, "GET", "/v1/campaigns/nope", nil, nil); r.StatusCode != 404 || !strings.Contains(string(b), `"code":"not_found"`) {
		t.Fatalf("%d %s", r.StatusCode, b)
	}
}

func TestAuthGates(t *testing.T) {
	e := newEnv(t, nil)
	dev := func(role, mahal string) map[string]string {
		return map[string]string{"X-Dev-Role": role, "X-Dev-Mahal": mahal, "X-Dev-Volunteer": "v1", "X-Dev-UID": "u1"}
	}
	for path, want := range map[string]int{"/v1/admin/pending": 401, "/v1/volunteers/me": 401, "/v1/super/gst-meter": 401} {
		if r, _ := e.do(t, "GET", path, nil, nil); r.StatusCode != want {
			t.Errorf("%s anon: %d", path, r.StatusCode)
		}
	}
	if r, _ := e.do(t, "GET", "/v1/super/audit", nil, dev("mahal_admin", "m1")); r.StatusCode != 403 {
		t.Errorf("admin on super route: %d", r.StatusCode)
	}
	r, b := e.do(t, "GET", "/v1/admin/pending", nil, dev("mahal_admin", "m1"))
	if r.StatusCode != 200 || !strings.Contains(string(b), `"paid_not_packed":2`) {
		t.Errorf("admin pending: %d %s", r.StatusCode, b)
	}
	// access_token is refused on plain REST routes
	if r, _ := e.do(t, "GET", "/v1/admin/pending?access_token=boss", nil, nil); r.StatusCode != 401 {
		t.Errorf("query token on REST: %d", r.StatusCode)
	}
	// production ignores dev headers
	prod := newEnv(t, func(d *Deps) { d.Auth = auth.NewAuthenticator(nil, nil, fakeMahals{}, &fakeVols{}, true, true) })
	if r, _ := prod.do(t, "GET", "/v1/admin/pending", nil, dev("mahal_admin", "m1")); r.StatusCode != 401 {
		t.Errorf("dev bypass in production: %d", r.StatusCode)
	}
}

type tokVerifier struct{}

func (tokVerifier) Verify(ctx context.Context, tok string) (*auth.Token, error) {
	if tok == "boss" {
		return &auth.Token{UID: "boss"}, nil
	}
	return nil, auth.ErrSignature
}

func TestSSEAccessTokenFallbackOnlyOnStreams(t *testing.T) {
	e := newEnv(t, func(d *Deps) {
		d.Auth = auth.NewAuthenticator(tokVerifier{}, []string{"boss"}, fakeMahals{}, &fakeVols{}, true, false)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if r, _ := e.do(t, "GET", "/v1/super/stream", nil, nil); r.StatusCode != 401 {
		t.Fatalf("no token: %d", r.StatusCode)
	}
	s := e.openSSE(t, ctx, "/v1/super/stream?access_token=boss", nil)
	if s.resp.StatusCode != 200 {
		t.Fatalf("stream with access_token: %d", s.resp.StatusCode)
	}
	if r, _ := e.do(t, "GET", "/v1/super/audit?access_token=boss", nil, nil); r.StatusCode != 401 {
		t.Fatalf("REST must not accept access_token: %d", r.StatusCode)
	}
}

func TestRateLimitOnOrders(t *testing.T) {
	e := newEnv(t, func(d *Deps) { d.WriteBurst = 3; d.WriteRatePerMin = 1 })
	codes := map[int]int{}
	for i := 0; i < 6; i++ {
		r, _ := e.do(t, "POST", "/v1/orders", map[string]any{}, nil)
		codes[r.StatusCode]++
	}
	if codes[429] != 3 || codes[400] != 3 {
		t.Fatalf("codes: %v", codes)
	}
}

func TestCORSAndBodyLimit(t *testing.T) {
	e := newEnv(t, nil)
	r, _ := e.do(t, "OPTIONS", "/v1/orders", nil, map[string]string{"Origin": "http://web.test", "Access-Control-Request-Method": "POST"})
	if r.StatusCode != 204 || r.Header.Get("Access-Control-Allow-Origin") != "http://web.test" || !strings.Contains(r.Header.Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Fatalf("preflight: %d %v", r.StatusCode, r.Header)
	}
	r, _ = e.do(t, "GET", "/healthz", nil, map[string]string{"Origin": "http://evil.test"})
	if r.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("foreign origin allowed")
	}
	big := strings.Repeat("a", 70<<10)
	r, _ = e.do(t, "POST", "/v1/orders", map[string]any{"buyer_name": big}, map[string]string{"Idempotency-Key": "x"})
	if r.StatusCode != 400 {
		t.Fatalf("oversize body: %d", r.StatusCode)
	}
}

func TestPayuReturnRedirect(t *testing.T) {
	e := newEnv(t, nil)
	r, _ := e.do(t, "GET", "/v1/payu/return?o=ord9&t=tok%209", nil, nil)
	if r.StatusCode != 303 || r.Header.Get("Location") != "http://web.test/o/ord9?t=tok+9" {
		t.Fatalf("%d %s", r.StatusCode, r.Header.Get("Location"))
	}
	// PayU POSTs back with txnid only
	e.orders.Create(context.Background(), ports.CreateOrderInput{Qty: 1})
	req, _ := http.NewRequest("POST", e.srv.URL+"/v1/payu/return", strings.NewReader("txnid=RC-t-ord1&status=success"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, _ := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "http://web.test/o/ord1" {
		t.Fatalf("%d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestVolunteerRegisterOGAndStatement(t *testing.T) {
	e := newEnv(t, nil)
	hdr := map[string]string{"X-Dev-UID": "firebase-v1", "X-Dev-Phone": "+919999999999"}
	r, b := e.do(t, "POST", "/v1/volunteers/register", map[string]any{"campaign_slug": "abc", "name": "Rafi"}, hdr)
	if r.StatusCode != 201 {
		t.Fatalf("register: %d %s", r.StatusCode, b)
	}
	var v domain.Volunteer
	json.Unmarshal(b, &v)
	if len(v.RefCode) != 6 || strings.Contains(string(b), "firebase-v1") {
		t.Fatalf("volunteer: %s", b)
	}
	// idempotent
	r, b = e.do(t, "POST", "/v1/volunteers/register", map[string]any{"campaign_slug": "abc", "name": "Rafi"}, hdr)
	var v2 domain.Volunteer
	json.Unmarshal(b, &v2)
	if r.StatusCode != 200 || v2.RefCode != v.RefCode {
		t.Fatalf("re-register: %d %s", r.StatusCode, b)
	}
	// OG image
	r, b = e.do(t, "GET", "/v1/og/v/"+v.RefCode+".png", nil, nil)
	img, err := png.Decode(strings.NewReader(string(b)))
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" || err != nil || img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 630 {
		t.Fatalf("og: %d %v", r.StatusCode, err)
	}
	if r, _ := e.do(t, "GET", "/v1/og/v/unknown.png", nil, nil); r.StatusCode != 404 {
		t.Fatalf("og unknown: %d", r.StatusCode)
	}
	// statement: owner ok, other mahal gets 404
	admin := func(m string) map[string]string {
		return map[string]string{"X-Dev-Role": "mahal_admin", "X-Dev-Mahal": m}
	}
	r, b = e.do(t, "GET", "/v1/admin/payouts/po1/statement", nil, admin("m1"))
	if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") || !strings.Contains(string(b), "UTR1") || !strings.Contains(string(b), "INR 950.00") {
		t.Fatalf("statement: %d %s", r.StatusCode, b)
	}
	if r, _ := e.do(t, "GET", "/v1/admin/payouts/po1/statement", nil, admin("m2")); r.StatusCode != 404 {
		t.Fatalf("cross-tenant statement: %d", r.StatusCode)
	}
}

func TestRecoverAndRequestID(t *testing.T) {
	e := newEnv(t, func(d *Deps) { d.Campaigns = nil }) // nil service => panic in handler
	r, b := e.do(t, "GET", "/v1/campaigns/abc", nil, map[string]string{"X-Request-Id": "req-123"})
	if r.StatusCode != 500 || r.Header.Get("X-Request-Id") != "req-123" || !strings.Contains(string(b), `"code":"internal"`) || strings.Contains(string(b), "nil") {
		t.Fatalf("%d %s", r.StatusCode, b)
	}
	// still serving afterwards
	if r, _ := e.do(t, "GET", "/healthz", nil, nil); r.StatusCode != 200 {
		t.Fatal("server died after panic")
	}
}
