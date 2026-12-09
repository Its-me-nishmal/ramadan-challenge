package payments

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

const (
	tKey  = "mkey"
	tSalt = "msalt"
)

func gw(t *testing.T, mod func(*Config)) *PayU {
	cfg := Config{Key: tKey, Salt: tSalt, ReturnURL: "https://api.test/v1/payu/return"}
	if mod != nil {
		mod(&cfg)
	}
	return NewPayU(cfg)
}

// SignedForm builds a PayU-style webhook form with a valid reverse hash.
func signedForm(txnid, status, amount, mih string) map[string]string {
	f := map[string]string{"key": tKey, "txnid": txnid, "amount": amount, "productinfo": "Dates pack x2",
		"firstname": "Asha", "email": "noreply@example.com", "udf1": "ord1", "status": status, "mihpayid": mih}
	f["hash"] = ResponseHash(tSalt, f)
	return f
}

func TestAmounts(t *testing.T) {
	for in, want := range map[string]domain.Paise{"500": 50000, "500.5": 50050, "500.00": 50000, "0.07": 7, "1200.10": 120010} {
		got, err := ParseAmount(in)
		if err != nil || got != want {
			t.Fatalf("%s -> %d %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "-1", "abc", "1.239"} {
		if _, err := ParseAmount(bad); err == nil {
			t.Fatalf("%q should fail", bad)
		}
	}
	if FormatAmount(50007) != "500.07" || FormatAmount(5) != "0.05" {
		t.Fatal("format")
	}
}

func TestBuildRequest(t *testing.T) {
	g := gw(t, nil)
	o := domain.Order{ID: "ord1", Qty: 2, AmountPaise: 100000, MahalID: "mahal-0a1b", CampaignID: "camp9", VolunteerID: "vol7", ProductID: "prod5 <x>"}
	p := domain.Payment{TxnID: "RC-abc-1", AmountPaise: 100000}
	action, f, err := g.BuildRequest(o, p, domain.Buyer{Name: "Asha <script>", Phone: "+91 98765 43210"})
	if err != nil {
		t.Fatal(err)
	}
	if action == "" || f["amount"] != "1000.00" || f["udf1"] != "ord1" || f["phone"] != "9876543210" || f["firstname"] != "Asha script" {
		t.Fatalf("%v", f)
	}
	if f["udf2"] != "mahal-0a1b" || f["udf3"] != "camp9" || f["udf4"] != "vol7" || f["udf5"] != "prod5x" {
		t.Fatalf("udf mapping %v", f)
	}
	if f["hash"] != RequestHash(tKey, tSalt, f) || len(f["hash"]) != 128 {
		t.Fatal("hash")
	}
	// PayU echoes udf1..5 back; the reverse hash over those same values must verify.
	back := map[string]string{"key": tKey, "txnid": f["txnid"], "amount": f["amount"], "productinfo": f["productinfo"],
		"firstname": f["firstname"], "email": f["email"], "udf1": f["udf1"], "udf2": f["udf2"], "udf3": f["udf3"], "udf4": f["udf4"], "udf5": f["udf5"],
		"status": "success", "mihpayid": "99"}
	back["hash"] = ResponseHash(tSalt, back)
	if _, err := g.VerifyWebhook(back); err != nil {
		t.Fatalf("reverse hash with udf2..5: %v", err)
	}
	if _, _, err := g.BuildRequest(o, domain.Payment{TxnID: "ORD-1", AmountPaise: 100000}, domain.Buyer{}); err == nil {
		t.Fatal("prefix must be enforced")
	}
	if _, _, err := g.BuildRequest(o, domain.Payment{TxnID: "RC-1", AmountPaise: 5}, domain.Buyer{}); err == nil {
		t.Fatal("amount mismatch must fail")
	}
}

func TestVerifyWebhook(t *testing.T) {
	g := gw(t, nil)
	ev, err := g.VerifyWebhook(signedForm("RC-a-1", "success", "1000.00", "9001"))
	if err != nil || ev.Kind != ports.PayEventSuccess || ev.AmountPaise != 100000 || ev.PayURef != "9001" {
		t.Fatalf("%+v %v", ev, err)
	}
	ev2, _ := g.VerifyWebhook(signedForm("RC-a-1", "success", "1000.00", "9001"))
	if ev.EventID != ev2.EventID || ev.EventID == "" {
		t.Fatal("event id must be deterministic")
	}
	fail, err := g.VerifyWebhook(signedForm("RC-a-1", "failure", "1000.00", "9001"))
	if err != nil || fail.Kind != ports.PayEventFailed || fail.EventID == ev.EventID {
		t.Fatalf("%+v %v", fail, err)
	}
	// tampered amount
	f := signedForm("RC-a-1", "success", "1000.00", "9001")
	f["amount"] = "1.00"
	if _, err := g.VerifyWebhook(f); !errors.Is(err, ErrBadHash) {
		t.Fatalf("tamper: %v", err)
	}
	// missing / wrong hash
	f = signedForm("RC-a-1", "success", "1000.00", "9001")
	f["hash"] = ""
	if _, err := g.VerifyWebhook(f); !errors.Is(err, ErrBadHash) {
		t.Fatal("empty hash")
	}
	// wrong salt
	other := NewPayU(Config{Key: tKey, Salt: "x"})
	if _, err := other.VerifyWebhook(signedForm("RC-a-1", "success", "1000.00", "9001")); !errors.Is(err, ErrBadHash) {
		t.Fatal("salt")
	}
	// pending ignored
	if _, err := g.VerifyWebhook(signedForm("RC-a-1", "pending", "1000.00", "9001")); !errors.Is(err, ErrIgnored) {
		t.Fatal("pending")
	}
	// refund / dispute
	rf := map[string]string{"key": tKey, "txnid": "RC-a-1", "amount": "1000.00", "status": "success", "action": "refund", "mihpayid": "9001"}
	rf["hash"] = ResponseHash(tSalt, rf)
	if ev, err := g.VerifyWebhook(rf); err != nil || ev.Kind != ports.PayEventRefund {
		t.Fatalf("refund %+v %v", ev, err)
	}
	df := map[string]string{"key": tKey, "txnid": "RC-a-1", "amount": "1000.00", "status": "success", "event": "dispute", "mihpayid": "9001"}
	df["hash"] = ResponseHash(tSalt, df)
	if ev, err := g.VerifyWebhook(df); err != nil || ev.Kind != ports.PayEventDispute {
		t.Fatalf("dispute %+v %v", ev, err)
	}
}

type fakeOrders struct {
	ports.OrderService
	events []ports.PaymentEvent
	err    error
}

func (f *fakeOrders) OnPayment(ctx context.Context, ev ports.PaymentEvent) error {
	f.events = append(f.events, ev)
	return f.err
}

func TestWebhookHandle(t *testing.T) {
	g := gw(t, nil)
	o := &fakeOrders{}
	w := &Webhook{Gateway: g, Orders: o}
	ctx := context.Background()

	// foreign txnid: 200, nothing processed, even with garbage hash
	if c := w.Handle(ctx, map[string]string{"txnid": "ORD-999", "hash": "zz"}); c != 200 || len(o.events) != 0 {
		t.Fatalf("foreign: %d", c)
	}
	// bad hash
	bad := signedForm("RC-a-1", "success", "1000.00", "9001")
	bad["hash"] = "deadbeef"
	if c := w.Handle(ctx, bad); c != 400 || len(o.events) != 0 {
		t.Fatalf("bad hash: %d", c)
	}
	// success path
	if c := w.Handle(ctx, signedForm("RC-a-1", "success", "1000.00", "9001")); c != 200 || len(o.events) != 1 || o.events[0].Kind != ports.PayEventSuccess {
		t.Fatalf("success: %d %v", c, o.events)
	}
	// replay still 200 (service idempotent)
	if c := w.Handle(ctx, signedForm("RC-a-1", "success", "1000.00", "9001")); c != 200 || len(o.events) != 2 || o.events[0].EventID != o.events[1].EventID {
		t.Fatal("replay")
	}
	// pending ignored
	n := len(o.events)
	if c := w.Handle(ctx, signedForm("RC-a-1", "pending", "1000.00", "9001")); c != 200 || len(o.events) != n {
		t.Fatal("pending")
	}
	// unprocessable -> 200, transient -> 500
	o.err = ports.ErrNotFound
	if c := w.Handle(ctx, signedForm("RC-a-2", "success", "1000.00", "9002")); c != 200 {
		t.Fatal("notfound")
	}
	o.err = errors.New("db down")
	if c := w.Handle(ctx, signedForm("RC-a-3", "success", "1000.00", "9003")); c != 500 {
		t.Fatal("transient")
	}
}

func TestStatusViaInjectedClient(t *testing.T) {
	var gotForm url.Values
	var gotPath string
	reply := `{"status":1,"transaction_details":{"RC-a-1":{"mihpayid":"9001","status":"success","amt":"1000.00"}}}`
	rt := roundTrip(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		gotForm, _ = url.ParseQuery(string(b))
		gotPath = r.URL.Host + r.URL.Path + "?" + r.URL.RawQuery
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
	})
	g := gw(t, func(c *Config) { c.HTTPClient = &http.Client{Transport: rt}; c.InfoURL = "https://info.test" })
	ev, err := g.Status(context.Background(), "RC-a-1")
	if err != nil || ev.Kind != ports.PayEventSuccess || ev.AmountPaise != 100000 || ev.PayURef != "9001" {
		t.Fatalf("%+v %v", ev, err)
	}
	if gotPath != "info.test/merchant/postservice?form=2" || gotForm.Get("command") != "verify_payment" || gotForm.Get("var1") != "RC-a-1" ||
		gotForm.Get("hash") != sha512hex(tKey+"|verify_payment|RC-a-1|"+tSalt) {
		t.Fatalf("request: %s %v", gotPath, gotForm)
	}
	// same event id as the equivalent webhook => idempotent across both channels
	wh, _ := g.VerifyWebhook(signedForm("RC-a-1", "success", "1000.00", "9001"))
	if wh.EventID != ev.EventID {
		t.Fatal("webhook and status must share event id")
	}
	// statuses
	for body, want := range map[string]error{
		`{"transaction_details":{"RC-a-1":{"mihpayid":"1","status":"pending","amt":"1.00"}}}`: ErrPending,
		`{"transaction_details":{"RC-a-1":{"mihpayid":"Not Found","status":"Not Found"}}}`:    ErrTxnNotFound,
		`{"transaction_details":{}}`: ErrTxnNotFound,
	} {
		body := body
		g2 := gw(t, func(c *Config) {
			c.HTTPClient = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
			})}
		})
		if _, err := g2.Status(context.Background(), "RC-a-1"); !errors.Is(err, want) {
			t.Fatalf("%s: %v", body, err)
		}
	}
	// test mode: never touches network
	tm := gw(t, func(c *Config) {
		c.TestMode = true
		c.HTTPClient = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("network"); return nil, nil })}
	})
	if _, err := tm.Status(context.Background(), "RC-a-1"); !errors.Is(err, ErrUnavailable) {
		t.Fatal("test mode")
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type fakePayRepo struct {
	ports.PaymentRepo
	stale []domain.Payment
}

func (f *fakePayRepo) ListStaleInitiated(ctx context.Context, before time.Time) ([]domain.Payment, error) {
	return f.stale, nil
}

type fakeGW struct {
	ports.PaymentGateway
	res map[string]error
	ev  map[string]ports.PaymentEvent
}

func (f *fakeGW) Status(ctx context.Context, txnid string) (ports.PaymentEvent, error) {
	return f.ev[txnid], f.res[txnid]
}

func TestReconciler(t *testing.T) {
	now := time.Now()
	repo := &fakePayRepo{stale: []domain.Payment{
		{TxnID: "RC-paid", AmountPaise: 100, CreatedAt: now.Add(-20 * time.Minute)},
		{TxnID: "RC-pend", AmountPaise: 100, CreatedAt: now.Add(-20 * time.Minute)},
		{TxnID: "RC-nf-young", AmountPaise: 100, CreatedAt: now.Add(-20 * time.Minute)},
		{TxnID: "RC-nf-old", AmountPaise: 100, CreatedAt: now.Add(-3 * time.Hour)},
		{TxnID: "RC-err", AmountPaise: 100, CreatedAt: now.Add(-3 * time.Hour)},
	}}
	g := &fakeGW{
		res: map[string]error{"RC-pend": ErrPending, "RC-nf-young": ErrTxnNotFound, "RC-nf-old": ErrTxnNotFound, "RC-err": ErrUnavailable},
		ev:  map[string]ports.PaymentEvent{"RC-paid": {TxnID: "RC-paid", EventID: "e1", Kind: ports.PayEventSuccess, AmountPaise: 100}},
	}
	o := &fakeOrders{}
	tick := make(chan time.Time)
	r := &Reconciler{Payments: repo, Gateway: g, Orders: o, Now: func() time.Time { return now }, Tick: tick}
	n, err := r.RunOnce(context.Background())
	if err != nil || n != 2 || len(o.events) != 2 {
		t.Fatalf("n=%d err=%v ev=%v", n, err, o.events)
	}
	if o.events[0].TxnID != "RC-paid" || o.events[1].TxnID != "RC-nf-old" || o.events[1].Kind != ports.PayEventFailed {
		t.Fatalf("%+v", o.events)
	}
	// ticker-driven loop
	o.events = nil
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	tick <- now
	tick <- now // second send proves first run finished
	cancel()
	<-done
	if len(o.events) < 2 {
		t.Fatalf("loop did not reconcile: %d", len(o.events))
	}
}

func TestDetailsFromForm(t *testing.T) {
	d := DetailsFromForm(map[string]string{
		"mode": "UPI", "bankcode": "INTENT", "field8": "QR", "field3": "dev.nishmal-1@okicici", "PG_TYPE": "UPI-PG",
		"bank_ref_num": "670912708363", "unmappedstatus": "captured", "error": "E000", "error_Message": "No Error",
		"addedon": "2026-12-09 11:39:47",
	})
	if d.Method != "upi_qr" || d.Mode != "UPI" || d.BankCode != "INTENT" || d.Source != "QR" || d.BankRef != "670912708363" {
		t.Fatalf("%+v", d)
	}
	if d.PayerVPA != "dev.nishmal-1@okicici" || d.UnmappedState != "captured" || d.ErrorMessage != "" {
		t.Fatalf("%+v", d)
	}
	if got := d.PaidAt.UTC().Format("2006-01-02 15:04:05"); got != "2026-12-09 06:09:47" {
		t.Fatalf("IST->UTC %s", got)
	}
	if m := DetailsFromForm(map[string]string{"mode": "UPI", "bankcode": "INTENT"}).Method; m != "upi_intent" {
		t.Fatal(m)
	}
	if m := DetailsFromForm(map[string]string{"mode": "UPI", "bankcode": "UPI"}).Method; m != "upi_collect" {
		t.Fatal(m)
	}
	if m := DetailsFromForm(map[string]string{"mode": "CC", "card_no": "512345XXXXXX2346"}); m.Method != "card" || m.CardMask != "512345XXXXXX2346" {
		t.Fatalf("%+v", m)
	}
	if MaskVPA("dev.nishmal-1@okicici") != "de***@okicici" || MaskVPA("nope") != "" || MaskVPA("a@b") != "a***@b" {
		t.Fatal("mask")
	}
}
