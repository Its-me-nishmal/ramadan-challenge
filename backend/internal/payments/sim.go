package payments

import (
	"strings"

	"ramadanchallenge/internal/domain"
)

// SimulateForm builds a correctly hashed PayU-style webhook form for txnid, so the dev simulator
// (POST /v1/dev/pay/{txnid}) can feed the exact same code path as a real webhook. Dev/test only.
// outcome is "success" or "failed". mihpayid is deterministic per txnid+outcome so repeats are idempotent.
func (g *PayU) SimulateForm(txnid string, amount domain.Paise, outcome string) map[string]string {
	status := "failure"
	if strings.EqualFold(outcome, "success") {
		status = "success"
	}
	f := map[string]string{
		"key": g.cfg.Key, "txnid": txnid, "amount": FormatAmount(amount),
		"productinfo": "Dates pack", "firstname": "Dev", "email": g.cfg.FallbackEmail,
		"udf1": "", "udf2": "", "udf3": "", "udf4": "", "udf5": "",
		"status": status, "mihpayid": "SIM-" + txnid,
	}
	f["hash"] = ResponseHash(g.cfg.Salt, f)
	return f
}
