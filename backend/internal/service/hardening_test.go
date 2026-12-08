package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// flakyOrders fails ByID while failing is set, simulating a transient DB error mid-webhook.
type flakyOrders struct {
	ports.OrderRepo
	failing atomic.Bool
}

var errBoom = errors.New("db unavailable")

func (f *flakyOrders) ByID(ctx context.Context, id string) (*domain.Order, error) {
	if f.failing.Load() {
		return nil, errBoom
	}
	return f.OrderRepo.ByID(ctx, id)
}

func (f *flakyOrders) SetReceiptNo(ctx context.Context, orderID, no string) error {
	return f.OrderRepo.(ports.ReceiptSetter).SetReceiptNo(ctx, orderID, no)
}

// A transient failure after the event was marked seen must not swallow PayU's retry.
func TestWebhookRetryAfterTransientFailureIsProcessed(t *testing.T) {
	e := newEnv(t, 10, 100)
	res, err := e.create(1)
	must(t, err)
	flaky := &flakyOrders{OrderRepo: e.st.Orders}
	st2 := *e.st
	st2.Orders = flaky
	svc := New(&st2, e.hub, nil, e.clk, Config{TrackSecret: []byte("secret")})
	ev := ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: "ev-retry", Kind: ports.PayEventSuccess, AmountPaise: res.Payment.AmountPaise, PayURef: "m1"}

	flaky.failing.Store(true)
	if err := svc.Orders.OnPayment(e.ctx, ev); !errors.Is(err, errBoom) {
		t.Fatalf("want transient error, got %v", err)
	}
	flaky.failing.Store(false)
	if err := svc.Orders.OnPayment(e.ctx, ev); err != nil {
		t.Fatalf("retry: %v", err)
	}
	o, _ := e.st.Orders.ByID(e.ctx, res.Order.ID)
	if o.Status != domain.OrderPaid {
		t.Fatalf("retry swallowed: status %s", o.Status)
	}
	// and a further replay is a no-op
	if err := svc.Orders.OnPayment(e.ctx, ev); err != nil {
		t.Fatal(err)
	}
	if n, sum := e.ledger(domain.LedgerSale); n != 1 || sum != price {
		t.Fatalf("sale rows %d sum %d", n, sum)
	}
}

// A permanent rejection (amount mismatch) stays marked: replays do not re-alert.
func TestAmountMismatchIsPermanentlyConsumed(t *testing.T) {
	e := newEnv(t, 10, 100)
	res, err := e.create(1)
	must(t, err)
	ev := ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: "ev-bad", Kind: ports.PayEventSuccess, AmountPaise: 1, PayURef: "m"}
	if err := e.svc.Orders.OnPayment(e.ctx, ev); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	if err := e.svc.Orders.OnPayment(e.ctx, ev); err != nil {
		t.Fatalf("replay should be a silent no-op: %v", err)
	}
}
