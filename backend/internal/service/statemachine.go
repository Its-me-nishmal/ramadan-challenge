package service

import "ramadanchallenge/internal/domain"

type S = domain.OrderStatus

var paidStates = []S{domain.OrderPaid, domain.OrderPacked, domain.OrderReady, domain.OrderCollected, domain.OrderDelivered}

// onlineNext is the full online state machine (CONTRACT section 6).
var onlineNext = map[S][]S{
	domain.OrderCreated:          {domain.OrderPaymentInitiated, domain.OrderCancelled},
	domain.OrderPaymentInitiated: {domain.OrderPaid, domain.OrderPaymentFailed, domain.OrderCancelled},
	domain.OrderPaid:             {domain.OrderPacked, domain.OrderRefundPending, domain.OrderRefunded, domain.OrderDisputed},
	domain.OrderPacked:           {domain.OrderReady, domain.OrderRefundPending, domain.OrderRefunded, domain.OrderDisputed},
	domain.OrderReady:            {domain.OrderCollected, domain.OrderDelivered, domain.OrderRefundPending, domain.OrderRefunded, domain.OrderDisputed},
	domain.OrderCollected:        {domain.OrderRefundPending, domain.OrderRefunded, domain.OrderDisputed},
	domain.OrderDelivered:        {domain.OrderRefundPending, domain.OrderRefunded, domain.OrderDisputed},
	domain.OrderRefundPending:    {domain.OrderRefunded, domain.OrderDisputed},
	domain.OrderDisputed:         {domain.OrderRefunded},
}

// cashNext is the cash state machine. cash_recorded -> cancelled is an addition
// (reject a bogus entry and free its stock).
var cashNext = map[S][]S{
	domain.OrderCashRecorded: {domain.OrderCashVerified, domain.OrderCancelled},
	domain.OrderCashVerified: {domain.OrderPacked},
	domain.OrderPacked:       {domain.OrderReady},
	domain.OrderReady:        {domain.OrderCollected, domain.OrderDelivered},
}

// systemOnly targets can never be requested through Transition: payment events
// (OnPayment), initiation (Create) and cash verification (VerifyCash).
var systemOnly = map[S]bool{
	domain.OrderPaymentInitiated: true, domain.OrderPaid: true, domain.OrderPaymentFailed: true,
	domain.OrderRefunded: true, domain.OrderDisputed: true, domain.OrderCashVerified: true,
}

func machine(ch domain.Channel) map[S][]S {
	if ch == domain.ChannelCash {
		return cashNext
	}
	return onlineNext
}

// CanTransition reports whether the full state machine permits from -> to.
func CanTransition(ch domain.Channel, from, to S) bool {
	for _, n := range machine(ch)[from] {
		if n == to {
			return true
		}
	}
	return false
}

// ActorCanTransition is CanTransition minus the system-only targets.
func ActorCanTransition(ch domain.Channel, from, to S) bool {
	return !systemOnly[to] && CanTransition(ch, from, to)
}

var knownStatuses = map[S]bool{
	domain.OrderCreated: true, domain.OrderPaymentInitiated: true, domain.OrderPaid: true, domain.OrderCashRecorded: true,
	domain.OrderCashVerified: true, domain.OrderPacked: true, domain.OrderReady: true, domain.OrderCollected: true,
	domain.OrderDelivered: true, domain.OrderPaymentFailed: true, domain.OrderCancelled: true,
	domain.OrderRefundPending: true, domain.OrderRefunded: true, domain.OrderDisputed: true,
}
