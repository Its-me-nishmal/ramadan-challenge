package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
	"ramadanchallenge/internal/store/storetest"
)

// ---- fakes ----

type pubEvent struct {
	Scope, Type string
	Data        json.RawMessage
}

type fakeHub struct {
	mu     sync.Mutex
	events []pubEvent
}

func (h *fakeHub) Publish(scope, typ string, data any) {
	b, _ := json.Marshal(data)
	h.mu.Lock()
	h.events = append(h.events, pubEvent{scope, typ, b})
	h.mu.Unlock()
}
func (h *fakeHub) Subscribe(string, int64) (<-chan domain.Event, bool, func()) {
	return nil, false, func() {}
}
func (h *fakeHub) find(scope, typ string) []pubEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []pubEvent
	for _, e := range h.events {
		if e.Scope == scope && e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}
func (h *fakeHub) reset() { h.mu.Lock(); h.events = nil; h.mu.Unlock() }

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

const price = 50000 // Rs 500

type env struct {
	t     *testing.T
	st    *ports.Store
	hub   *fakeHub
	clk   *fakeClock
	svc   *Services
	camp  domain.Campaign
	prod  domain.Product
	vol   domain.Volunteer
	admin ports.Actor
	other ports.Actor
	super ports.Actor
	ctx   context.Context
}

func newEnv(t *testing.T, stock, goal int) *env {
	t.Helper()
	st := storetest.New()
	hub := &fakeHub{}
	clk := &fakeClock{t: time.Date(2027, 2, 10, 10, 0, 0, 0, time.UTC)}
	e := &env{t: t, st: st, hub: hub, clk: clk, ctx: context.Background()}
	e.svc = New(st, hub, nil, clk, Config{TrackSecret: []byte("secret")})
	e.camp = domain.Campaign{ID: "c1", MahalID: "m1", Slug: "dates-m1", StateCode: "KL", GoalQty: goal, Status: domain.CampaignLive,
		PickupPoints: []string{"Masjid", "Hall"}, StartsAt: clk.t.Add(-time.Hour), EndsAt: clk.t.Add(24 * time.Hour), CreatedAt: clk.t}
	e.prod = domain.Product{ID: "p1", CampaignID: "c1", NameEN: "Dates", PricePaise: price, StockLimit: stock, Active: true}
	e.vol = domain.Volunteer{ID: "v1", CampaignID: "c1", Name: "Vol One", RefCode: "VOL1", FirebaseUID: "u-v1", Status: "active"}
	must(t, st.Campaigns.Create(e.ctx, &e.camp))
	must(t, st.Products.Create(e.ctx, &e.prod))
	must(t, st.Volunteers.Create(e.ctx, &e.vol))
	e.admin = ports.Actor{Role: ports.RoleMahalAdmin, UID: "adm1", MahalID: "m1"}
	e.other = ports.Actor{Role: ports.RoleMahalAdmin, UID: "adm2", MahalID: "m2"}
	e.super = ports.Actor{Role: ports.RoleSuper, UID: "root"}
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

var keySeq int64

func (e *env) create(qty int, opts ...func(*ports.CreateOrderInput)) (*ports.CreateOrderResult, error) {
	in := ports.CreateOrderInput{CampaignSlug: "dates-m1", ProductID: "p1", Qty: qty, BuyerName: "Asha Nair", BuyerPhone: "9876543210",
		PickupPoint: "Masjid", ShowName: true, IdempotencyKey: fmt.Sprintf("k-%d", atomic.AddInt64(&keySeq, 1))}
	for _, o := range opts {
		o(&in)
	}
	return e.svc.Orders.Create(e.ctx, in)
}

func (e *env) pay(res *ports.CreateOrderResult, eventID string) error {
	return e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: eventID, Kind: ports.PayEventSuccess, AmountPaise: res.Payment.AmountPaise, PayURef: "mihpay1"})
}

func (e *env) paidOrder(qty int, opts ...func(*ports.CreateOrderInput)) *ports.CreateOrderResult {
	e.t.Helper()
	res, err := e.create(qty, opts...)
	must(e.t, err)
	must(e.t, e.pay(res, "ev-"+res.Order.ID))
	return res
}

func (e *env) product() domain.Product {
	p, err := e.st.Products.ByID(e.ctx, "p1")
	must(e.t, err)
	return *p
}

func (e *env) ledger(typ domain.LedgerType) (n int, sum domain.Paise) {
	rows, err := e.st.Ledger.ListByMahal(e.ctx, "m1", "c1")
	must(e.t, err)
	for _, r := range rows {
		if r.Type == typ {
			n++
			sum += r.AmountPaise
		}
	}
	return
}

func (e *env) order(id string) domain.Order {
	o, err := e.st.Orders.ByID(e.ctx, id)
	must(e.t, err)
	return *o
}

// ---- state machine ----

func TestStateMachineExhaustive(t *testing.T) {
	type pair struct{ from, to S }
	online := map[pair]bool{}
	for _, p := range []pair{
		{domain.OrderCreated, domain.OrderPaymentInitiated}, {domain.OrderCreated, domain.OrderCancelled},
		{domain.OrderPaymentInitiated, domain.OrderPaid}, {domain.OrderPaymentInitiated, domain.OrderPaymentFailed}, {domain.OrderPaymentInitiated, domain.OrderCancelled},
		{domain.OrderPaid, domain.OrderPacked}, {domain.OrderPacked, domain.OrderReady},
		{domain.OrderReady, domain.OrderCollected}, {domain.OrderReady, domain.OrderDelivered},
		{domain.OrderRefundPending, domain.OrderRefunded}, {domain.OrderRefundPending, domain.OrderDisputed}, {domain.OrderDisputed, domain.OrderRefunded},
	} {
		online[p] = true
	}
	for _, f := range []S{domain.OrderPaid, domain.OrderPacked, domain.OrderReady, domain.OrderCollected, domain.OrderDelivered} {
		online[pair{f, domain.OrderRefundPending}] = true
		online[pair{f, domain.OrderRefunded}] = true
		online[pair{f, domain.OrderDisputed}] = true
	}
	cash := map[pair]bool{
		{domain.OrderCashRecorded, domain.OrderCashVerified}: true, {domain.OrderCashRecorded, domain.OrderCancelled}: true,
		{domain.OrderCashVerified, domain.OrderPacked}: true, {domain.OrderPacked, domain.OrderReady}: true,
		{domain.OrderReady, domain.OrderCollected}: true, {domain.OrderReady, domain.OrderDelivered}: true,
	}
	for ch, want := range map[domain.Channel]map[pair]bool{domain.ChannelOnline: online, domain.ChannelCash: cash} {
		for from := range knownStatuses {
			for to := range knownStatuses {
				got := CanTransition(ch, from, to)
				if got != want[pair{from, to}] {
					t.Errorf("%s %s->%s: got %v want %v", ch, from, to, got, want[pair{from, to}])
				}
				wantActor := want[pair{from, to}] && !systemOnly[to]
				if ActorCanTransition(ch, from, to) != wantActor {
					t.Errorf("actor %s %s->%s: got %v want %v", ch, from, to, !wantActor, wantActor)
				}
			}
		}
	}
	// terminal states have no exits
	for _, s := range []S{domain.OrderPaymentFailed, domain.OrderCancelled, domain.OrderRefunded} {
		for to := range knownStatuses {
			if CanTransition(domain.ChannelOnline, s, to) && s != domain.OrderRefunded {
				t.Errorf("%s should be terminal", s)
			}
		}
	}
}

func TestTransitionViaService(t *testing.T) {
	e := newEnv(t, 10, 100)
	res := e.paidOrder(1)
	id := res.Order.ID
	for _, bad := range []S{domain.OrderReady, domain.OrderCollected, domain.OrderPaid, domain.OrderRefunded, domain.OrderDisputed, domain.OrderCashVerified, domain.OrderPaymentFailed} {
		if _, err := e.svc.Orders.Transition(e.ctx, e.admin, id, bad); !errors.Is(err, ports.ErrStateLocked) {
			t.Errorf("paid->%s: got %v", bad, err)
		}
	}
	if _, err := e.svc.Orders.Transition(e.ctx, e.admin, id, "bogus"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("bogus: %v", err)
	}
	for _, to := range []S{domain.OrderPacked, domain.OrderReady, domain.OrderCollected} {
		o, err := e.svc.Orders.Transition(e.ctx, e.admin, id, to)
		must(t, err)
		if o.Status != to {
			t.Fatalf("status %s", o.Status)
		}
	}
	if o := e.order(id); o.CollectedAt == nil {
		t.Error("collected_at not set")
	}
	if _, err := e.svc.Orders.Transition(e.ctx, e.admin, id, domain.OrderDelivered); !errors.Is(err, ports.ErrStateLocked) {
		t.Errorf("collected->delivered: %v", err)
	}
	// refund_pending path then webhook refund
	if _, err := e.svc.Orders.Transition(e.ctx, e.admin, id, domain.OrderRefundPending); err != nil {
		t.Fatal(err)
	}
}

func TestCancelReleasesStock(t *testing.T) {
	e := newEnv(t, 3, 100)
	res, err := e.create(2)
	must(t, err)
	if p := e.product(); p.StockReserved != 2 {
		t.Fatalf("reserved %d", p.StockReserved)
	}
	if _, err := e.svc.Orders.Transition(e.ctx, e.admin, res.Order.ID, domain.OrderCancelled); err != nil {
		t.Fatal(err)
	}
	if p := e.product(); p.StockReserved != 0 {
		t.Fatalf("reserved %d after cancel", p.StockReserved)
	}
	// late success webhook on cancelled order: no sale, alert raised
	e.hub.reset()
	must(t, e.pay(res, "late"))
	if n, _ := e.ledger(domain.LedgerSale); n != 0 {
		t.Fatal("sale recorded for cancelled order")
	}
	if len(e.hub.find("admin:m1", "alert")) != 1 {
		t.Fatal("missing alert")
	}
}

// ---- fees ----

func TestFeeOfRounding(t *testing.T) {
	cases := []struct {
		amt, bps, want int64
	}{
		{0, 500, 0}, {9, 500, 0}, {10, 500, 1}, {25, 500, 1}, {50000, 500, 2500}, {50001, 500, 2500},
		{50010, 500, 2501}, {99999, 200, 2000}, {1, 10000, 1}, {3, 5000, 2},
	}
	for _, c := range cases {
		if got := domain.FeeOf(c.amt, c.bps); got != c.want {
			t.Errorf("FeeOf(%d,%d)=%d want %d", c.amt, c.bps, got, c.want)
		}
	}
}

// ---- stock & idempotency ----

func TestStockReservationConcurrency(t *testing.T) {
	e := newEnv(t, 10, 100)
	var ok, oos, other int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.create(1)
			switch {
			case err == nil:
				atomic.AddInt32(&ok, 1)
			case errors.Is(err, ports.ErrOutOfStock):
				atomic.AddInt32(&oos, 1)
			default:
				atomic.AddInt32(&other, 1)
			}
		}()
	}
	wg.Wait()
	if ok != 10 || oos != 90 || other != 0 {
		t.Fatalf("ok=%d oos=%d other=%d", ok, oos, other)
	}
	if p := e.product(); p.StockReserved != 10 {
		t.Fatalf("reserved %d", p.StockReserved)
	}
}

func TestIdempotentCreate(t *testing.T) {
	e := newEnv(t, 10, 100)
	k := func(in *ports.CreateOrderInput) { in.IdempotencyKey = "same" }
	a, err := e.create(2, k)
	must(t, err)
	b, err := e.create(2, k)
	must(t, err)
	if a.Order.ID != b.Order.ID || a.TrackToken != b.TrackToken || a.Payment.TxnID != b.Payment.TxnID {
		t.Fatal("replay returned a different order/token/txn")
	}
	if p := e.product(); p.StockReserved != 2 {
		t.Fatalf("reserved %d, want 2", p.StockReserved)
	}
	if _, err := e.create(3, k); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("different payload: %v", err)
	}
	// concurrent same key
	k2 := func(in *ports.CreateOrderInput) { in.IdempotencyKey = "race" }
	ids := make(chan string, 20)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := e.create(1, k2)
			if err == nil {
				ids <- r.Order.ID
			}
		}()
	}
	wg.Wait()
	close(ids)
	uniq := map[string]bool{}
	for id := range ids {
		uniq[id] = true
	}
	if len(uniq) != 1 {
		t.Fatalf("%d distinct orders for one key", len(uniq))
	}
	if p := e.product(); p.StockReserved != 3 {
		t.Fatalf("reserved %d, want 3", p.StockReserved)
	}
}

func TestCreateValidation(t *testing.T) {
	e := newEnv(t, 100, 100)
	for _, q := range []int{0, -1, 51, 1000} {
		if _, err := e.create(q); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("qty %d: %v", q, err)
		}
	}
	if _, err := e.create(1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.create(50); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*ports.CreateOrderInput){
		"phone":  func(i *ports.CreateOrderInput) { i.BuyerPhone = "123" },
		"name":   func(i *ports.CreateOrderInput) { i.BuyerName = "  " },
		"pickup": func(i *ports.CreateOrderInput) { i.PickupPoint = "Moon" },
		"prod":   func(i *ports.CreateOrderInput) { i.ProductID = "nope" },
	}
	for n, f := range bad {
		if _, err := e.create(1, f); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: %v", n, err)
		}
	}
	if _, err := e.create(1, func(i *ports.CreateOrderInput) { i.CampaignSlug = "zzz" }); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("slug: %v", err)
	}
	// phone normalisation
	r, err := e.create(1, func(i *ports.CreateOrderInput) { i.BuyerPhone = "+91 98765-43210" })
	must(t, err)
	if r.Order.Buyer.Phone != "9876543210" {
		t.Errorf("phone %q", r.Order.Buyer.Phone)
	}
	if r.Order.DeliveryState != "KL" {
		t.Errorf("delivery state %q", r.Order.DeliveryState)
	}
}

func TestCampaignStateAndWindow(t *testing.T) {
	e := newEnv(t, 10, 10)
	c := e.camp
	c.StateCode = "TN"
	must(t, e.st.Campaigns.Update(e.ctx, &c))
	if _, err := e.create(1); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("wrong state: %v", err)
	}
	c.StateCode, c.Status = "KL", domain.CampaignClosed
	must(t, e.st.Campaigns.Update(e.ctx, &c))
	if _, err := e.create(1); !errors.Is(err, ports.ErrStateLocked) {
		t.Fatalf("closed: %v", err)
	}
	c.Status = domain.CampaignLive
	must(t, e.st.Campaigns.Update(e.ctx, &c))
	e.clk.set(c.EndsAt.Add(time.Second))
	if _, err := e.create(1); !errors.Is(err, ports.ErrStateLocked) {
		t.Fatalf("after end: %v", err)
	}
}

func TestTxnAndTrackToken(t *testing.T) {
	e := newEnv(t, 10, 10)
	r, err := e.create(1)
	must(t, err)
	if len(r.Payment.TxnID) > 25 || r.Payment.TxnID[:3] != "RC-" {
		t.Fatalf("txnid %q", r.Payment.TxnID)
	}
	if r.Order.Status != domain.OrderPaymentInitiated {
		t.Fatalf("status %s", r.Order.Status)
	}
	if r.Order.TrackTokenHash == "" || r.Order.TrackTokenHash == r.TrackToken {
		t.Fatal("token must be stored hashed")
	}
	if _, err := e.svc.Orders.GetPublic(e.ctx, r.Order.ID, r.TrackToken); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "x", r.TrackToken + "a"} {
		if _, err := e.svc.Orders.GetPublic(e.ctx, r.Order.ID, bad); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("token %q: %v", bad, err)
		}
	}
	r2, _ := e.create(1)
	if _, err := e.svc.Orders.GetPublic(e.ctx, r.Order.ID, r2.TrackToken); !errors.Is(err, ports.ErrNotFound) {
		t.Error("token of another order accepted")
	}
}

// ---- payments ----

func TestOnPaymentIdempotent(t *testing.T) {
	e := newEnv(t, 10, 10)
	res, _ := e.create(2)
	must(t, e.pay(res, "ev1"))
	must(t, e.pay(res, "ev1")) // same event
	must(t, e.pay(res, "ev2")) // different event id, same outcome (reconciliation)
	if n, sum := e.ledger(domain.LedgerSale); n != 1 || sum != 2*price {
		t.Fatalf("sales n=%d sum=%d", n, sum)
	}
	if n, sum := e.ledger(domain.LedgerGatewayFee); n != 1 || sum != -domain.FeeOf(2*price, 200) {
		t.Fatalf("gateway fee n=%d sum=%d", n, sum)
	}
	if p := e.product(); p.StockReserved != 0 || p.StockSold != 2 {
		t.Fatalf("stock %+v", p)
	}
	o := e.order(res.Order.ID)
	if o.Status != domain.OrderPaid || o.ReceiptNo == "" {
		t.Fatalf("order %+v", o)
	}
	// concurrent duplicates
	res2, _ := e.create(1)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); _ = e.pay(res2, fmt.Sprintf("c%d", i%3)) }(i)
	}
	wg.Wait()
	if n, _ := e.ledger(domain.LedgerSale); n != 2 {
		t.Fatalf("sales %d, want 2", n)
	}
	if err := e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: "RC-NOPE", EventID: "x", Kind: ports.PayEventSuccess}); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown txn: %v", err)
	}
}

func TestOnPaymentAmountMismatch(t *testing.T) {
	e := newEnv(t, 10, 10)
	res, _ := e.create(1)
	err := e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: "e", Kind: ports.PayEventSuccess, AmountPaise: 1})
	if !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("got %v", err)
	}
	if o := e.order(res.Order.ID); o.Status != domain.OrderPaymentInitiated {
		t.Fatalf("status %s", o.Status)
	}
}

func TestPaymentFailedReleasesStock(t *testing.T) {
	e := newEnv(t, 5, 10)
	res, _ := e.create(3)
	must(t, e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: "f1", Kind: ports.PayEventFailed}))
	o := e.order(res.Order.ID)
	if o.Status != domain.OrderPaymentFailed {
		t.Fatalf("status %s", o.Status)
	}
	if p := e.product(); p.StockReserved != 0 {
		t.Fatalf("reserved %d", p.StockReserved)
	}
	// a later success must not resurrect it
	must(t, e.pay(res, "late"))
	if o := e.order(res.Order.ID); o.Status != domain.OrderPaymentFailed {
		t.Fatalf("resurrected: %s", o.Status)
	}
	if n, _ := e.ledger(domain.LedgerSale); n != 0 {
		t.Fatal("sale after failure")
	}
}

func TestRefundAndDispute(t *testing.T) {
	e := newEnv(t, 10, 10)
	res := e.paidOrder(2)
	_, err := e.svc.Orders.Transition(e.ctx, e.admin, res.Order.ID, domain.OrderRefundPending)
	must(t, err)
	ref := ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: "r1", Kind: ports.PayEventRefund, AmountPaise: 2 * price}
	must(t, e.svc.Orders.OnPayment(e.ctx, ref))
	must(t, e.svc.Orders.OnPayment(e.ctx, ref))
	if o := e.order(res.Order.ID); o.Status != domain.OrderRefunded {
		t.Fatalf("status %s", o.Status)
	}
	if n, sum := e.ledger(domain.LedgerRefund); n != 1 || sum != -2*price {
		t.Fatalf("refund n=%d sum=%d", n, sum)
	}
	if p := e.product(); p.StockSold != 0 || p.StockReserved != 0 {
		t.Fatalf("stock %+v", p)
	}
	snap, _ := e.svc.Campaigns.Snapshot(e.ctx, "dates-m1")
	if snap.TotalPaise != 0 || snap.PacksSold != 0 {
		t.Fatalf("snapshot %+v", snap)
	}
	tot, _ := e.st.Ledger.TotalsByCampaign(e.ctx, "c1")
	if tot.SalePaise+tot.RefundPaise != 0 || tot.PacksSold != 0 {
		t.Fatalf("totals %+v", tot)
	}
	if len(e.hub.find("camp:c1", "total")) < 2 {
		t.Fatal("no total event on refund")
	}

	// dispute: paid -> disputed, then excluded from payouts
	r2 := e.paidOrder(1)
	e.hub.reset()
	must(t, e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: r2.Payment.TxnID, EventID: "d1", Kind: ports.PayEventDispute}))
	if o := e.order(r2.Order.ID); o.Status != domain.OrderDisputed {
		t.Fatalf("status %s", o.Status)
	}
	if len(e.hub.find("admin:m1", "alert")) != 1 {
		t.Fatal("dispute alert missing")
	}
	// refund event on an unpaid order is a no-op
	r3, _ := e.create(1)
	must(t, e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: r3.Payment.TxnID, EventID: "rr", Kind: ports.PayEventRefund}))
	if o := e.order(r3.Order.ID); o.Status != domain.OrderPaymentInitiated {
		t.Fatalf("status %s", o.Status)
	}
}

// ---- cash ----

func (e *env) cash(qty int, key string) (*domain.Order, error) {
	return e.svc.Orders.RecordCash(e.ctx, ports.Actor{Role: ports.RoleVolunteer, UID: "u-v1", VolunteerID: "v1"}, ports.CashInput{
		ProductID: "p1", Qty: qty, BuyerName: "Ravi", BuyerPhone: "9000000001", AmountPaise: int64(qty) * price, ClientTS: e.clk.Now(), IdempotencyKey: key})
}

func TestCashFlow(t *testing.T) {
	e := newEnv(t, 10, 10)
	o, err := e.cash(2, "c-1")
	must(t, err)
	if o.Status != domain.OrderCashRecorded || o.Channel != domain.ChannelCash || o.ReceiptNo == "" {
		t.Fatalf("%+v", o)
	}
	again, err := e.cash(2, "c-1")
	must(t, err)
	if again.ID != o.ID {
		t.Fatal("cash not idempotent")
	}
	if p := e.product(); p.StockReserved != 2 {
		t.Fatalf("reserved %d", p.StockReserved)
	}
	if n, _ := e.ledger(domain.LedgerSale); n != 0 {
		t.Fatal("sale before verify")
	}
	entry, err := e.st.Cash.ByOrderID(e.ctx, o.ID)
	must(t, err)
	e.hub.reset()
	must(t, e.svc.Orders.VerifyCash(e.ctx, e.admin, entry.ID))
	if err := e.svc.Orders.VerifyCash(e.ctx, e.admin, entry.ID); !errors.Is(err, ports.ErrStateLocked) {
		t.Fatalf("double verify: %v", err)
	}
	if n, sum := e.ledger(domain.LedgerSale); n != 1 || sum != 2*price {
		t.Fatalf("sale n=%d sum=%d", n, sum)
	}
	if n, _ := e.ledger(domain.LedgerGatewayFee); n != 0 {
		t.Fatal("gateway fee on cash")
	}
	if p := e.product(); p.StockSold != 2 || p.StockReserved != 0 {
		t.Fatalf("%+v", p)
	}
	states := e.hub.find("vol:v1", "cash_state")
	if len(states) != 1 || len(e.hub.find("vol:v1", "my_sale")) != 1 {
		t.Fatalf("volunteer events: %d cash_state", len(states))
	}
	// cash order continues through the pipeline
	for _, to := range []S{domain.OrderPacked, domain.OrderReady, domain.OrderDelivered} {
		_, err := e.svc.Orders.Transition(e.ctx, e.admin, o.ID, to)
		must(t, err)
	}
	// validation
	if _, err := e.svc.Orders.RecordCash(e.ctx, ports.Actor{Role: ports.RoleVolunteer, VolunteerID: "v1"}, ports.CashInput{ProductID: "p1", Qty: 1, BuyerName: "x", BuyerPhone: "9000000001", AmountPaise: 1, IdempotencyKey: "z"}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("amount mismatch: %v", err)
	}
	if _, err := e.cash(51, "big"); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("qty: %v", err)
	}
	// reject a cash entry: stock freed
	o2, _ := e.cash(1, "c-2")
	_, err = e.svc.Orders.Transition(e.ctx, e.admin, o2.ID, domain.OrderCancelled)
	must(t, err)
	if p := e.product(); p.StockReserved != 0 {
		t.Fatalf("reserved %d", p.StockReserved)
	}
}

// ---- scope ----

func TestScopeViolations(t *testing.T) {
	e := newEnv(t, 10, 10)
	res := e.paidOrder(1)
	id := res.Order.ID
	volActor := ports.Actor{Role: ports.RoleVolunteer, UID: "u-v1", VolunteerID: "v1"}
	for name, a := range map[string]ports.Actor{"other mahal": e.other, "volunteer": volActor, "public": {Role: ports.RolePublic}, "admin no mahal": {Role: ports.RoleMahalAdmin}} {
		if _, err := e.svc.Orders.Transition(e.ctx, a, id, domain.OrderPacked); !errors.Is(err, ports.ErrForbidden) {
			t.Errorf("%s transition: %v", name, err)
		}
	}
	if _, err := e.svc.Orders.ListForAdmin(e.ctx, e.other, ports.OrderFilter{MahalID: "m1"}); !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("list other mahal: %v", err)
	}
	if rows, err := e.svc.Orders.ListForAdmin(e.ctx, e.other, ports.OrderFilter{CampaignID: "c1"}); err != nil || len(rows) != 0 {
		t.Errorf("other admin sees %d rows (%v)", len(rows), err)
	}
	if rows, err := e.svc.Orders.ListForAdmin(e.ctx, e.admin, ports.OrderFilter{CampaignID: "c1"}); err != nil || len(rows) != 1 {
		t.Errorf("own admin sees %d rows (%v)", len(rows), err)
	}
	if _, err := e.svc.Orders.ListForAdmin(e.ctx, volActor, ports.OrderFilter{}); !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("volunteer list: %v", err)
	}
	if _, err := e.svc.Campaigns.Pending(e.ctx, e.other, "c1"); !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("pending other: %v", err)
	}
	if _, err := e.svc.Campaigns.Pending(e.ctx, e.admin, "c1"); err != nil {
		t.Errorf("pending own: %v", err)
	}
	// cash
	if _, err := e.svc.Orders.RecordCash(e.ctx, e.admin, ports.CashInput{}); !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("admin record cash: %v", err)
	}
	o, _ := e.cash(1, "s-1")
	entry, _ := e.st.Cash.ByOrderID(e.ctx, o.ID)
	for name, a := range map[string]ports.Actor{"other mahal": e.other, "volunteer": volActor} {
		if err := e.svc.Orders.VerifyCash(e.ctx, a, entry.ID); !errors.Is(err, ports.ErrForbidden) {
			t.Errorf("%s verify: %v", name, err)
		}
	}
	// another volunteer's same key is a distinct order (namespaced per volunteer)
	other := ports.Actor{Role: ports.RoleVolunteer, VolunteerID: "ghost"}
	if _, err := e.svc.Orders.RecordCash(e.ctx, other, ports.CashInput{ProductID: "p1", Qty: 1, BuyerName: "x", BuyerPhone: "9000000001", AmountPaise: price, IdempotencyKey: "s-1"}); !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("unknown volunteer: %v", err)
	}
	// payouts
	if _, err := e.svc.Payouts.Create(e.ctx, e.admin, ports.PayoutCreateInput{MahalID: "m1", CampaignID: "c1", UTR: "u", OrderIDs: []string{id}}); !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("admin create payout: %v", err)
	}
	if _, err := e.svc.Payouts.Preview(e.ctx, e.other, "m1", "c1"); !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("preview other: %v", err)
	}
}

// ---- payouts ----

func TestPayoutMathWithCashNetting(t *testing.T) {
	e := newEnv(t, 20, 20)
	online := e.paidOrder(1) // 50000
	for _, to := range []S{domain.OrderPacked, domain.OrderReady, domain.OrderCollected} {
		_, err := e.svc.Orders.Transition(e.ctx, e.admin, online.Order.ID, to)
		must(t, err)
	}
	co, _ := e.cash(2, "p-1") // 100000 cash
	entry, _ := e.st.Cash.ByOrderID(e.ctx, co.ID)
	must(t, e.svc.Orders.VerifyCash(e.ctx, e.admin, entry.ID))
	for _, to := range []S{domain.OrderPacked, domain.OrderReady, domain.OrderCollected} {
		_, err := e.svc.Orders.Transition(e.ctx, e.admin, co.ID, to)
		must(t, err)
	}
	// uncollected paid order and disputed order must not be eligible
	e.paidOrder(1)
	dsp := e.paidOrder(1)
	must(t, e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: dsp.Payment.TxnID, EventID: "d", Kind: ports.PayEventDispute}))

	pv, err := e.svc.Payouts.Preview(e.ctx, e.admin, "m1", "c1")
	must(t, err)
	// gross 150000; fee 2500+5000 = 7500; cashNet 100000; payout 150000-7500-100000 = 42500
	if pv.GrossPaise != 150000 || pv.OurFeePaise != 7500 || pv.CashNetPaise != 100000 || pv.PayoutPaise != 42500 || len(pv.OrderIDs) != 2 {
		t.Fatalf("preview %+v", pv)
	}
	if _, err := e.svc.Payouts.Create(e.ctx, e.super, ports.PayoutCreateInput{MahalID: "m1", CampaignID: "c1", UTR: " ", OrderIDs: pv.OrderIDs}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("blank utr: %v", err)
	}
	if _, err := e.svc.Payouts.Create(e.ctx, e.super, ports.PayoutCreateInput{MahalID: "m1", CampaignID: "c1", UTR: "UTR1", OrderIDs: []string{dsp.Order.ID}}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("disputed order in payout: %v", err)
	}
	po, err := e.svc.Payouts.Create(e.ctx, e.super, ports.PayoutCreateInput{MahalID: "m1", CampaignID: "c1", UTR: "UTR1", OrderIDs: pv.OrderIDs})
	must(t, err)
	if po.PayoutPaise != 42500 || po.GrossPaise != 150000 || po.CashNetPaise != 100000 {
		t.Fatalf("payout %+v", po)
	}
	if _, sum := e.ledger(domain.LedgerOurFee); sum != 7500 {
		t.Fatalf("our_fee %d", sum)
	}
	if _, sum := e.ledger(domain.LedgerSupplierPayout); sum != -(150000 - 7500) {
		t.Fatalf("supplier_payout %d", sum)
	}
	if _, sum := e.ledger(domain.LedgerAdjustment); sum != 100000 {
		t.Fatalf("adjustment %d", sum)
	}
	if o := e.order(online.Order.ID); o.PayoutID != po.ID {
		t.Fatal("order not marked paid out")
	}
	if _, err := e.svc.Payouts.Create(e.ctx, e.super, ports.PayoutCreateInput{MahalID: "m1", CampaignID: "c1", UTR: "UTR2", OrderIDs: pv.OrderIDs}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("double payout: %v", err)
	}
	pv2, _ := e.svc.Payouts.Preview(e.ctx, e.super, "m1", "c1")
	if len(pv2.OrderIDs) != 0 || pv2.PayoutPaise != 0 {
		t.Fatalf("preview after payout %+v", pv2)
	}
	if _, err := e.svc.Payouts.Create(e.ctx, e.super, ports.PayoutCreateInput{MahalID: "m2", CampaignID: "c1", UTR: "U", OrderIDs: []string{"x"}}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("wrong mahal: %v", err)
	}
	if got, _ := e.st.Audit.List(e.ctx, 0); len(got) == 0 {
		t.Fatal("no audit rows")
	}
}

// ---- GST ----

func TestFinancialYearBoundaries(t *testing.T) {
	cases := []struct {
		t    time.Time
		want string
	}{
		{time.Date(2027, 3, 31, 23, 59, 59, 0, IST), "2026-27"},
		{time.Date(2027, 4, 1, 0, 0, 0, 0, IST), "2027-28"},
		{time.Date(2027, 3, 31, 18, 29, 59, 0, time.UTC), "2026-27"}, // 23:59:59 IST
		{time.Date(2027, 3, 31, 18, 30, 0, 0, time.UTC), "2027-28"},  // 00:00 IST Apr 1
		{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "2026-27"},
		{time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC), "2099-00"},
	}
	for _, c := range cases {
		fy, from, to := FinancialYear(c.t)
		if fy != c.want {
			t.Errorf("%v: fy %s want %s", c.t, fy, c.want)
		}
		if !(c.t.Equal(from) || c.t.After(from)) || !c.t.Before(to) {
			t.Errorf("%v not within [%v,%v)", c.t, from, to)
		}
	}
}

func TestGSTLevelsAndStatus(t *testing.T) {
	for _, c := range []struct {
		total domain.Paise
		want  string
	}{{0, "ok"}, {GSTWarnPaise - 1, "ok"}, {GSTWarnPaise, "warn"}, {GSTDangerPaise - 1, "warn"}, {GSTDangerPaise, "danger"}, {GSTLimitPaise + 1, "danger"}} {
		if got := GSTLevel(c.total); got != c.want {
			t.Errorf("%d: %s want %s", c.total, got, c.want)
		}
	}
	e := newEnv(t, 10, 10)
	e.clk.set(time.Date(2027, 3, 31, 12, 0, 0, 0, IST))
	add := func(id string, amt domain.Paise, at time.Time) {
		must(t, e.st.Ledger.Append(e.ctx, domain.LedgerEntry{ID: id, Type: domain.LedgerSale, CampaignID: "c1", MahalID: "m1", AmountPaise: amt, CreatedAt: at}))
	}
	add("a", GSTWarnPaise, time.Date(2026, 4, 1, 0, 0, 0, 0, IST)) // first instant of FY
	add("b", 999, time.Date(2026, 3, 31, 23, 59, 59, 0, IST))      // previous FY
	add("c", 1000, time.Date(2027, 4, 1, 0, 0, 0, 0, IST))         // next FY
	must(t, e.st.Ledger.Append(e.ctx, domain.LedgerEntry{ID: "d", Type: domain.LedgerRefund, CampaignID: "c1", MahalID: "m1", AmountPaise: -5, CreatedAt: e.clk.Now()}))
	st, err := e.svc.GST.Status(e.ctx)
	must(t, err)
	if st.FY != "2026-27" || st.TotalPaise != GSTWarnPaise || st.Level != "warn" || st.ThresholdPaise != GSTLimitPaise || st.Pct != 75 {
		t.Fatalf("%+v", st)
	}
	e.clk.set(time.Date(2027, 4, 1, 0, 0, 1, 0, IST))
	st, _ = e.svc.GST.Status(e.ctx)
	if st.FY != "2027-28" || st.TotalPaise != 1000 || st.Level != "ok" {
		t.Fatalf("%+v", st)
	}
}

// ---- events & caches ----

func TestEventsOnPaid(t *testing.T) {
	e := newEnv(t, 10, 4)
	e.hub.reset()
	res := e.paidOrder(1, func(i *ports.CreateOrderInput) { i.VolunteerRef = "VOL1" })
	oid := res.Order.ID
	want := []struct{ scope, typ string }{
		{"camp:c1", "total"}, {"camp:c1", "sale"}, {"camp:c1", "stock"}, {"camp:c1", "leaderboard"}, {"camp:c1", "milestone"},
		{"order:" + oid, "status"}, {"order:" + oid, "receipt"}, {"vol:v1", "my_sale"}, {"vol:v1", "rank"},
		{"admin:m1", "pending_counts"}, {"admin:m1", "order"}, {"super", "gst_meter"}, {"super", "campaign_totals"},
	}
	for _, w := range want {
		if len(e.hub.find(w.scope, w.typ)) == 0 {
			t.Errorf("missing %s %s", w.scope, w.typ)
		}
	}
	var tot map[string]any
	_ = json.Unmarshal(e.hub.find("camp:c1", "total")[0].Data, &tot)
	if tot["total_paise"].(float64) != price || tot["packs_sold"].(float64) != 1 || tot["delta_paise"].(float64) != price {
		t.Fatalf("total payload %v", tot)
	}
	var sale map[string]any
	_ = json.Unmarshal(e.hub.find("camp:c1", "sale")[0].Data, &sale)
	if sale["first_name"] != "Asha" || sale["area"] != "Masjid" {
		t.Fatalf("sale payload %v", sale)
	}
	var st map[string]any
	_ = json.Unmarshal(e.hub.find("order:"+oid, "status")[0].Data, &st)
	if st["status"] != "paid" {
		t.Fatalf("status payload %v", st)
	}
	// anonymous buyer -> null name
	e.hub.reset()
	e.paidOrder(1, func(i *ports.CreateOrderInput) { i.ShowName = false })
	sale = nil
	_ = json.Unmarshal(e.hub.find("camp:c1", "sale")[0].Data, &sale)
	if sale["first_name"] != nil {
		t.Fatalf("name leaked: %v", sale)
	}
}

func TestMilestonesFireOnce(t *testing.T) {
	e := newEnv(t, 100, 8)
	e.hub.reset()
	for i := 0; i < 8; i++ {
		e.paidOrder(1)
	}
	e.paidOrder(1) // over goal
	ms := e.hub.find("camp:c1", "milestone")
	if len(ms) != 4 {
		t.Fatalf("milestones fired %d, want 4", len(ms))
	}
	var vals []float64
	for _, m := range ms {
		var d map[string]any
		_ = json.Unmarshal(m.Data, &d)
		if d["kind"] != "percent" {
			t.Fatalf("kind %v", d["kind"])
		}
		vals = append(vals, d["value"].(float64))
	}
	if fmt.Sprint(vals) != "[25 50 75 100]" {
		t.Fatalf("values %v", vals)
	}
	// a big order can cross several at once
	e2 := newEnv(t, 100, 8)
	e2.hub.reset()
	e2.paidOrder(6)
	if n := len(e2.hub.find("camp:c1", "milestone")); n != 3 {
		t.Fatalf("crossed %d, want 3 (25,50,75)", n)
	}
}

func TestLeaderboardRankEvents(t *testing.T) {
	e := newEnv(t, 100, 100)
	v2 := domain.Volunteer{ID: "v2", CampaignID: "c1", Name: "Vol Two", RefCode: "VOL2", Status: "active"}
	must(t, e.st.Volunteers.Create(e.ctx, &v2))
	ref := func(r string) func(*ports.CreateOrderInput) {
		return func(i *ports.CreateOrderInput) { i.VolunteerRef = r }
	}
	e.paidOrder(2, ref("VOL1"))
	e.hub.reset()
	e.paidOrder(5, ref("VOL2")) // v2 overtakes v1
	var rk map[string]any
	_ = json.Unmarshal(e.hub.find("vol:v2", "rank")[0].Data, &rk)
	if rk["rank"].(float64) != 1 || rk["delta"].(float64) != 1 {
		t.Fatalf("v2 rank %v", rk)
	}
	snap, err := e.svc.Campaigns.Snapshot(e.ctx, "dates-m1")
	must(t, err)
	if len(snap.Leaderboard) != 2 || snap.Leaderboard[0].Name != "Vol Two" || snap.Leaderboard[0].Packs != 5 || snap.Leaderboard[1].Rank != 2 {
		t.Fatalf("%+v", snap.Leaderboard)
	}
	if snap.PacksSold != 7 || snap.TotalPaise != 7*price || len(snap.Recent) != 2 || len(snap.Products) != 1 || snap.Products[0].StockLeft != 93 {
		t.Fatalf("%+v", snap)
	}
	// unknown ref is ignored, purchase still works
	if _, err := e.create(1, ref("NOPE")); err != nil {
		t.Fatal(err)
	}
}

func TestRebuildCachesFromLedger(t *testing.T) {
	e := newEnv(t, 100, 8)
	e.paidOrder(1, func(i *ports.CreateOrderInput) { i.VolunteerRef = "VOL1" })
	e.paidOrder(2)
	// fresh services on the same store: caches empty until rebuilt
	hub2 := &fakeHub{}
	s2 := New(e.st, hub2, nil, e.clk, Config{TrackSecret: []byte("secret")})
	must(t, s2.Campaigns.RebuildCaches(e.ctx))
	snap, err := s2.Campaigns.Snapshot(e.ctx, "dates-m1")
	must(t, err)
	if snap.TotalPaise != 3*price || snap.PacksSold != 3 || len(snap.Leaderboard) != 1 || snap.Leaderboard[0].Packs != 1 || len(snap.Recent) != 2 {
		t.Fatalf("%+v", snap)
	}
	// 3/8 packs = 37% => 25% already passed: must not refire; 50% fires on the next order
	res, _ := s2.Orders.Create(e.ctx, ports.CreateOrderInput{CampaignSlug: "dates-m1", ProductID: "p1", Qty: 1, BuyerName: "Z Z", BuyerPhone: "9876543210", PickupPoint: "Hall", IdempotencyKey: "rb"})
	must(t, s2.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: "x", Kind: ports.PayEventSuccess}))
	ms := hub2.find("camp:c1", "milestone")
	if len(ms) != 1 || string(ms[0].Data) != `{"kind":"percent","value":50}` {
		t.Fatalf("milestones %v", ms)
	}
	tot := hub2.find("camp:c1", "total")
	var d map[string]any
	_ = json.Unmarshal(tot[len(tot)-1].Data, &d)
	if d["total_paise"].(float64) != 4*price {
		t.Fatalf("total %v", d)
	}
}

func TestPendingBoard(t *testing.T) {
	e := newEnv(t, 50, 50)
	e.create(1)         // payment_initiated
	e.paidOrder(1)      // paid
	r := e.paidOrder(1) // ready
	for _, to := range []S{domain.OrderPacked, domain.OrderReady} {
		_, err := e.svc.Orders.Transition(e.ctx, e.admin, r.Order.ID, to)
		must(t, err)
	}
	c := e.paidOrder(1) // collected, payout pending
	for _, to := range []S{domain.OrderPacked, domain.OrderReady, domain.OrderCollected} {
		_, err := e.svc.Orders.Transition(e.ctx, e.admin, c.Order.ID, to)
		must(t, err)
	}
	e.cash(1, "pb")
	pb, err := e.svc.Campaigns.Pending(e.ctx, e.admin, "c1")
	must(t, err)
	want := ports.PendingBoard{PaymentInitiated: 1, PaidNotPacked: 1, ReadyNotCollected: 1, CashToVerify: 1, PayoutPending: 1}
	if *pb != want {
		t.Fatalf("%+v want %+v", *pb, want)
	}
}

type fakeGW struct{ ev ports.PaymentEvent }

func (g fakeGW) BuildRequest(domain.Order, domain.Payment, domain.Buyer) (string, map[string]string, error) {
	return "", nil, nil
}
func (g fakeGW) VerifyWebhook(map[string]string) (ports.PaymentEvent, error) { return g.ev, nil }
func (g fakeGW) Status(context.Context, string) (ports.PaymentEvent, error)  { return g.ev, nil }

func TestReconcile(t *testing.T) {
	e := newEnv(t, 10, 10)
	svc := New(e.st, e.hub, fakeGW{ev: ports.PaymentEvent{Kind: ports.PayEventSuccess, AmountPaise: price}}, e.clk, Config{TrackSecret: []byte("secret")})
	res, err := svc.Orders.Create(e.ctx, ports.CreateOrderInput{CampaignSlug: "dates-m1", ProductID: "p1", Qty: 1, BuyerName: "A B", BuyerPhone: "9876543210", PickupPoint: "Hall", IdempotencyKey: "rc"})
	must(t, err)
	e.clk.set(e.clk.Now().Add(30 * time.Minute))
	n, err := svc.Orders.Reconcile(e.ctx, 10*time.Minute)
	must(t, err)
	if n != 1 {
		t.Fatalf("reconciled %d", n)
	}
	if o := e.order(res.Order.ID); o.Status != domain.OrderPaid {
		t.Fatalf("status %s", o.Status)
	}
}

func TestOnPaymentRecordsDetailsAndMahal(t *testing.T) {
	e := newEnv(t, 10, 10)
	res, err := e.create(1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Payment.MahalID != res.Order.MahalID || res.Payment.CampaignID != res.Order.CampaignID || res.Payment.MahalID == "" {
		t.Fatalf("payment must carry mahal/campaign: %+v", res.Payment)
	}
	d := &domain.PaymentDetails{Method: "upi_qr", Mode: "UPI", BankRef: "123"}
	must(t, e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: "d1", Kind: ports.PayEventSuccess,
		AmountPaise: res.Payment.AmountPaise, PayURef: "m1", Detail: d}))
	p, err := e.st.Payments.ByTxnID(e.ctx, res.Payment.TxnID)
	if err != nil || p.Detail == nil || p.Detail.Method != "upi_qr" || p.Detail.BankRef != "123" {
		t.Fatalf("details not stored: %+v err=%v", p, err)
	}
}

func TestDuplicateSuccessDoesNotTouchFirstPayment(t *testing.T) {
	e := newEnv(t, 10, 10)
	res, err := e.create(1)
	if err != nil {
		t.Fatal(err)
	}
	ev := func(id, ref, bank string) ports.PaymentEvent {
		return ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: id, Kind: ports.PayEventSuccess, AmountPaise: res.Payment.AmountPaise,
			PayURef: ref, Detail: &domain.PaymentDetails{Method: "upi_qr", BankRef: bank}}
	}
	must(t, e.svc.Orders.OnPayment(e.ctx, ev("a", "m1", "b1")))
	must(t, e.svc.Orders.OnPayment(e.ctx, ev("b", "m2", "b2")))
	p, err := e.st.Payments.ByTxnID(e.ctx, res.Payment.TxnID)
	if err != nil || p.PayURef != "m1" || p.Detail == nil || p.Detail.BankRef != "b1" || p.Status != domain.PaymentSuccess {
		t.Fatalf("first payment must stay intact: %+v err=%v", p, err)
	}
	o, _ := e.st.Orders.ByID(e.ctx, res.Order.ID)
	if o.Status != domain.OrderPaid {
		t.Fatalf("order status %s", o.Status)
	}
}
