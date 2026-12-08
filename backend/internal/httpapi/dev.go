package httpapi

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/ports"
)

// formSimulator is implemented by the PayU gateway (payments.PayU.SimulateForm).
type formSimulator interface {
	SimulateForm(txnid string, amount domain.Paise, outcome string) map[string]string
}

// devSimulatorOn: ENV!=production && PAYMENT_TEST_MODE=true, and the gateway can sign forms.
func (s *Server) devSimulatorOn() bool {
	if s.Cfg == nil || !s.Cfg.DevSimulator() {
		return false
	}
	_, ok := s.Gateway.(formSimulator)
	return ok
}

const devPayPage = "/v1/dev/pay-page"

// devPay is POST /v1/dev/pay/{txnid} {outcome: success|failed}. It builds a hashed webhook event
// and runs it through payments.Webhook.Handle, the same path as POST /v1/webhooks/payu.
func (s *Server) devPay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Outcome string `json:"outcome"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	if req.Outcome != "success" && req.Outcome != "failed" {
		s.fail(w, r, invalid("outcome must be success or failed"))
		return
	}
	txn := r.PathValue("txnid")
	if !strings.HasPrefix(txn, payments.TxnPrefix) {
		s.fail(w, r, ports.ErrNotFound)
		return
	}
	p, err := s.Store.Payments.ByTxnID(r.Context(), txn)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	form := s.Gateway.(formSimulator).SimulateForm(txn, p.AmountPaise, req.Outcome)
	code := s.webhook.Handle(r.Context(), form)
	if code != http.StatusOK {
		writeError(w, r, http.StatusBadGateway, "webhook_failed", fmt.Sprintf("webhook handler answered %d", code))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "txnid": txn, "outcome": req.Outcome, "order_id": p.OrderID})
}

// devPayPage is a stand-in for PayU's hosted page: the web app form-POSTs the PayU fields here
// (action_url is rewritten to this path in dev simulator mode), the buyer presses a button, the
// simulator runs, and the browser is sent to surl (the order tracking page).
func (s *Server) devPayPageHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	_ = r.ParseForm()
	txn, amount, surl := r.Form.Get("txnid"), r.Form.Get("amount"), r.Form.Get("surl")
	if !strings.HasPrefix(txn, payments.TxnPrefix) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	// Only same-origin-ish absolute http(s) or relative targets: never reflect arbitrary schemes.
	if u, err := url.Parse(surl); err != nil || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") {
		surl = "/"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	jt, _ := json.Marshal(txn) // json.Marshal escapes <, >, & so the values are safe inside <script>
	js, _ := json.Marshal(surl)
	fmt.Fprintf(w, `<!doctype html><meta name=viewport content="width=device-width,initial-scale=1"><title>Dev PayU</title>
<body style="font-family:system-ui;max-width:420px;margin:40px auto;padding:16px"><h1>Dev PayU simulator</h1>
<p>Txn <b>%s</b><br>Amount <b>INR %s</b></p>
<p><button id=ok style="font-size:18px;padding:14px 22px;background:#0b5d46;color:#fff;border:0;border-radius:12px">Pay success</button>
<button id=no style="font-size:18px;padding:14px 22px;margin-left:8px;border-radius:12px">Pay fail</button></p>
<script>
const txn=%s, surl=%s;
async function go(outcome){await fetch('/v1/dev/pay/'+encodeURIComponent(txn),{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({outcome})});location.href=surl}
ok.onclick=()=>go('success');no.onclick=()=>go('failed')
</script></body>`, html.EscapeString(txn), html.EscapeString(amount), jt, js)
}
