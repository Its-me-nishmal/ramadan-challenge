package ports

import "context"

// Extensions added by Agent E (integration + hardening). Additive only.

// EventForgetter is implemented by PaymentRepo implementations. ForgetEvent removes an
// (txnid, eventID) mark written by MarkEventSeen so a gateway retry can be processed again.
// The order service calls it when processing failed for a transient reason, otherwise the
// event would be swallowed forever as "already seen".
type EventForgetter interface {
	ForgetEvent(ctx context.Context, txnid, eventID string) error
}
