// Package service implements the Ramadan Challenge business logic against ports.
package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// Config holds service settings. Zero values fall back to defaults.
type Config struct {
	FeeBPS        int64  // default 500 (5%)
	GatewayBPS    int64  // default 200 (2%)
	StateCode     string // default "KL"; campaigns must be in this state
	TrackSecret   []byte // HMAC key for track tokens; random per process when empty
	PublicBaseURL string // used to build receipt URLs
}

func (c Config) withDefaults() Config {
	if c.FeeBPS == 0 {
		c.FeeBPS = 500
	}
	if c.GatewayBPS == 0 {
		c.GatewayBPS = 200
	}
	if c.StateCode == "" {
		c.StateCode = "KL"
	}
	if len(c.TrackSecret) == 0 {
		c.TrackSecret = randBytes(32)
	}
	return c
}

// SystemClock is the real clock.
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

// Services bundles all four services sharing one core (shared in-memory caches).
type Services struct {
	Orders    *OrderSvc
	Campaigns *CampaignSvc
	Payouts   *PayoutSvc
	GST       *GSTSvc
}

// New builds all services on a single shared core. Prefer this over the individual constructors.
func New(store *ports.Store, hub ports.Hub, gw ports.PaymentGateway, clock ports.Clock, cfg Config) *Services {
	c := newCore(store, hub, gw, clock, cfg)
	return &Services{Orders: &OrderSvc{c}, Campaigns: &CampaignSvc{c}, Payouts: &PayoutSvc{c}, GST: &GSTSvc{c}}
}

// Individual constructors (each creates its own core; caches are NOT shared between them).
func NewOrderService(store *ports.Store, hub ports.Hub, gw ports.PaymentGateway, clock ports.Clock, cfg Config) *OrderSvc {
	return &OrderSvc{newCore(store, hub, gw, clock, cfg)}
}
func NewCampaignService(store *ports.Store, hub ports.Hub, gw ports.PaymentGateway, clock ports.Clock, cfg Config) *CampaignSvc {
	return &CampaignSvc{newCore(store, hub, gw, clock, cfg)}
}
func NewPayoutService(store *ports.Store, hub ports.Hub, gw ports.PaymentGateway, clock ports.Clock, cfg Config) *PayoutSvc {
	return &PayoutSvc{newCore(store, hub, gw, clock, cfg)}
}
func NewGSTMeter(store *ports.Store, hub ports.Hub, gw ports.PaymentGateway, clock ports.Clock, cfg Config) *GSTSvc {
	return &GSTSvc{newCore(store, hub, gw, clock, cfg)}
}

type volStat struct {
	name  string
	packs int
}

type campCache struct {
	totalPaise domain.Paise
	packs      int
	vols       map[string]*volStat
	milestones map[int]bool
	recent     []ports.SaleView // newest first

	// Leaderboard v2 (see board.go). "Today" is the IST calendar day of the ORDER's created_at.
	board     domain.BoardSettings
	dayKey    string         // IST day (YYYY-MM-DD) the *Today fields belong to
	volsToday map[string]int // volunteer id -> packs sold today
	buyers    map[string]*buyerStat
}

type core struct {
	st  *ports.Store
	hub ports.Hub
	gw  ports.PaymentGateway
	clk ports.Clock
	cfg Config

	mu    sync.Mutex
	camps map[string]*campCache
}

func newCore(st *ports.Store, hub ports.Hub, gw ports.PaymentGateway, clk ports.Clock, cfg Config) *core {
	if clk == nil {
		clk = SystemClock{}
	}
	return &core{st: st, hub: hub, gw: gw, clk: clk, cfg: cfg.withDefaults(), camps: map[string]*campCache{}}
}

func (c *core) now() time.Time { return c.clk.Now().UTC() }

func (c *core) pub(scope, typ string, data any) {
	if c.hub != nil {
		c.hub.Publish(scope, typ, data)
	}
}

// ---- ids / tokens ----

func randBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return b
}

func newID() string { return hex.EncodeToString(randBytes(16)) }

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func encodeBase32(n uint64, width int) string {
	out := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		out[i] = crockford[n%32]
		n /= 32
	}
	return string(out)
}

// newTxnID returns "RC-<short>-<ulid-ish>" (<= 25 chars, PayU limit).
func newTxnID(slug string, now time.Time) string {
	short := make([]byte, 0, 4)
	for _, r := range strings.ToUpper(slug) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			short = append(short, byte(r))
			if len(short) == 4 {
				break
			}
		}
	}
	for len(short) < 4 {
		short = append(short, 'X')
	}
	rnd := randBytes(10)
	tail := make([]byte, 10)
	for i, b := range rnd {
		tail[i] = crockford[int(b)%32]
	}
	return "RC-" + string(short) + "-" + encodeBase32(uint64(now.Unix()), 6) + string(tail)
}

// trackToken is derived from the order ID with an HMAC so a retried idempotent
// Create can return the same token. Only its SHA-256 hash is stored.
func (c *core) trackToken(orderID string) string {
	m := hmac.New(sha256.New, c.cfg.TrackSecret)
	m.Write([]byte("track:" + orderID))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func tokenMatches(stored, token string) bool {
	if stored == "" || token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(hashToken(token))) == 1
}

// ---- caches ----

func milestonePercents() []int { return []int{25, 50, 75, 100} }

func saleView(o *domain.Order) ports.SaleView {
	v := ports.SaleView{Qty: o.Qty, ProductID: o.ProductID, At: o.UpdatedAt}
	if o.Buyer.ShowName {
		if f := strings.Fields(o.Buyer.Name); len(f) > 0 {
			n := f[0]
			v.FirstName = &n
		}
	}
	if o.PickupPoint != "" {
		p := o.PickupPoint
		v.Area = &p
	}
	return v
}

// loadCache rebuilds one campaign cache from the store. Caller holds c.mu.
func (c *core) loadCacheLocked(ctx context.Context, camp *domain.Campaign) (*campCache, error) {
	tot, err := c.st.Ledger.TotalsByCampaign(ctx, camp.ID)
	if err != nil {
		return nil, err
	}
	cc := &campCache{totalPaise: tot.SalePaise + tot.RefundPaise, packs: tot.PacksSold, vols: map[string]*volStat{}, milestones: map[int]bool{},
		board: camp.Board, dayKey: istDayKey(c.now()), volsToday: map[string]int{}, buyers: map[string]*buyerStat{}}
	if err := c.loadBoardAgg(ctx, camp.ID, cc); err != nil {
		return nil, err
	}
	rows, err := c.st.Volunteers.Leaderboard(ctx, camp.ID, 0)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		cc.vols[r.VolunteerID] = &volStat{name: r.Name, packs: r.Packs}
	}
	recent, err := c.st.Orders.List(ctx, ports.OrderFilter{CampaignID: camp.ID, Status: ports.SoldStatuses, Limit: 20})
	if err != nil {
		return nil, err
	}
	for i := range recent {
		cc.recent = append(cc.recent, saleView(&recent[i]))
	}
	if camp.GoalQty > 0 {
		for _, p := range milestonePercents() {
			if cc.packs*100 >= camp.GoalQty*p {
				cc.milestones[p] = true // already passed before boot: do not re-fire
			}
		}
	}
	c.camps[camp.ID] = cc
	return cc, nil
}

// ensureCache makes sure the campaign cache is loaded. MUST be called before the
// first write of a flow so a lazy load can never double-count that write.
func (c *core) ensureCache(ctx context.Context, campaignID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.camps[campaignID]; ok {
		return nil
	}
	camp, err := c.st.Campaigns.ByID(ctx, campaignID)
	if err != nil {
		return err
	}
	_, err = c.loadCacheLocked(ctx, camp)
	return err
}

func (cc *campCache) ranking() []ports.LeaderRow {
	rows := make([]ports.LeaderRow, 0, len(cc.vols))
	for id, v := range cc.vols {
		if v.packs > 0 {
			rows = append(rows, ports.LeaderRow{Name: v.name, Packs: v.packs, VolunteerID: id})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Packs != rows[j].Packs {
			return rows[i].Packs > rows[j].Packs
		}
		return rows[i].VolunteerID < rows[j].VolunteerID
	})
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows
}

func (cc *campCache) rankOf(volID string) int {
	for _, r := range cc.ranking() {
		if r.VolunteerID == volID {
			return r.Rank
		}
	}
	return 0
}

type cacheDelta struct {
	total      domain.Paise
	packs      int
	delta      domain.Paise
	board      ports.BoardRows
	rank       int
	rankDelta  int
	milestones []int
	sale       *ports.SaleView
}

// applySale updates counters for a newly sold order.
func (c *core) applySale(ctx context.Context, o *domain.Order, goal int) cacheDelta {
	volName := ""
	if o.VolunteerID != "" {
		if v, err := c.st.Volunteers.ByID(ctx, o.VolunteerID); err == nil {
			volName = v.Name
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cc := c.camps[o.CampaignID]
	if cc == nil {
		return cacheDelta{}
	}
	cc.rollLocked(c.now())
	oldRank := 0
	if o.VolunteerID != "" {
		oldRank = cc.rankOf(o.VolunteerID)
		if oldRank == 0 {
			oldRank = len(cc.ranking()) + 1 // newcomer: treated as entering from last
		}
	}
	cc.totalPaise += o.AmountPaise
	cc.packs += o.Qty
	if o.VolunteerID != "" {
		vs := cc.vols[o.VolunteerID]
		if vs == nil {
			vs = &volStat{name: volName}
			cc.vols[o.VolunteerID] = vs
		}
		vs.packs += o.Qty
	}
	cc.boardAdd(o, o.Qty, volName)
	sv := saleView(o)
	cc.recent = append([]ports.SaleView{sv}, cc.recent...)
	if len(cc.recent) > 20 {
		cc.recent = cc.recent[:20]
	}
	d := cacheDelta{total: cc.totalPaise, packs: cc.packs, delta: o.AmountPaise, sale: &sv, board: cc.boardRows()}
	if o.VolunteerID != "" {
		d.rank = cc.rankOf(o.VolunteerID)
		d.rankDelta = oldRank - d.rank
	}
	if goal > 0 {
		for _, p := range milestonePercents() {
			if !cc.milestones[p] && cc.packs*100 >= goal*p {
				cc.milestones[p] = true
				d.milestones = append(d.milestones, p)
			}
		}
	}
	return d
}

func (c *core) applyRefund(o *domain.Order, refund domain.Paise) cacheDelta {
	c.mu.Lock()
	defer c.mu.Unlock()
	cc := c.camps[o.CampaignID]
	if cc == nil {
		return cacheDelta{}
	}
	cc.rollLocked(c.now())
	cc.totalPaise -= refund
	cc.packs -= o.Qty
	if vs := cc.vols[o.VolunteerID]; vs != nil {
		vs.packs -= o.Qty
	}
	cc.boardAdd(o, -o.Qty, "")
	return cacheDelta{total: cc.totalPaise, packs: cc.packs, delta: -refund, board: cc.boardRows()}
}

func topRows(rows []ports.LeaderRow, n int) []ports.LeaderRow {
	if len(rows) > n {
		rows = rows[:n]
	}
	out := make([]ports.LeaderRow, len(rows))
	copy(out, rows)
	return out
}

// ---- publishing helpers ----

func (c *core) publishOrderStatus(o *domain.Order) {
	c.pub("order:"+o.ID, "status", map[string]any{"status": o.Status, "at": c.now()})
	c.pub("admin:"+o.MahalID, "order", map[string]any{"order": o})
}

func (c *core) publishStock(ctx context.Context, productID, campaignID string) {
	p, err := c.st.Products.ByID(ctx, productID)
	if err != nil {
		return
	}
	c.pub("camp:"+campaignID, "stock", map[string]any{"product_id": productID, "stock_left": stockLeft(p)})
}

func stockLeft(p *domain.Product) int {
	n := p.StockLimit - p.StockReserved - p.StockSold
	if n < 0 {
		return 0
	}
	return n
}

func (c *core) publishPending(ctx context.Context, campaignID, mahalID string) {
	pb, err := c.pendingBoard(ctx, campaignID)
	if err != nil {
		return
	}
	c.pub("admin:"+mahalID, "pending_counts", pb)
}

func (c *core) pendingBoard(ctx context.Context, campaignID string) (*ports.PendingBoard, error) {
	counts, err := c.st.Orders.CountsByStatus(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	paidOut, err := c.st.Orders.List(ctx, ports.OrderFilter{CampaignID: campaignID, Status: []domain.OrderStatus{domain.OrderCollected, domain.OrderDelivered}})
	if err != nil {
		return nil, err
	}
	pending := 0
	for _, o := range paidOut {
		if o.PayoutID == "" {
			pending++
		}
	}
	return &ports.PendingBoard{
		PaymentInitiated:  counts[domain.OrderPaymentInitiated],
		PaidNotPacked:     counts[domain.OrderPaid] + counts[domain.OrderCashVerified],
		ReadyNotCollected: counts[domain.OrderReady],
		CashToVerify:      counts[domain.OrderCashRecorded],
		PayoutPending:     pending,
	}, nil
}

func (c *core) alert(mahalID, kind, msg string) {
	c.pub("admin:"+mahalID, "alert", map[string]any{"kind": kind, "message": msg})
}

func (c *core) audit(ctx context.Context, a ports.Actor, action, entity string, before, after any) {
	enc := func(v any) json.RawMessage {
		if v == nil {
			return nil
		}
		b, _ := json.Marshal(v)
		return b
	}
	actor := string(a.Role) + ":" + a.UID
	if a.Role == ports.RolePublic || a.UID == "" {
		actor = string(a.Role)
	}
	_ = c.st.Audit.Append(ctx, &domain.AuditLog{ID: newID(), Actor: actor, Action: action, Entity: entity, Before: enc(before), After: enc(after), At: c.now()})
}

// publishSale emits every event caused by an order becoming sold (online paid or cash verified).
func (c *core) publishSale(ctx context.Context, o *domain.Order, goal int) {
	d := c.applySale(ctx, o, goal)
	camp := "camp:" + o.CampaignID
	c.pub(camp, "total", map[string]any{"total_paise": d.total, "packs_sold": d.packs, "delta_paise": d.delta})
	if d.sale != nil {
		c.pub(camp, "sale", d.sale)
	}
	c.publishStock(ctx, o.ProductID, o.CampaignID)
	c.pub(camp, "leaderboard", d.board)
	for _, p := range d.milestones {
		c.pub(camp, "milestone", map[string]any{"kind": "percent", "value": p})
	}
	if o.VolunteerID != "" {
		c.pub("vol:"+o.VolunteerID, "my_sale", map[string]any{"order_id": o.ID, "qty": o.Qty, "amount_paise": o.AmountPaise})
		c.pub("vol:"+o.VolunteerID, "rank", map[string]any{"rank": d.rank, "delta": d.rankDelta})
	}
	c.publishOrderStatus(o)
	if o.ReceiptNo != "" {
		c.pub("order:"+o.ID, "receipt", map[string]any{"number": o.ReceiptNo, "url": c.cfg.PublicBaseURL + "/o/" + o.ID})
	}
	c.publishPending(ctx, o.CampaignID, o.MahalID)
	c.pub("super", "campaign_totals", map[string]any{"campaign_id": o.CampaignID, "total_paise": d.total})
	if st, err := (&GSTSvc{c}).Status(ctx); err == nil {
		c.pub("super", "gst_meter", st)
	}
}
