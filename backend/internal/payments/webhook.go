package payments

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"ramadanchallenge/internal/ports"
)

// Webhook holds the decision logic for POST /v1/webhooks/payu, independent of HTTP framing.
type Webhook struct {
	Gateway ports.PaymentGateway
	Orders  ports.OrderService
	Log     *slog.Logger
}

// Handle returns the HTTP status to answer PayU with. It never exposes failure details.
//
//	foreign txnid           -> 200 (account-wide webhook, not ours)
//	bad/missing hash        -> 400
//	pending/unknown status  -> 200 ignored
//	unprocessable for us    -> 200 (retrying cannot help; logged)
//	transient failure       -> 500 (PayU retries)
func (w *Webhook) Handle(ctx context.Context, form map[string]string) int {
	log := w.Log
	if log == nil {
		log = slog.Default()
	}
	if !strings.HasPrefix(form["txnid"], TxnPrefix) {
		return http.StatusOK
	}
	ev, err := w.Gateway.VerifyWebhook(form)
	switch {
	case errors.Is(err, ErrIgnored):
		return http.StatusOK
	case err != nil:
		log.Warn("payu webhook rejected", "txnid", form["txnid"], "reason", classifyErr(err))
		return http.StatusBadRequest
	}
	if err := w.Orders.OnPayment(ctx, ev); err != nil {
		switch {
		case errors.Is(err, ports.ErrNotFound), errors.Is(err, ports.ErrInvalid),
			errors.Is(err, ports.ErrConflict), errors.Is(err, ports.ErrDuplicate), errors.Is(err, ports.ErrStateLocked):
			log.Warn("payu webhook not applied", "txnid", ev.TxnID, "kind", ev.Kind, "err", err)
			return http.StatusOK
		}
		log.Error("payu webhook processing failed", "txnid", ev.TxnID, "err", err)
		return http.StatusInternalServerError
	}
	return http.StatusOK
}

func classifyErr(err error) string {
	switch {
	case errors.Is(err, ErrBadHash):
		return "bad_hash"
	case errors.Is(err, ErrBadAmount):
		return "bad_amount"
	}
	return "invalid"
}
