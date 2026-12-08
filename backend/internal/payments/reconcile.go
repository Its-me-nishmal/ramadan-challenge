package payments

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"ramadanchallenge/internal/ports"
)

// Reconciler polls PayU for payments stuck in `initiated`.
type Reconciler struct {
	Payments   ports.PaymentRepo
	Gateway    ports.PaymentGateway
	Orders     ports.OrderService
	Log        *slog.Logger
	StaleAfter time.Duration // default 15m
	// GiveUpAfter: a txn PayU has never heard of is failed after this age. Default 1h.
	GiveUpAfter time.Duration
	Interval    time.Duration // default 5m
	Now         func() time.Time
	// Tick, if set, replaces the internal ticker (tests).
	Tick <-chan time.Time
}

func (r *Reconciler) defaults() {
	if r.StaleAfter <= 0 {
		r.StaleAfter = 15 * time.Minute
	}
	if r.GiveUpAfter <= 0 {
		r.GiveUpAfter = time.Hour
	}
	if r.Interval <= 0 {
		r.Interval = 5 * time.Minute
	}
	if r.Now == nil {
		r.Now = time.Now
	}
	if r.Log == nil {
		r.Log = slog.Default()
	}
}

// RunOnce reconciles one batch; returns number of events applied.
func (r *Reconciler) RunOnce(ctx context.Context) (int, error) {
	r.defaults()
	now := r.Now()
	stale, err := r.Payments.ListStaleInitiated(ctx, now.Add(-r.StaleAfter))
	if err != nil {
		return 0, err
	}
	applied := 0
	for _, p := range stale {
		if ctx.Err() != nil {
			return applied, ctx.Err()
		}
		ev, err := r.Gateway.Status(ctx, p.TxnID)
		switch {
		case errors.Is(err, ErrTxnNotFound):
			if now.Sub(p.CreatedAt) < r.GiveUpAfter {
				continue
			}
			ev = ports.PaymentEvent{TxnID: p.TxnID, EventID: EventID(p.TxnID, "notfound", ""),
				Kind: ports.PayEventFailed, AmountPaise: p.AmountPaise}
		case errors.Is(err, ErrPending):
			continue
		case err != nil:
			r.Log.Warn("reconcile status failed", "txnid", p.TxnID, "err", err)
			continue
		}
		if err := r.Orders.OnPayment(ctx, ev); err != nil {
			r.Log.Warn("reconcile apply failed", "txnid", p.TxnID, "err", err)
			continue
		}
		applied++
	}
	return applied, nil
}

// Run blocks until ctx is done.
func (r *Reconciler) Run(ctx context.Context) {
	r.defaults()
	tick := r.Tick
	if tick == nil {
		t := time.NewTicker(r.Interval)
		defer t.Stop()
		tick = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			if n, err := r.RunOnce(ctx); err != nil {
				r.Log.Error("reconcile run failed", "err", err)
			} else if n > 0 {
				r.Log.Info("reconciled payments", "applied", n)
			}
		}
	}
}
