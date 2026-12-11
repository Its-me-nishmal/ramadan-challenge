package service

import (
	"testing"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

func (e *env) setFulfilment(f domain.Fulfilment) {
	e.t.Helper()
	c, err := e.st.Campaigns.ByID(e.ctx, "c1")
	must(e.t, err)
	c.Fulfilment = f
	must(e.t, e.st.Campaigns.Update(e.ctx, c))
}

func (e *env) status(id string) domain.OrderStatus {
	o, err := e.st.Orders.ByID(e.ctx, id)
	must(e.t, err)
	return o.Status
}

func TestAutoPackAndReadyOnline(t *testing.T) {
	e := newEnv(t, 20, 20)

	// Off: stays paid.
	if got := e.status(e.paidOrder(1).Order.ID); got != domain.OrderPaid {
		t.Fatalf("default must stay paid, got %s", got)
	}
	// Auto-pack only.
	e.setFulfilment(domain.Fulfilment{AutoPack: true})
	if got := e.status(e.paidOrder(1).Order.ID); got != domain.OrderPacked {
		t.Fatalf("auto-pack: want packed, got %s", got)
	}
	// Auto-ready packs first, then readies.
	e.setFulfilment(domain.Fulfilment{AutoReady: true})
	if got := e.status(e.paidOrder(1).Order.ID); got != domain.OrderReady {
		t.Fatalf("auto-ready: want ready, got %s", got)
	}
}

func TestAutoAdvanceCash(t *testing.T) {
	e := newEnv(t, 20, 20)
	e.setFulfilment(domain.Fulfilment{AutoPack: true, AutoReady: true})
	vol := ports.Actor{Role: ports.RoleVolunteer, UID: "u-v1", VolunteerID: "v1"}
	o, err := e.svc.Orders.RecordCash(e.ctx, vol, ports.CashInput{ProductID: "p1", Qty: 1, BuyerName: "Cash Buyer", BuyerPhone: "9123456780", AmountPaise: price, IdempotencyKey: "cash-auto-1", ClientTS: e.clk.t})
	must(t, err)
	entry, err := e.st.Cash.ByOrderID(e.ctx, o.ID)
	must(t, err)
	must(t, e.svc.Orders.VerifyCash(e.ctx, e.admin, entry.ID))
	if got := e.status(o.ID); got != domain.OrderReady {
		t.Fatalf("cash auto: want ready, got %s", got)
	}
	// Verifying by the order id (what the admin UI sends) works too.
	o2, err := e.svc.Orders.RecordCash(e.ctx, vol, ports.CashInput{ProductID: "p1", Qty: 1, BuyerName: "Cash Buyer", BuyerPhone: "9123456781", AmountPaise: price, IdempotencyKey: "cash-auto-2", ClientTS: e.clk.t})
	must(t, err)
	must(t, e.svc.Orders.VerifyCash(e.ctx, e.admin, o2.ID))
	if got := e.status(o2.ID); got != domain.OrderReady {
		t.Fatalf("verify by order id: want ready, got %s", got)
	}
}

func TestSweepAutoMovesAlreadyPaidOrders(t *testing.T) {
	e := newEnv(t, 20, 20)
	a := e.paidOrder(1).Order.ID
	b := e.paidOrder(1).Order.ID
	e.setFulfilment(domain.Fulfilment{AutoPack: true})
	if n := e.svc.Orders.SweepAuto(e.ctx, "c1"); n != 2 {
		t.Fatalf("swept %d", n)
	}
	if e.status(a) != domain.OrderPacked || e.status(b) != domain.OrderPacked {
		t.Fatalf("both should be packed: %s %s", e.status(a), e.status(b))
	}
}

func TestDeliveryModeOptionalAndRequiredAddress(t *testing.T) {
	e := newEnv(t, 20, 20)
	e.setFulfilment(domain.Fulfilment{Delivery: true})
	// No pickup point, no name/address: allowed (all optional).
	res, err := e.create(1, func(in *ports.CreateOrderInput) { in.PickupPoint = "" })
	must(t, err)
	if res.Order.PickupPoint != "" || res.Order.DeliveryAddress != "" {
		t.Fatalf("unexpected: %+v", res.Order)
	}
	// Details are stored trimmed; a bogus pickup point is ignored in delivery mode.
	res, err = e.create(1, func(in *ports.CreateOrderInput) {
		in.PickupPoint = "Nowhere"
		in.DeliveryName = "  Amina  "
		in.DeliveryAddress = " House 4,\nMain Road "
	})
	must(t, err)
	if res.Order.PickupPoint != "" || res.Order.DeliveryName != "Amina" || res.Order.DeliveryAddress != "House 4,\nMain Road" {
		t.Fatalf("stored wrong: %+v", res.Order)
	}
	// Address required.
	e.setFulfilment(domain.Fulfilment{Delivery: true, AddressRequired: true})
	if _, err := e.create(1, func(in *ports.CreateOrderInput) { in.PickupPoint = "" }); err == nil {
		t.Fatal("missing address must be rejected when required")
	}
	if _, err := e.create(1, func(in *ports.CreateOrderInput) { in.DeliveryAddress = "Flat 2" }); err != nil {
		t.Fatalf("with address: %v", err)
	}
	// Pickup mode ignores delivery fields and still enforces pickup point.
	e.setFulfilment(domain.Fulfilment{})
	if _, err := e.create(1, func(in *ports.CreateOrderInput) { in.PickupPoint = "Nowhere" }); err == nil {
		t.Fatal("pickup mode must still validate the pickup point")
	}
}
