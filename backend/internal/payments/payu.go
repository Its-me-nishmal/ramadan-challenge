// Package payments implements ports.PaymentGateway for PayU, the webhook decision logic and
// the reconciliation job. Hash scheme follows PayU India's checkout spec.
package payments

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// TxnPrefix marks transactions owned by this service. PayU webhooks are account-wide.
const TxnPrefix = "RC-"

var (
	ErrBadHash     = errors.New("payments: bad hash")
	ErrIgnored     = errors.New("payments: event ignored") // pending / unknown status
	ErrPending     = errors.New("payments: still pending") // verify_payment says not final
	ErrTxnNotFound = errors.New("payments: txn unknown to payu")
	ErrUnavailable = errors.New("payments: status check unavailable")
	ErrBadAmount   = errors.New("payments: bad amount")
	errNotOurTxn   = errors.New("payments: foreign txnid")
)

// Config for the PayU gateway.
type Config struct {
	Key           string // PG_API_KEY
	Salt          string // PG_SALT
	ActionURL     string // PG_API_URL (checkout form action)
	InfoURL       string // PG_INFO_API_URL (postservice host, e.g. https://info.payu.in)
	ReturnURL     string // PG_RETURN_URL (surl/furl)
	FallbackEmail string // PayU requires an email; buyers do not give one
	TestMode      bool   // PAYMENT_TEST_MODE: never call verify_payment
	HTTPClient    *http.Client
}

// PayU implements ports.PaymentGateway.
type PayU struct {
	cfg  Config
	http *http.Client
}

var _ ports.PaymentGateway = (*PayU)(nil)

func NewPayU(cfg Config) *PayU {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	if cfg.ActionURL == "" {
		cfg.ActionURL = "https://test.payu.in/_payment"
	}
	if cfg.InfoURL == "" {
		if strings.Contains(cfg.ActionURL, "test.payu.in") {
			cfg.InfoURL = "https://test.payu.in"
		} else {
			cfg.InfoURL = "https://info.payu.in"
		}
	}
	if cfg.FallbackEmail == "" {
		cfg.FallbackEmail = "noreply@example.com"
	}
	return &PayU{cfg: cfg, http: cfg.HTTPClient}
}

// FormatAmount renders paise as "500.00" without floats.
func FormatAmount(p domain.Paise) string {
	neg := ""
	if p < 0 {
		neg, p = "-", -p
	}
	return fmt.Sprintf("%s%d.%02d", neg, p/100, p%100)
}

// ParseAmount parses "500", "500.5", "500.50" into paise without floats.
func ParseAmount(s string) (domain.Paise, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "-") {
		return 0, ErrBadAmount
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 && strings.Trim(frac[2:], "0") != "" {
		return 0, ErrBadAmount
	}
	if len(frac) > 2 {
		frac = frac[:2]
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 || w > 1<<40 {
		return 0, ErrBadAmount
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, ErrBadAmount
	}
	return w*100 + f, nil
}

func sha512hex(s string) string {
	sum := sha512.Sum512([]byte(s))
	return hex.EncodeToString(sum[:])
}

// RequestHash: sha512(key|txnid|amount|productinfo|firstname|email|udf1..udf5||||||SALT).
func RequestHash(key, salt string, f map[string]string) string {
	return sha512hex(fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s||||||%s",
		key, f["txnid"], f["amount"], f["productinfo"], f["firstname"], f["email"],
		f["udf1"], f["udf2"], f["udf3"], f["udf4"], f["udf5"], salt))
}

// ResponseHash: sha512([additionalCharges|]SALT|status||||||udf5..udf1|email|firstname|productinfo|amount|txnid|key).
func ResponseHash(salt string, f map[string]string) string {
	base := fmt.Sprintf("%s|%s||||||%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s",
		salt, f["status"], f["udf5"], f["udf4"], f["udf3"], f["udf2"], f["udf1"],
		f["email"], f["firstname"], f["productinfo"], f["amount"], f["txnid"], f["key"])
	if ac := f["additionalCharges"]; ac != "" {
		base = ac + "|" + base
	}
	return sha512hex(base)
}

func cleanName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == ' ' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			b.WriteRune(r)
		}
		if b.Len() >= 40 {
			break
		}
	}
	if n := strings.TrimSpace(b.String()); n != "" {
		return n
	}
	return "Buyer"
}

func cleanPhone(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	if len(d) > 10 {
		d = d[len(d)-10:]
	}
	return d
}

// udf keeps only characters PayU accepts in udf fields and caps the length.
func udf(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

// BuildRequest returns the PayU form-post params. udf1..udf5 carry our own references so every
// PayU report/webhook can be traced back without a lookup: udf1 order id, udf2 mahal id,
// udf3 campaign id, udf4 volunteer id ("" for direct buyers), udf5 product id.
// PayU only allows plain characters in udf fields; our ids are hex or "mahal-<hex>", which is safe.
func (g *PayU) BuildRequest(order domain.Order, p domain.Payment, buyer domain.Buyer) (string, map[string]string, error) {
	if !strings.HasPrefix(p.TxnID, TxnPrefix) {
		return "", nil, fmt.Errorf("payments: txnid %q lacks %s prefix", p.TxnID, TxnPrefix)
	}
	if p.AmountPaise <= 0 || p.AmountPaise != order.AmountPaise {
		return "", nil, ErrBadAmount
	}
	if g.cfg.Key == "" || g.cfg.Salt == "" {
		return "", nil, errors.New("payments: PG_API_KEY/PG_SALT not configured")
	}
	f := map[string]string{
		"key":         g.cfg.Key,
		"txnid":       p.TxnID,
		"amount":      FormatAmount(p.AmountPaise),
		"productinfo": fmt.Sprintf("Dates pack x%d", order.Qty),
		"firstname":   cleanName(buyer.Name),
		"email":       g.cfg.FallbackEmail,
		"phone":       cleanPhone(buyer.Phone),
		"surl":        g.cfg.ReturnURL,
		"furl":        g.cfg.ReturnURL,
		"udf1":        order.ID,
		"udf2":        udf(order.MahalID),
		"udf3":        udf(order.CampaignID),
		"udf4":        udf(order.VolunteerID),
		"udf5":        udf(order.ProductID),
	}
	f["hash"] = RequestHash(g.cfg.Key, g.cfg.Salt, f)
	return g.cfg.ActionURL, f, nil
}

// EventID is deterministic: sha256(txnid|status|mihpayid) hex prefix.
func EventID(txnid, status, mihpayid string) string {
	sum := sha256.Sum256([]byte(txnid + "|" + strings.ToLower(status) + "|" + mihpayid))
	return hex.EncodeToString(sum[:16])
}

// VerifyWebhook checks the reverse hash (constant time) and parses the event.
func (g *PayU) VerifyWebhook(form map[string]string) (ports.PaymentEvent, error) {
	txnid := form["txnid"]
	if !strings.HasPrefix(txnid, TxnPrefix) {
		return ports.PaymentEvent{}, errNotOurTxn
	}
	got := strings.ToLower(strings.TrimSpace(form["hash"]))
	if got == "" {
		return ports.PaymentEvent{}, ErrBadHash
	}
	want := ResponseHash(g.cfg.Salt, form)
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return ports.PaymentEvent{}, ErrBadHash
	}
	// Key must be ours too (it is inside the hash, but be explicit).
	if form["key"] != g.cfg.Key {
		return ports.PaymentEvent{}, ErrBadHash
	}
	amtStr := form["amount"]
	if amtStr == "" {
		amtStr = form["amt"]
	}
	amt, err := ParseAmount(amtStr)
	if err != nil {
		return ports.PaymentEvent{}, err
	}
	status := strings.ToLower(form["status"])
	kind, ok := classify(form, status)
	if !ok {
		return ports.PaymentEvent{}, ErrIgnored
	}
	mih := form["mihpayid"]
	return ports.PaymentEvent{
		TxnID:       txnid,
		EventID:     EventID(txnid, string(kind)+":"+status, mih),
		Kind:        kind,
		AmountPaise: amt,
		PayURef:     mih,
		Detail:      DetailsFromForm(form),
	}, nil
}

var istZone = time.FixedZone("IST", 5*3600+1800)

// MaskVPA keeps the first two characters of a UPI handle: "dev.nishmal-1@okicici" -> "de***@okicici".
func MaskVPA(v string) string {
	v = strings.TrimSpace(v)
	user, host, ok := strings.Cut(v, "@")
	if !ok || user == "" {
		return ""
	}
	if len(user) > 2 {
		user = user[:2]
	}
	return user + "***@" + host
}

// DetailsFromForm extracts how a payment was made from a PayU callback/webhook form (or the
// verify_payment transaction map). The payer UPI ID is kept in full; callers that show it to
// mahal admins must pass it through MaskVPA.
func DetailsFromForm(f map[string]string) *domain.PaymentDetails {
	mode := strings.ToUpper(strings.TrimSpace(f["mode"]))
	bank := strings.ToUpper(strings.TrimSpace(f["bankcode"]))
	src := strings.ToUpper(strings.TrimSpace(f["field8"]))
	d := &domain.PaymentDetails{
		Mode: mode, BankCode: bank, PGType: f["PG_TYPE"], BankRef: firstNonEmpty(f["bank_ref_num"], f["bank_ref_no"]),
		UnmappedState: strings.ToLower(f["unmappedstatus"]), ErrorCode: f["error"], ErrorMessage: f["error_Message"],
	}
	if d.ErrorCode == "E000" && (d.ErrorMessage == "" || strings.EqualFold(d.ErrorMessage, "No Error")) {
		d.ErrorMessage = ""
	}
	switch mode {
	case "UPI":
		d.Source = src
		d.PayerVPA = strings.TrimSpace(f["field3"])
		switch {
		case src == "QR":
			d.Method = "upi_qr"
		case bank == "INTENT":
			d.Method = "upi_intent"
		case bank == "UPI":
			d.Method = "upi_collect"
		default:
			d.Method = "upi"
		}
	case "CC", "DC":
		d.Method, d.CardMask = "card", f["card_no"]
	case "NB":
		d.Method = "netbanking"
	case "CASH", "WALLET":
		d.Method = "wallet"
	case "EMI":
		d.Method = "emi"
	default:
		d.Method = "other"
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", f["addedon"], istZone); err == nil {
		d.PaidAt = t.UTC()
	}
	return d
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func classify(form map[string]string, status string) (ports.PaymentEventKind, bool) {
	tag := strings.ToLower(form["event"] + " " + form["action"] + " " + form["unmappedstatus"])
	switch {
	case strings.Contains(tag, "dispute") || strings.Contains(tag, "chargeback"):
		return ports.PayEventDispute, true
	case strings.Contains(tag, "refund") || status == "refund" || status == "refunded":
		return ports.PayEventRefund, true
	}
	switch status {
	case "success":
		return ports.PayEventSuccess, true
	case "failure", "failed", "usercancelled", "dropped", "bounced":
		return ports.PayEventFailed, true
	}
	return "", false
}

// Status polls verify_payment for reconciliation.
func (g *PayU) Status(ctx context.Context, txnid string) (ports.PaymentEvent, error) {
	if g.cfg.TestMode || g.cfg.Key == "" || g.cfg.Salt == "" {
		return ports.PaymentEvent{}, ErrUnavailable
	}
	form := url.Values{
		"key":     {g.cfg.Key},
		"command": {"verify_payment"},
		"var1":    {txnid},
		"hash":    {sha512hex(fmt.Sprintf("%s|verify_payment|%s|%s", g.cfg.Key, txnid, g.cfg.Salt))},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(g.cfg.InfoURL, "/")+"/merchant/postservice?form=2", strings.NewReader(form.Encode()))
	if err != nil {
		return ports.PaymentEvent{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := g.http.Do(req)
	if err != nil {
		return ports.PaymentEvent{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return ports.PaymentEvent{}, fmt.Errorf("%w: http %d", ErrUnavailable, resp.StatusCode)
	}
	return parseVerify(body, txnid)
}

func parseVerify(body []byte, txnid string) (ports.PaymentEvent, error) {
	var res struct {
		TransactionDetails map[string]map[string]any `json:"transaction_details"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return ports.PaymentEvent{}, fmt.Errorf("%w: parse", ErrUnavailable)
	}
	d, ok := res.TransactionDetails[txnid]
	if !ok {
		return ports.PaymentEvent{}, ErrTxnNotFound
	}
	str := func(k string) string {
		switch v := d[k].(type) {
		case string:
			return v
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
		return ""
	}
	status := strings.ToLower(str("status"))
	mih := str("mihpayid")
	if mih == "Not Found" || status == "not found" {
		return ports.PaymentEvent{}, ErrTxnNotFound
	}
	amtStr := str("amt")
	if amtStr == "" {
		amtStr = str("transaction_amount")
	}
	amt, err := ParseAmount(amtStr)
	if err != nil {
		return ports.PaymentEvent{}, err
	}
	kind, ok := classify(map[string]string{}, status)
	if !ok {
		return ports.PaymentEvent{}, ErrPending
	}
	flat := map[string]string{}
	for k := range d {
		flat[k] = str(k)
	}
	return ports.PaymentEvent{
		TxnID:       txnid,
		EventID:     EventID(txnid, string(kind)+":"+status, mih),
		Kind:        kind,
		AmountPaise: amt,
		PayURef:     mih,
		Detail:      DetailsFromForm(flat),
	}, nil
}
