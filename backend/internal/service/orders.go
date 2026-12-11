package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

const maxQty = 50

// OrderSvc implements ports.OrderService.
type OrderSvc struct{ c *core }

var _ ports.OrderService = (*OrderSvc)(nil)

// ---- validation helpers ----

func normalizePhone(p string) (string, bool) {
	var d []rune
	for _, r := range p {
		if unicode.IsDigit(r) {
			d = append(d, r)
		}
	}
	s := string(d)
	if len(s) == 12 && strings.HasPrefix(s, "91") {
		s = s[2:]
	}
	if len(s) != 10 {
		return "", false
	}
	return s, true
}

func cleanName(n string) (string, bool) {
	n = strings.TrimSpace(n)
	if n == "" || len([]rune(n)) > 80 {
		return "", false
	}
	return n, true
}

func (c *core) openCampaign(camp *domain.Campaign) error {
	if camp.Status != domain.CampaignLive {
		return ports.ErrStateLocked
	}
	if camp.StateCode != c.cfg.StateCode {
		return fmt.Errorf("%w: campaign not open in this state", ports.ErrInvalid)
	}
	now := c.now()
	if !camp.StartsAt.IsZero() && now.Before(camp.StartsAt) {
		return ports.ErrStateLocked
	}
	if !camp.EndsAt.IsZero() && !now.Before(camp.EndsAt) {
		return ports.ErrStateLocked
	}
	return nil
}

func (c *core) releaseStock(ctx context.Context, productID string, qty int) {
	_ = c.st.Products.ReleaseStock(ctx, productID, qty)
}

func (c *core) nextReceipt(ctx context.Context) (string, error) {
	n, err := c.st.Sequences.Next(ctx, "receipt")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("RC-R-%06d", n), nil
}

// ---- Create ----

func (s *OrderSvc) Create(ctx context.Context, in ports.CreateOrderInput) (*ports.CreateOrderResult, error) {
	c := s.c
	if in.Qty < 1 || in.Qty > maxQty {
		return nil, fmt.Errorf("%w: qty must be 1..%d", ports.ErrInvalid, maxQty)
	}
	name, ok := cleanName(in.BuyerName)
	if !ok {
		return nil, fmt.Errorf("%w: buyer name", ports.ErrInvalid)
	}
	phone, ok := normalizePhone(in.BuyerPhone)
	if !ok {
		return nil, fmt.Errorf("%w: buyer phone", ports.ErrInvalid)
	}
	if len(in.IdempotencyKey) > 128 {
		return nil, fmt.Errorf("%w: idempotency key too long", ports.ErrInvalid)
	}
	camp, err := c.st.Campaigns.BySlug(ctx, in.CampaignSlug)
	if err != nil {
		return nil, err
	}
	if err := c.openCampaign(camp); err != nil {
		return nil, err
	}
	prod, err := c.st.Products.ByID(ctx, in.ProductID)
	if err != nil || prod.CampaignID != camp.ID || !prod.IsSellable() {
		return nil, fmt.Errorf("%w: product", ports.ErrInvalid)
	}
	pickupPoint, delName, delAddr := in.PickupPoint, "", ""
	if camp.Fulfilment.Delivery {
		// Delivery campaigns have no pickup point; name and address are optional unless the admin requires the address.
		pickupPoint = ""
		var ok1, ok2 bool
		delName, ok1 = cleanLine(in.DeliveryName, 80, false)
		delAddr, ok2 = cleanLine(in.DeliveryAddress, 300, true)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("%w: delivery details too long", ports.ErrInvalid)
		}
		if camp.Fulfilment.AddressRequired && delAddr == "" {
			return nil, fmt.Errorf("%w: delivery address required", ports.ErrInvalid)
		}
	} else if len(camp.PickupPoints) > 0 && !contains(camp.PickupPoints, in.PickupPoint) {
		return nil, fmt.Errorf("%w: pickup point", ports.ErrInvalid)
	}
	key := ""
	if in.IdempotencyKey != "" {
		key = "online:" + in.IdempotencyKey
		if res, err := s.replay(ctx, key, in, phone); res != nil || err != nil {
			return res, err
		}
	}
	volID := ""
	if in.VolunteerRef != "" {
		if v, err := c.st.Volunteers.ByRef(ctx, in.VolunteerRef); err == nil && v.CampaignID == camp.ID {
			volID = v.ID
		}
	}
	if err := c.ensureCache(ctx, camp.ID); err != nil {
		return nil, err
	}
	if err := c.st.Products.ReserveStock(ctx, prod.ID, in.Qty); err != nil {
		return nil, err
	}
	now := c.now()
	orderID := newID()
	token := c.trackToken(orderID)
	o := &domain.Order{
		ID: orderID, CampaignID: camp.ID, MahalID: camp.MahalID, ProductID: prod.ID, Qty: in.Qty,
		AmountPaise: prod.PricePaise * int64(in.Qty), Buyer: domain.Buyer{Name: name, Phone: phone, ShowName: in.ShowName},
		VolunteerID: volID, Channel: domain.ChannelOnline, PickupPoint: pickupPoint, Delivery: camp.Fulfilment.Delivery, DeliveryName: delName, DeliveryAddress: delAddr, DeliveryState: camp.StateCode,
		Status: domain.OrderCreated, TrackTokenHash: hashToken(token), IdempotencyKey: key, CreatedAt: now, UpdatedAt: now,
	}
	if err := c.st.Orders.Create(ctx, o); err != nil {
		c.releaseStock(ctx, prod.ID, in.Qty)
		if errors.Is(err, ports.ErrDuplicate) && key != "" {
			if res, rerr := s.replay(ctx, key, in, phone); res != nil || rerr != nil {
				return res, rerr
			}
		}
		return nil, err
	}
	pay := &domain.Payment{
		ID: newID(), OrderID: o.ID, MahalID: o.MahalID, CampaignID: o.CampaignID, TxnID: newTxnID(camp.Slug, now), AmountPaise: o.AmountPaise,
		Status: domain.PaymentInitiated, EventsSeen: []string{}, CreatedAt: now, UpdatedAt: now,
	}
	if err := c.st.Payments.Create(ctx, pay); err != nil {
		s.abandon(ctx, o)
		return nil, err
	}
	o2, err := c.st.Orders.CompareAndSetStatus(ctx, o.ID, []S{domain.OrderCreated}, domain.OrderPaymentInitiated)
	if err != nil {
		s.abandon(ctx, o)
		return nil, err
	}
	c.publishStock(ctx, prod.ID, camp.ID)
	c.pub("admin:"+o2.MahalID, "order", map[string]any{"order": o2})
	c.publishPending(ctx, camp.ID, camp.MahalID)
	return &ports.CreateOrderResult{Order: *o2, Payment: *pay, TrackToken: token}, nil
}

// abandon cancels a half-created order and frees its stock.
func (s *OrderSvc) abandon(ctx context.Context, o *domain.Order) {
	if _, err := s.c.st.Orders.CompareAndSetStatus(ctx, o.ID, []S{domain.OrderCreated}, domain.OrderCancelled); err == nil {
		s.c.releaseStock(ctx, o.ProductID, o.Qty)
	}
}

func (s *OrderSvc) replay(ctx context.Context, key string, in ports.CreateOrderInput, phone string) (*ports.CreateOrderResult, error) {
	o, err := s.c.st.Orders.ByIdempotencyKey(ctx, key)
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if o.ProductID != in.ProductID || o.Qty != in.Qty || o.Buyer.Phone != phone {
		return nil, fmt.Errorf("%w: idempotency key reused with different payload", ports.ErrConflict)
	}
	// A concurrent duplicate can see the order before the winner wrote its payment row.
	var pay *domain.Payment
	for i := 0; ; i++ {
		pay, err = s.c.st.Payments.ByOrderID(ctx, o.ID)
		if err == nil {
			break
		}
		if !errors.Is(err, ports.ErrNotFound) {
			return nil, err
		}
		if i >= 40 {
			return nil, fmt.Errorf("%w: original request still in progress", ports.ErrConflict)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	if o, err = s.c.st.Orders.ByID(ctx, o.ID); err != nil {
		return nil, err
	}
	return &ports.CreateOrderResult{Order: *o, Payment: *pay, TrackToken: s.c.trackToken(o.ID)}, nil
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// ---- OnPayment ----

func (s *OrderSvc) OnPayment(ctx context.Context, ev ports.PaymentEvent) (retErr error) {
	c := s.c
	pay, err := c.st.Payments.ByTxnID(ctx, ev.TxnID)
	if err != nil {
		return err
	}
	eventID := ev.EventID
	if eventID == "" {
		eventID = string(ev.Kind) + ":" + ev.PayURef
	}
	first, err := c.st.Payments.MarkEventSeen(ctx, ev.TxnID, eventID)
	if err != nil {
		return err
	}
	if !first {
		return nil
	}
	// A transient failure must not swallow the gateway's retry: un-mark the event.
	defer func() {
		if retErr != nil && transientErr(retErr) {
			if f, ok := c.st.Payments.(ports.EventForgetter); ok {
				_ = f.ForgetEvent(context.WithoutCancel(ctx), ev.TxnID, eventID)
			}
		}
	}()
	o, err := c.st.Orders.ByID(ctx, pay.OrderID)
	if err != nil {
		return err
	}
	if ev.Kind == ports.PayEventSuccess && pay.Status == domain.PaymentSuccess && pay.PayURef != "" && ev.PayURef != "" && ev.PayURef != pay.PayURef {
		// Same txnid, second gateway reference: the buyer was charged twice. Never overwrite the first payment's details.
		s.onDuplicatePayment(ctx, o, pay, ev)
		return nil
	}
	if ev.Detail != nil && (ev.Kind == ports.PayEventSuccess || ev.Kind == ports.PayEventFailed) {
		if rec, ok := c.st.Payments.(ports.PaymentDetailsRecorder); ok {
			_ = rec.SetDetails(context.WithoutCancel(ctx), ev.TxnID, *ev.Detail) // best effort: never blocks the payment decision
		}
	}
	switch ev.Kind {
	case ports.PayEventSuccess:
		if ev.AmountPaise > 0 && ev.AmountPaise != pay.AmountPaise {
			c.alert(o.MahalID, "amount_mismatch", fmt.Sprintf("order %s: paid %d, expected %d", o.ID, ev.AmountPaise, pay.AmountPaise))
			return fmt.Errorf("%w: amount mismatch", ports.ErrInvalid)
		}
		return s.onSuccess(ctx, o, pay, ev)
	case ports.PayEventFailed:
		return s.onFailed(ctx, o, pay, ev)
	case ports.PayEventRefund:
		return s.onRefund(ctx, o, pay, ev)
	case ports.PayEventDispute:
		return s.onDispute(ctx, o, pay, ev)
	}
	return fmt.Errorf("%w: unknown payment event kind %q", ports.ErrInvalid, ev.Kind)
}

// transientErr reports errors worth retrying (infrastructure), as opposed to permanent rejections.
func transientErr(err error) bool {
	for _, e := range []error{ports.ErrInvalid, ports.ErrNotFound, ports.ErrConflict, ports.ErrDuplicate, ports.ErrStateLocked, ports.ErrForbidden} {
		if errors.Is(err, e) {
			return false
		}
	}
	return true
}

func (s *OrderSvc) onSuccess(ctx context.Context, o *domain.Order, pay *domain.Payment, ev ports.PaymentEvent) error {
	c := s.c
	if err := c.ensureCache(ctx, o.CampaignID); err != nil {
		return err
	}
	var paid *domain.Order
	err := c.st.RunTx(ctx, func(ctx context.Context) error {
		po, err := c.st.Orders.CompareAndSetStatus(ctx, o.ID, []S{domain.OrderCreated, domain.OrderPaymentInitiated}, domain.OrderPaid)
		if errors.Is(err, ports.ErrConflict) {
			return nil // already handled or no longer payable
		}
		if err != nil {
			return err
		}
		if err := c.st.Products.ConfirmSold(ctx, o.ProductID, o.Qty); err != nil {
			return err
		}
		now := c.now()
		if err := c.st.Ledger.Append(ctx,
			domain.LedgerEntry{ID: "sale-" + o.ID, Type: domain.LedgerSale, CampaignID: o.CampaignID, MahalID: o.MahalID, OrderID: o.ID, AmountPaise: o.AmountPaise, Ref: pay.TxnID, CreatedAt: now},
			domain.LedgerEntry{ID: "gwfee-" + o.ID, Type: domain.LedgerGatewayFee, CampaignID: o.CampaignID, MahalID: o.MahalID, OrderID: o.ID, AmountPaise: -domain.FeeOf(o.AmountPaise, c.cfg.GatewayBPS), Ref: pay.TxnID, CreatedAt: now},
		); err != nil {
			return err
		}
		if err := c.st.Payments.SetStatus(ctx, pay.TxnID, domain.PaymentSuccess, ev.PayURef); err != nil {
			return err
		}
		if err := s.issueReceipt(ctx, po); err != nil {
			return err
		}
		paid = po
		return nil
	})
	if err != nil {
		return err
	}
	if paid == nil {
		cur, gerr := c.st.Orders.ByID(ctx, o.ID)
		if gerr == nil && (cur.Status == domain.OrderCancelled || cur.Status == domain.OrderPaymentFailed) {
			c.alert(o.MahalID, "payment_on_closed_order", fmt.Sprintf("order %s is %s but payment %s succeeded; refund needed", o.ID, cur.Status, pay.TxnID))
		}
		return nil
	}
	camp, err := c.st.Campaigns.ByID(ctx, paid.CampaignID)
	if err != nil {
		return nil
	}
	c.publishSale(ctx, paid, camp.GoalQty)
	c.autoAdvance(ctx, paid)
	return nil
}

func (s *OrderSvc) issueReceipt(ctx context.Context, o *domain.Order) error {
	rs, ok := s.c.st.Orders.(ports.ReceiptSetter)
	if !ok {
		return nil
	}
	no, err := s.c.nextReceipt(ctx)
	if err != nil {
		return err
	}
	if err := rs.SetReceiptNo(ctx, o.ID, no); err != nil {
		return err
	}
	o.ReceiptNo = no
	return nil
}

func (s *OrderSvc) onFailed(ctx context.Context, o *domain.Order, pay *domain.Payment, ev ports.PaymentEvent) error {
	c := s.c
	var failed *domain.Order
	err := c.st.RunTx(ctx, func(ctx context.Context) error {
		fo, err := c.st.Orders.CompareAndSetStatus(ctx, o.ID, []S{domain.OrderCreated, domain.OrderPaymentInitiated}, domain.OrderPaymentFailed)
		if errors.Is(err, ports.ErrConflict) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := c.st.Products.ReleaseStock(ctx, o.ProductID, o.Qty); err != nil {
			return err
		}
		failed = fo
		return c.st.Payments.SetStatus(ctx, pay.TxnID, domain.PaymentFailed, ev.PayURef)
	})
	if err != nil || failed == nil {
		return err
	}
	c.publishOrderStatus(failed)
	c.publishStock(ctx, failed.ProductID, failed.CampaignID)
	c.publishPending(ctx, failed.CampaignID, failed.MahalID)
	return nil
}

func (s *OrderSvc) onRefund(ctx context.Context, o *domain.Order, pay *domain.Payment, ev ports.PaymentEvent) error {
	c := s.c
	if err := c.ensureCache(ctx, o.CampaignID); err != nil {
		return err
	}
	refund := o.AmountPaise
	if ev.AmountPaise > 0 && ev.AmountPaise <= o.AmountPaise {
		refund = ev.AmountPaise
	}
	var done *domain.Order
	err := c.st.RunTx(ctx, func(ctx context.Context) error {
		ro, err := c.st.Orders.CompareAndSetStatus(ctx, o.ID, append(append([]S{}, paidStates...), domain.OrderRefundPending, domain.OrderDisputed), domain.OrderRefunded)
		if errors.Is(err, ports.ErrConflict) {
			return nil
		}
		if err != nil {
			return err
		}
		if su, ok := c.st.Products.(ports.SoldReleaser); ok {
			err = su.UnsellStock(ctx, o.ProductID, o.Qty)
		} else {
			err = c.st.Products.ReleaseStock(ctx, o.ProductID, o.Qty)
		}
		if err != nil {
			return err
		}
		if err := c.st.Ledger.Append(ctx, domain.LedgerEntry{ID: "refund-" + o.ID, Type: domain.LedgerRefund, CampaignID: o.CampaignID, MahalID: o.MahalID, OrderID: o.ID, AmountPaise: -refund, Ref: pay.TxnID, CreatedAt: c.now()}); err != nil {
			return err
		}
		done = ro
		return c.st.Payments.SetStatus(ctx, pay.TxnID, domain.PaymentRefunded, ev.PayURef)
	})
	if err != nil || done == nil {
		return err
	}
	d := c.applyRefund(done, refund)
	camp := "camp:" + done.CampaignID
	c.pub(camp, "total", map[string]any{"total_paise": d.total, "packs_sold": d.packs, "delta_paise": d.delta})
	c.pub(camp, "leaderboard", d.board)
	c.publishStock(ctx, done.ProductID, done.CampaignID)
	c.publishOrderStatus(done)
	c.publishPending(ctx, done.CampaignID, done.MahalID)
	c.pub("super", "campaign_totals", map[string]any{"campaign_id": done.CampaignID, "total_paise": d.total})
	if done.PayoutID != "" {
		c.alert(done.MahalID, "refund_after_payout", fmt.Sprintf("order %s refunded after payout %s; adjust next payout", done.ID, done.PayoutID))
	}
	return nil
}

func (s *OrderSvc) onDispute(ctx context.Context, o *domain.Order, pay *domain.Payment, ev ports.PaymentEvent) error {
	c := s.c
	var done *domain.Order
	err := c.st.RunTx(ctx, func(ctx context.Context) error {
		do, err := c.st.Orders.CompareAndSetStatus(ctx, o.ID, append(append([]S{}, paidStates...), domain.OrderRefundPending), domain.OrderDisputed)
		if errors.Is(err, ports.ErrConflict) {
			return nil
		}
		if err != nil {
			return err
		}
		done = do
		return c.st.Payments.SetStatus(ctx, pay.TxnID, domain.PaymentDisputed, ev.PayURef)
	})
	if err != nil || done == nil {
		return err
	}
	c.publishOrderStatus(done)
	c.alert(done.MahalID, "dispute", fmt.Sprintf("order %s disputed; payout held", done.ID))
	c.publishPending(ctx, done.CampaignID, done.MahalID)
	return nil
}

// ---- actor-driven transitions ----

func (c *core) requireAdmin(a ports.Actor, mahalID string) error {
	switch a.Role {
	case ports.RoleSuper:
		return nil
	case ports.RoleMahalAdmin:
		if a.MahalID != "" && a.MahalID == mahalID {
			return nil
		}
	}
	return ports.ErrForbidden
}

func (s *OrderSvc) Transition(ctx context.Context, a ports.Actor, orderID string, to domain.OrderStatus) (*domain.Order, error) {
	c := s.c
	if a.Role != ports.RoleSuper && a.Role != ports.RoleMahalAdmin {
		return nil, ports.ErrForbidden
	}
	if !knownStatuses[to] {
		return nil, fmt.Errorf("%w: unknown status %q", ports.ErrInvalid, to)
	}
	o, err := c.st.Orders.ByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if err := c.requireAdmin(a, o.MahalID); err != nil {
		return nil, err
	}
	if !ActorCanTransition(o.Channel, o.Status, to) {
		return nil, fmt.Errorf("%w: %s -> %s", ports.ErrStateLocked, o.Status, to)
	}
	before := o.Status
	var upd *domain.Order
	err = c.st.RunTx(ctx, func(ctx context.Context) error {
		u, err := c.st.Orders.CompareAndSetStatus(ctx, o.ID, []S{before}, to)
		if err != nil {
			return err
		}
		if to == domain.OrderCancelled {
			if err := c.st.Products.ReleaseStock(ctx, o.ProductID, o.Qty); err != nil {
				return err
			}
			if o.Channel == domain.ChannelOnline {
				if p, perr := c.st.Payments.ByOrderID(ctx, o.ID); perr == nil {
					_ = c.st.Payments.SetStatus(ctx, p.TxnID, domain.PaymentFailed, "")
				}
			}
		}
		upd = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	c.publishOrderStatus(upd)
	if to == domain.OrderCancelled {
		c.publishStock(ctx, upd.ProductID, upd.CampaignID)
	}
	if to == domain.OrderRefundPending {
		c.alert(upd.MahalID, "refund_requested", fmt.Sprintf("order %s awaiting refund", upd.ID))
	}
	c.publishPending(ctx, upd.CampaignID, upd.MahalID)
	c.audit(ctx, a, "order.transition", "order:"+upd.ID, map[string]any{"status": before}, map[string]any{"status": to})
	return upd, nil
}

// ---- cash ----

func (s *OrderSvc) RecordCash(ctx context.Context, a ports.Actor, in ports.CashInput) (*domain.Order, error) {
	c := s.c
	if a.Role != ports.RoleVolunteer || a.VolunteerID == "" {
		return nil, ports.ErrForbidden
	}
	if in.IdempotencyKey == "" || len(in.IdempotencyKey) > 128 {
		return nil, fmt.Errorf("%w: idempotency key required", ports.ErrInvalid)
	}
	if in.Qty < 1 || in.Qty > maxQty {
		return nil, fmt.Errorf("%w: qty must be 1..%d", ports.ErrInvalid, maxQty)
	}
	name, ok := cleanName(in.BuyerName)
	if !ok {
		return nil, fmt.Errorf("%w: buyer name", ports.ErrInvalid)
	}
	phone, ok := normalizePhone(in.BuyerPhone)
	if !ok {
		return nil, fmt.Errorf("%w: buyer phone", ports.ErrInvalid)
	}
	key := "cash:" + a.VolunteerID + ":" + in.IdempotencyKey
	if o, err := c.st.Orders.ByIdempotencyKey(ctx, key); err == nil {
		return o, nil
	} else if !errors.Is(err, ports.ErrNotFound) {
		return nil, err
	}
	vol, err := c.st.Volunteers.ByID(ctx, a.VolunteerID)
	if err != nil || vol.Status != "active" {
		return nil, ports.ErrForbidden
	}
	camp, err := c.st.Campaigns.ByID(ctx, vol.CampaignID)
	if err != nil {
		return nil, err
	}
	if err := c.openCampaign(camp); err != nil {
		return nil, err
	}
	prod, err := c.st.Products.ByID(ctx, in.ProductID)
	if err != nil || prod.CampaignID != camp.ID || !prod.IsSellable() {
		return nil, fmt.Errorf("%w: product", ports.ErrInvalid)
	}
	amount := prod.PricePaise * int64(in.Qty)
	if in.AmountPaise != amount {
		return nil, fmt.Errorf("%w: amount must be %d", ports.ErrInvalid, amount)
	}
	if err := c.ensureCache(ctx, camp.ID); err != nil {
		return nil, err
	}
	if err := c.st.Products.ReserveStock(ctx, prod.ID, in.Qty); err != nil {
		return nil, err
	}
	receipt, err := c.nextReceipt(ctx)
	if err != nil {
		c.releaseStock(ctx, prod.ID, in.Qty)
		return nil, err
	}
	now := c.now()
	cts := in.ClientTS
	if cts.IsZero() {
		cts = now
	}
	o := &domain.Order{
		ID: newID(), CampaignID: camp.ID, MahalID: camp.MahalID, ProductID: prod.ID, Qty: in.Qty, AmountPaise: amount,
		Buyer: domain.Buyer{Name: name, Phone: phone}, VolunteerID: vol.ID, Channel: domain.ChannelCash,
		DeliveryState: camp.StateCode, Status: domain.OrderCashRecorded, IdempotencyKey: key, ReceiptNo: receipt,
		CreatedAt: now, UpdatedAt: now,
	}
	entry := &domain.CashEntry{ID: newID(), OrderID: o.ID, VolunteerID: vol.ID, AmountPaise: amount, ReceiptNo: receipt, ClientTS: cts, CreatedAt: now}
	err = c.st.RunTx(ctx, func(ctx context.Context) error {
		if err := c.st.Orders.Create(ctx, o); err != nil {
			return err
		}
		return c.st.Cash.Create(ctx, entry)
	})
	if err != nil {
		c.releaseStock(ctx, prod.ID, in.Qty)
		if errors.Is(err, ports.ErrDuplicate) {
			if ex, gerr := c.st.Orders.ByIdempotencyKey(ctx, key); gerr == nil {
				return ex, nil
			}
		}
		return nil, err
	}
	c.pub("vol:"+vol.ID, "cash_state", map[string]any{"id": entry.ID, "state": "recorded"})
	c.publishStock(ctx, prod.ID, camp.ID)
	c.pub("admin:"+o.MahalID, "order", map[string]any{"order": o})
	c.publishPending(ctx, camp.ID, camp.MahalID)
	return o, nil
}

func (s *OrderSvc) VerifyCash(ctx context.Context, a ports.Actor, cashID string) error {
	c := s.c
	if a.Role != ports.RoleSuper && a.Role != ports.RoleMahalAdmin {
		return ports.ErrForbidden
	}
	entry, err := c.st.Cash.ByID(ctx, cashID)
	if errors.Is(err, ports.ErrNotFound) {
		// The admin UI only knows the order id (staff orders do not carry the cash entry id).
		entry, err = c.st.Cash.ByOrderID(ctx, cashID)
	}
	if err != nil {
		return err
	}
	o, err := c.st.Orders.ByID(ctx, entry.OrderID)
	if err != nil {
		return err
	}
	if err := c.requireAdmin(a, o.MahalID); err != nil {
		return err
	}
	if o.Status != domain.OrderCashRecorded {
		return fmt.Errorf("%w: order is %s", ports.ErrStateLocked, o.Status)
	}
	if err := c.ensureCache(ctx, o.CampaignID); err != nil {
		return err
	}
	var verified *domain.Order
	err = c.st.RunTx(ctx, func(ctx context.Context) error {
		vo, err := c.st.Orders.CompareAndSetStatus(ctx, o.ID, []S{domain.OrderCashRecorded}, domain.OrderCashVerified)
		if err != nil {
			if errors.Is(err, ports.ErrConflict) {
				return ports.ErrStateLocked
			}
			return err
		}
		if err := c.st.Cash.Verify(ctx, entry.ID, a.UID, c.now()); err != nil {
			return err
		}
		if err := c.st.Products.ConfirmSold(ctx, o.ProductID, o.Qty); err != nil {
			return err
		}
		if err := c.st.Ledger.Append(ctx, domain.LedgerEntry{ID: "sale-" + o.ID, Type: domain.LedgerSale, CampaignID: o.CampaignID, MahalID: o.MahalID, OrderID: o.ID, AmountPaise: o.AmountPaise, Ref: entry.ReceiptNo, CreatedAt: c.now()}); err != nil {
			return err
		}
		verified = vo
		return nil
	})
	if err != nil {
		return err
	}
	camp, err := c.st.Campaigns.ByID(ctx, verified.CampaignID)
	goal := 0
	if err == nil {
		goal = camp.GoalQty
	}
	c.pub("vol:"+entry.VolunteerID, "cash_state", map[string]any{"id": entry.ID, "state": "verified"})
	c.publishSale(ctx, verified, goal)
	c.autoAdvance(ctx, verified)
	c.audit(ctx, a, "cash.verify", "cash:"+entry.ID, nil, map[string]any{"order_id": o.ID, "amount_paise": o.AmountPaise})
	return nil
}

// ---- reads ----

func (s *OrderSvc) GetPublic(ctx context.Context, orderID, trackToken string) (*domain.Order, error) {
	o, err := s.c.st.Orders.ByID(ctx, orderID)
	if err != nil || !tokenMatches(o.TrackTokenHash, trackToken) {
		return nil, ports.ErrNotFound
	}
	return o, nil
}

func (s *OrderSvc) ListForAdmin(ctx context.Context, a ports.Actor, f ports.OrderFilter) ([]domain.Order, error) {
	switch a.Role {
	case ports.RoleSuper:
	case ports.RoleMahalAdmin:
		if a.MahalID == "" || (f.MahalID != "" && f.MahalID != a.MahalID) {
			return nil, ports.ErrForbidden
		}
		f.MahalID = a.MahalID
	default:
		return nil, ports.ErrForbidden
	}
	return s.c.st.Orders.List(ctx, f)
}

// Reconcile polls the gateway for payments still "initiated" for longer than olderThan
// and feeds terminal results through OnPayment (idempotent). Returns events applied.
func (s *OrderSvc) Reconcile(ctx context.Context, olderThan time.Duration) (int, error) {
	if s.c.gw == nil {
		return 0, nil
	}
	stale, err := s.c.st.Payments.ListStaleInitiated(ctx, s.c.now().Add(-olderThan))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range stale {
		ev, err := s.c.gw.Status(ctx, p.TxnID)
		if err != nil {
			continue
		}
		if ev.Kind != ports.PayEventSuccess && ev.Kind != ports.PayEventFailed {
			continue
		}
		ev.TxnID = p.TxnID
		ev.EventID = "recon:" + string(ev.Kind)
		if err := s.OnPayment(ctx, ev); err == nil {
			n++
		}
	}
	return n, nil
}

// onDuplicatePayment flags a second successful charge against an already-paid transaction.
// Money was taken twice, so it is audited and alerted for a manual refund; ledger and stock stay untouched.
func (s *OrderSvc) onDuplicatePayment(ctx context.Context, o *domain.Order, pay *domain.Payment, ev ports.PaymentEvent) {
	c := s.c
	after := map[string]any{"order_id": o.ID, "txnid": pay.TxnID, "first_payu_ref": pay.PayURef, "duplicate_payu_ref": ev.PayURef, "amount_paise": ev.AmountPaise}
	if ev.Detail != nil {
		after["method"] = ev.Detail.Method
		after["bank_ref"] = ev.Detail.BankRef
	}
	c.audit(ctx, ports.Actor{Role: ports.RolePublic}, "payment.duplicate", "payment:"+pay.TxnID, nil, after)
	c.alert(o.MahalID, "duplicate_payment", fmt.Sprintf("order %s was charged twice (txn %s, refs %s and %s); refund the second payment", o.ID, pay.TxnID, pay.PayURef, ev.PayURef))
}
