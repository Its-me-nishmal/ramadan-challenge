// Package mongo implements ports.Store on MongoDB (driver v2).
// MahalFlow data is read through a separate read-only database handle (see directory.go).
package mongo

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// NewStore wires every repo. client may be nil (then RunTx just runs fn).
// mahals is the read-only MahalFlow directory (see NewMahalDirectory); may be nil.
func NewStore(client *mongo.Client, db *mongo.Database, mahals ports.MahalDirectory) *ports.Store {
	s := &ports.Store{
		Campaigns:  &campaignRepo{db.Collection("campaigns")},
		Products:   &productRepo{db.Collection("products")},
		Orders:     &orderRepo{db.Collection("orders")},
		Payments:   &paymentRepo{db.Collection("payments")},
		Ledger:     &ledgerRepo{c: db.Collection("ledger"), orders: db.Collection("orders")},
		Volunteers: &volunteerRepo{c: db.Collection("volunteers"), orders: db.Collection("orders")},
		Cash:       &cashRepo{db.Collection("cash_entries")},
		Payouts:    &payoutRepo{db.Collection("supplier_payouts")},
		Audit:      &auditRepo{db.Collection("audit_logs")},
		Sequences:  &sequenceRepo{db.Collection("sequences")},
		Mahals:     mahals,
	}
	s.RunTx = func(ctx context.Context, fn func(ctx context.Context) error) error {
		return runTx(ctx, client, fn)
	}
	return s
}

// EnsureIndexes creates all required indexes (idempotent).
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	type spec struct {
		coll  string
		model mongo.IndexModel
	}
	specs := []spec{
		{"payments", mongo.IndexModel{Keys: bson.D{{Key: "txnid", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{"payments", mongo.IndexModel{Keys: bson.D{{Key: "order_id", Value: 1}}}},
		{"payments", mongo.IndexModel{Keys: bson.D{{Key: "mahal_id", Value: 1}, {Key: "created_at", Value: -1}}}},
		{"payments", mongo.IndexModel{Keys: bson.D{{Key: "status", Value: 1}, {Key: "created_at", Value: 1}}}},
		{"volunteers", mongo.IndexModel{Keys: bson.D{{Key: "ref_code", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{"volunteers", mongo.IndexModel{Keys: bson.D{{Key: "firebase_uid", Value: 1}}}},
		{"volunteers", mongo.IndexModel{Keys: bson.D{{Key: "campaign_id", Value: 1}}}},
		{"orders", mongo.IndexModel{Keys: bson.D{{Key: "idempotency_key", Value: 1}}, Options: options.Index().SetUnique(true).SetSparse(true)}},
		{"orders", mongo.IndexModel{Keys: bson.D{{Key: "campaign_id", Value: 1}, {Key: "status", Value: 1}}}},
		{"orders", mongo.IndexModel{Keys: bson.D{{Key: "mahal_id", Value: 1}, {Key: "campaign_id", Value: 1}, {Key: "status", Value: 1}}}},
		{"orders", mongo.IndexModel{Keys: bson.D{{Key: "volunteer_id", Value: 1}, {Key: "campaign_id", Value: 1}}}},
		{"ledger", mongo.IndexModel{Keys: bson.D{{Key: "mahal_id", Value: 1}, {Key: "campaign_id", Value: 1}}}},
		{"ledger", mongo.IndexModel{Keys: bson.D{{Key: "type", Value: 1}, {Key: "created_at", Value: 1}}}},
		{"ledger", mongo.IndexModel{Keys: bson.D{{Key: "campaign_id", Value: 1}, {Key: "type", Value: 1}}}},
		{"campaigns", mongo.IndexModel{Keys: bson.D{{Key: "slug", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{"campaigns", mongo.IndexModel{Keys: bson.D{{Key: "mahal_id", Value: 1}}}},
		{"products", mongo.IndexModel{Keys: bson.D{{Key: "campaign_id", Value: 1}}}},
		{"cash_entries", mongo.IndexModel{Keys: bson.D{{Key: "order_id", Value: 1}}, Options: options.Index().SetUnique(true)}},
		{"supplier_payouts", mongo.IndexModel{Keys: bson.D{{Key: "mahal_id", Value: 1}, {Key: "created_at", Value: -1}}}},
		{"audit_logs", mongo.IndexModel{Keys: bson.D{{Key: "at", Value: -1}}}},
	}
	for _, s := range specs {
		if _, err := db.Collection(s.coll).Indexes().CreateOne(ctx, s.model); err != nil {
			return errors.New("ensure index on " + s.coll + ": " + err.Error())
		}
	}
	return nil
}

func runTx(ctx context.Context, client *mongo.Client, fn func(ctx context.Context) error) error {
	if client == nil {
		return fn(ctx)
	}
	sess, err := client.StartSession()
	if err != nil {
		return fn(ctx)
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(sc context.Context) (any, error) {
		return nil, fn(sc)
	})
	if err != nil && txUnsupported(err) {
		return fn(ctx) // standalone mongod: no transactions
	}
	return err
}

func txUnsupported(err error) bool {
	var ce mongo.CommandError
	if errors.As(err, &ce) && ce.Code == 20 {
		return true
	}
	m := err.Error()
	return strings.Contains(m, "Transaction numbers are only allowed") || strings.Contains(m, "replica set")
}

// ---- helpers ----

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, mongo.ErrNoDocuments):
		return ports.ErrNotFound
	case mongo.IsDuplicateKeyError(err):
		return ports.ErrDuplicate
	}
	return err
}

func findOne[T any](ctx context.Context, c *mongo.Collection, filter any) (*T, error) {
	var v T
	if err := c.FindOne(ctx, filter).Decode(&v); err != nil {
		return nil, mapErr(err)
	}
	return &v, nil
}

func findMany[T any](ctx context.Context, c *mongo.Collection, filter any, opts ...options.Lister[options.FindOptions]) ([]T, error) {
	cur, err := c.Find(ctx, filter, opts...)
	if err != nil {
		return nil, err
	}
	out := []T{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func insert(ctx context.Context, c *mongo.Collection, doc any) error {
	_, err := c.InsertOne(ctx, doc)
	return mapErr(err)
}

func soldStatuses() bson.A {
	a := bson.A{}
	for _, s := range ports.SoldStatuses {
		a = append(a, string(s))
	}
	return a
}

// ---- campaigns ----

type campaignRepo struct{ c *mongo.Collection }

func (r *campaignRepo) BySlug(ctx context.Context, slug string) (*domain.Campaign, error) {
	return findOne[domain.Campaign](ctx, r.c, bson.M{"slug": slug})
}
func (r *campaignRepo) ByID(ctx context.Context, id string) (*domain.Campaign, error) {
	return findOne[domain.Campaign](ctx, r.c, bson.M{"_id": id})
}
func (r *campaignRepo) Create(ctx context.Context, c *domain.Campaign) error {
	return insert(ctx, r.c, c)
}
func (r *campaignRepo) Update(ctx context.Context, c *domain.Campaign) error {
	res, err := r.c.ReplaceOne(ctx, bson.M{"_id": c.ID}, c)
	if err != nil {
		return mapErr(err)
	}
	if res.MatchedCount == 0 {
		return ports.ErrNotFound
	}
	return nil
}
func (r *campaignRepo) ListByMahal(ctx context.Context, mahalID string) ([]domain.Campaign, error) {
	return findMany[domain.Campaign](ctx, r.c, bson.M{"mahal_id": mahalID}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
}
func (r *campaignRepo) ListAll(ctx context.Context) ([]domain.Campaign, error) {
	return findMany[domain.Campaign](ctx, r.c, bson.M{}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
}

// ---- products ----

type productRepo struct{ c *mongo.Collection }

func (r *productRepo) ByID(ctx context.Context, id string) (*domain.Product, error) {
	return findOne[domain.Product](ctx, r.c, bson.M{"_id": id})
}
func (r *productRepo) ListByCampaign(ctx context.Context, cid string) ([]domain.Product, error) {
	return findMany[domain.Product](ctx, r.c, bson.M{"campaign_id": cid}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
}
func (r *productRepo) Create(ctx context.Context, p *domain.Product) error {
	return insert(ctx, r.c, p)
}

// Update never overwrites stock counters.
func (r *productRepo) Update(ctx context.Context, p *domain.Product) error {
	res, err := r.c.UpdateOne(ctx, bson.M{"_id": p.ID}, bson.M{"$set": bson.M{
		"campaign_id": p.CampaignID, "sku": p.SKU, "name_ml": p.NameML, "name_en": p.NameEN, "image_url": p.ImageURL,
		"price_paise": p.PricePaise, "supplier_price_paise": p.SupplierPricePaise,
		"stock_limit": p.StockLimit, "active": p.Active,
		"approval_status": p.ApprovalStatus, "pending_price_paise": p.PendingPricePaise,
	}})
	if err != nil {
		return mapErr(err)
	}
	if res.MatchedCount == 0 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *productRepo) exists(ctx context.Context, id string) error {
	n, err := r.c.CountDocuments(ctx, bson.M{"_id": id}, options.Count().SetLimit(1))
	if err != nil {
		return err
	}
	if n == 0 {
		return ports.ErrNotFound
	}
	return nil
}

// ReserveStock is a single conditional update: reserved+sold+qty <= limit.
func (r *productRepo) ReserveStock(ctx context.Context, id string, qty int) error {
	if qty <= 0 {
		return ports.ErrOutOfStock
	}
	res, err := r.c.UpdateOne(ctx, bson.M{
		"_id":   id,
		"$expr": bson.M{"$lte": bson.A{bson.M{"$add": bson.A{"$stock_reserved", "$stock_sold", qty}}, "$stock_limit"}},
	}, bson.M{"$inc": bson.M{"stock_reserved": qty}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		if e := r.exists(ctx, id); e != nil {
			return e
		}
		return ports.ErrOutOfStock
	}
	return nil
}

func (r *productRepo) dec(ctx context.Context, id string, qty int, guard string, inc bson.M) error {
	if qty <= 0 {
		return ports.ErrConflict
	}
	res, err := r.c.UpdateOne(ctx, bson.M{"_id": id, guard: bson.M{"$gte": qty}}, bson.M{"$inc": inc})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		if e := r.exists(ctx, id); e != nil {
			return e
		}
		return ports.ErrConflict
	}
	return nil
}

func (r *productRepo) ReleaseStock(ctx context.Context, id string, qty int) error {
	return r.dec(ctx, id, qty, "stock_reserved", bson.M{"stock_reserved": -qty})
}
func (r *productRepo) ConfirmSold(ctx context.Context, id string, qty int) error {
	return r.dec(ctx, id, qty, "stock_reserved", bson.M{"stock_reserved": -qty, "stock_sold": qty})
}
func (r *productRepo) UnsellStock(ctx context.Context, id string, qty int) error {
	return r.dec(ctx, id, qty, "stock_sold", bson.M{"stock_sold": -qty})
}

// ---- orders ----

type orderRepo struct{ c *mongo.Collection }

func (r *orderRepo) Create(ctx context.Context, o *domain.Order) error { return insert(ctx, r.c, o) }
func (r *orderRepo) ByID(ctx context.Context, id string) (*domain.Order, error) {
	return findOne[domain.Order](ctx, r.c, bson.M{"_id": id})
}
func (r *orderRepo) ByIdempotencyKey(ctx context.Context, key string) (*domain.Order, error) {
	if key == "" {
		return nil, ports.ErrNotFound
	}
	return findOne[domain.Order](ctx, r.c, bson.M{"idempotency_key": key})
}

func (r *orderRepo) CompareAndSetStatus(ctx context.Context, id string, from []domain.OrderStatus, to domain.OrderStatus) (*domain.Order, error) {
	fromS := bson.A{}
	for _, f := range from {
		fromS = append(fromS, string(f))
	}
	now := time.Now().UTC()
	set := bson.M{"status": string(to), "updated_at": now}
	if to == domain.OrderCollected || to == domain.OrderDelivered {
		set["collected_at"] = now
	}
	var o domain.Order
	err := r.c.FindOneAndUpdate(ctx, bson.M{"_id": id, "status": bson.M{"$in": fromS}}, bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&o)
	if errors.Is(err, mongo.ErrNoDocuments) {
		n, cerr := r.c.CountDocuments(ctx, bson.M{"_id": id}, options.Count().SetLimit(1))
		if cerr != nil {
			return nil, cerr
		}
		if n == 0 {
			return nil, ports.ErrNotFound
		}
		return nil, ports.ErrConflict
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *orderRepo) List(ctx context.Context, f ports.OrderFilter) ([]domain.Order, error) {
	q := bson.M{}
	if f.CampaignID != "" {
		q["campaign_id"] = f.CampaignID
	}
	if f.MahalID != "" {
		q["mahal_id"] = f.MahalID
	}
	if f.Volunteer != "" {
		q["volunteer_id"] = f.Volunteer
	}
	if len(f.Status) > 0 {
		a := bson.A{}
		for _, s := range f.Status {
			a = append(a, string(s))
		}
		q["status"] = bson.M{"$in": a}
	}
	opt := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}})
	if f.Limit > 0 {
		opt.SetLimit(int64(f.Limit))
	}
	return findMany[domain.Order](ctx, r.c, q, opt)
}

func (r *orderRepo) CountsByStatus(ctx context.Context, campaignID string) (map[domain.OrderStatus]int, error) {
	cur, err := r.c.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"campaign_id": campaignID}},
		bson.M{"$group": bson.M{"_id": "$status", "n": bson.M{"$sum": 1}}},
	})
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID string `bson:"_id"`
		N  int    `bson:"n"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	m := map[domain.OrderStatus]int{}
	for _, x := range rows {
		m[domain.OrderStatus(x.ID)] = x.N
	}
	return m, nil
}

// MarkPaidOut only touches orders with no payout yet; if fewer matched than requested
// it returns ErrConflict (inside a transaction this rolls the whole payout back).
func (r *orderRepo) MarkPaidOut(ctx context.Context, ids []string, payoutID string) error {
	if len(ids) == 0 {
		return nil
	}
	res, err := r.c.UpdateMany(ctx, bson.M{"_id": bson.M{"$in": ids}, "$or": bson.A{
		bson.M{"payout_id": bson.M{"$exists": false}}, bson.M{"payout_id": ""},
	}}, bson.M{"$set": bson.M{"payout_id": payoutID}})
	if err != nil {
		return err
	}
	if res.ModifiedCount != int64(len(ids)) {
		return ports.ErrConflict
	}
	return nil
}

func (r *orderRepo) SetReceiptNo(ctx context.Context, id, no string) error {
	res, err := r.c.UpdateOne(ctx, bson.M{"_id": id, "$or": bson.A{
		bson.M{"receipt_no": bson.M{"$exists": false}}, bson.M{"receipt_no": ""},
	}}, bson.M{"$set": bson.M{"receipt_no": no}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		n, _ := r.c.CountDocuments(ctx, bson.M{"_id": id}, options.Count().SetLimit(1))
		if n == 0 {
			return ports.ErrNotFound
		}
		return ports.ErrConflict
	}
	return nil
}

// ---- payments ----

type paymentRepo struct{ c *mongo.Collection }

func (r *paymentRepo) Create(ctx context.Context, p *domain.Payment) error {
	if p.EventsSeen == nil {
		p.EventsSeen = []string{}
	}
	return insert(ctx, r.c, p)
}
func (r *paymentRepo) ByTxnID(ctx context.Context, t string) (*domain.Payment, error) {
	return findOne[domain.Payment](ctx, r.c, bson.M{"txnid": t})
}
func (r *paymentRepo) ByOrderID(ctx context.Context, id string) (*domain.Payment, error) {
	return findOne[domain.Payment](ctx, r.c, bson.M{"order_id": id})
}
func (r *paymentRepo) SetStatus(ctx context.Context, txnid string, st domain.PaymentStatus, ref string) error {
	set := bson.M{"status": string(st), "updated_at": time.Now().UTC()}
	if ref != "" {
		set["payu_ref"] = ref
	}
	res, err := r.c.UpdateOne(ctx, bson.M{"txnid": txnid}, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ports.ErrNotFound
	}
	return nil
}

// MarkEventSeen is atomic: the filter only matches while eventID is absent.
func (r *paymentRepo) MarkEventSeen(ctx context.Context, txnid, eventID string) (bool, error) {
	res, err := r.c.UpdateOne(ctx, bson.M{"txnid": txnid, "events_seen": bson.M{"$ne": eventID}},
		bson.M{"$push": bson.M{"events_seen": eventID}})
	if err != nil {
		return false, err
	}
	if res.ModifiedCount == 1 {
		return true, nil
	}
	n, err := r.c.CountDocuments(ctx, bson.M{"txnid": txnid}, options.Count().SetLimit(1))
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, ports.ErrNotFound
	}
	return false, nil
}

// ForgetEvent implements ports.EventForgetter (retry after a transient processing failure).
// SetDetails records how the payment was made (ports.PaymentDetailsRecorder).
func (r *paymentRepo) SetDetails(ctx context.Context, txnid string, d domain.PaymentDetails) error {
	res, err := r.c.UpdateOne(ctx, bson.M{"txnid": txnid}, bson.M{"$set": bson.M{"detail": d}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *paymentRepo) ForgetEvent(ctx context.Context, txnid, eventID string) error {
	_, err := r.c.UpdateOne(ctx, bson.M{"txnid": txnid}, bson.M{"$pull": bson.M{"events_seen": eventID}})
	return err
}

func (r *paymentRepo) ListStaleInitiated(ctx context.Context, before time.Time) ([]domain.Payment, error) {
	return findMany[domain.Payment](ctx, r.c, bson.M{"status": string(domain.PaymentInitiated), "created_at": bson.M{"$lt": before}},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}).SetLimit(500))
}

// ---- ledger ----

type ledgerRepo struct{ c, orders *mongo.Collection }

func (r *ledgerRepo) Append(ctx context.Context, entries ...domain.LedgerEntry) error {
	if len(entries) == 0 {
		return nil
	}
	docs := make([]any, len(entries))
	for i := range entries {
		docs[i] = entries[i]
	}
	_, err := r.c.InsertMany(ctx, docs)
	return mapErr(err)
}

// TotalsByCampaign returns SIGNED sums per ledger type; PacksSold comes from orders.
func (r *ledgerRepo) TotalsByCampaign(ctx context.Context, campaignID string) (ports.LedgerTotals, error) {
	var t ports.LedgerTotals
	cur, err := r.c.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"campaign_id": campaignID}},
		bson.M{"$group": bson.M{"_id": "$type", "sum": bson.M{"$sum": "$amount_paise"}}},
	})
	if err != nil {
		return t, err
	}
	var rows []struct {
		ID  string `bson:"_id"`
		Sum int64  `bson:"sum"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return t, err
	}
	for _, x := range rows {
		switch domain.LedgerType(x.ID) {
		case domain.LedgerSale:
			t.SalePaise = x.Sum
		case domain.LedgerGatewayFee:
			t.GatewayFeePaise = x.Sum
		case domain.LedgerRefund:
			t.RefundPaise = x.Sum
		}
	}
	cur, err = r.orders.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"campaign_id": campaignID, "status": bson.M{"$in": soldStatuses()}}},
		bson.M{"$group": bson.M{"_id": nil, "qty": bson.M{"$sum": "$qty"}}},
	})
	if err != nil {
		return t, err
	}
	var q []struct {
		Qty int `bson:"qty"`
	}
	if err := cur.All(ctx, &q); err != nil {
		return t, err
	}
	if len(q) > 0 {
		t.PacksSold = q[0].Qty
	}
	return t, nil
}

func (r *ledgerRepo) SalesTotalBetween(ctx context.Context, from, to time.Time) (domain.Paise, error) {
	cur, err := r.c.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"type": string(domain.LedgerSale), "created_at": bson.M{"$gte": from, "$lt": to}}},
		bson.M{"$group": bson.M{"_id": nil, "sum": bson.M{"$sum": "$amount_paise"}}},
	})
	if err != nil {
		return 0, err
	}
	var rows []struct {
		Sum int64 `bson:"sum"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].Sum, nil
}

func (r *ledgerRepo) ListByMahal(ctx context.Context, mahalID, campaignID string) ([]domain.LedgerEntry, error) {
	q := bson.M{"mahal_id": mahalID}
	if campaignID != "" {
		q["campaign_id"] = campaignID
	}
	return findMany[domain.LedgerEntry](ctx, r.c, q, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "_id", Value: 1}}))
}

// ---- volunteers ----

type volunteerRepo struct{ c, orders *mongo.Collection }

func (r *volunteerRepo) Create(ctx context.Context, v *domain.Volunteer) error {
	return insert(ctx, r.c, v)
}
func (r *volunteerRepo) ByID(ctx context.Context, id string) (*domain.Volunteer, error) {
	return findOne[domain.Volunteer](ctx, r.c, bson.M{"_id": id})
}
func (r *volunteerRepo) ByRef(ctx context.Context, ref string) (*domain.Volunteer, error) {
	return findOne[domain.Volunteer](ctx, r.c, bson.M{"ref_code": ref})
}
func (r *volunteerRepo) ByFirebaseUID(ctx context.Context, uid string) (*domain.Volunteer, error) {
	if uid == "" {
		return nil, ports.ErrNotFound
	}
	return findOne[domain.Volunteer](ctx, r.c, bson.M{"firebase_uid": uid})
}
func (r *volunteerRepo) ByPhone(ctx context.Context, phone string) (*domain.Volunteer, error) {
	key := ports.Last10Digits(phone)
	if key == "" {
		return nil, ports.ErrNotFound
	}
	vols, err := findMany[domain.Volunteer](ctx, r.c, bson.M{"phone": bson.M{"$regex": key + `$`}}, nil)
	if err != nil {
		return nil, err
	}
	for i := range vols {
		if ports.Last10Digits(vols[i].Phone) == key {
			return &vols[i], nil
		}
	}
	return nil, ports.ErrNotFound
}
func (r *volunteerRepo) UpdateStatus(ctx context.Context, id, status string) error {
	res, err := r.c.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"status": status}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ports.ErrNotFound
	}
	return nil
}
func (r *volunteerRepo) ListByCampaign(ctx context.Context, cid string) ([]domain.Volunteer, error) {
	return findMany[domain.Volunteer](ctx, r.c, bson.M{"campaign_id": cid}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
}

// Leaderboard ranks by packs in sold-status orders. limit<=0 means all.
func (r *volunteerRepo) Leaderboard(ctx context.Context, campaignID string, limit int) ([]ports.LeaderRow, error) {
	pipe := bson.A{
		bson.M{"$match": bson.M{"campaign_id": campaignID, "volunteer_id": bson.M{"$exists": true, "$ne": ""}, "status": bson.M{"$in": soldStatuses()}}},
		bson.M{"$group": bson.M{"_id": "$volunteer_id", "packs": bson.M{"$sum": "$qty"}}},
		bson.M{"$sort": bson.D{{Key: "packs", Value: -1}, {Key: "_id", Value: 1}}},
	}
	if limit > 0 {
		pipe = append(pipe, bson.M{"$limit": limit})
	}
	cur, err := r.orders.Aggregate(ctx, pipe)
	if err != nil {
		return nil, err
	}
	var agg []struct {
		ID    string `bson:"_id"`
		Packs int    `bson:"packs"`
	}
	if err := cur.All(ctx, &agg); err != nil {
		return nil, err
	}
	vols, err := r.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, v := range vols {
		names[v.ID] = v.Name
	}
	rows := make([]ports.LeaderRow, len(agg))
	for i, a := range agg {
		rows[i] = ports.LeaderRow{Rank: i + 1, Name: names[a.ID], Packs: a.Packs, VolunteerID: a.ID}
	}
	return rows, nil
}

// ---- cash ----

type cashRepo struct{ c *mongo.Collection }

func (r *cashRepo) Create(ctx context.Context, e *domain.CashEntry) error { return insert(ctx, r.c, e) }
func (r *cashRepo) ByID(ctx context.Context, id string) (*domain.CashEntry, error) {
	return findOne[domain.CashEntry](ctx, r.c, bson.M{"_id": id})
}
func (r *cashRepo) ByOrderID(ctx context.Context, id string) (*domain.CashEntry, error) {
	return findOne[domain.CashEntry](ctx, r.c, bson.M{"order_id": id})
}

// Verify is atomic: ErrConflict if already verified.
func (r *cashRepo) Verify(ctx context.Context, id, by string, at time.Time) error {
	res, err := r.c.UpdateOne(ctx, bson.M{"_id": id, "verified_at": bson.M{"$exists": false}},
		bson.M{"$set": bson.M{"verified_by": by, "verified_at": at}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		n, _ := r.c.CountDocuments(ctx, bson.M{"_id": id}, options.Count().SetLimit(1))
		if n == 0 {
			return ports.ErrNotFound
		}
		return ports.ErrConflict
	}
	return nil
}

// ---- payouts / audit / sequences ----

type payoutRepo struct{ c *mongo.Collection }

func (r *payoutRepo) Create(ctx context.Context, p *domain.SupplierPayout) error {
	return insert(ctx, r.c, p)
}
func (r *payoutRepo) ListByMahal(ctx context.Context, mahalID string) ([]domain.SupplierPayout, error) {
	return findMany[domain.SupplierPayout](ctx, r.c, bson.M{"mahal_id": mahalID}, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
}
func (r *payoutRepo) ByID(ctx context.Context, id string) (*domain.SupplierPayout, error) {
	return findOne[domain.SupplierPayout](ctx, r.c, bson.M{"_id": id})
}

type auditRepo struct{ c *mongo.Collection }

func (r *auditRepo) Append(ctx context.Context, a *domain.AuditLog) error { return insert(ctx, r.c, a) }
func (r *auditRepo) List(ctx context.Context, limit int) ([]domain.AuditLog, error) {
	opt := options.Find().SetSort(bson.D{{Key: "at", Value: -1}})
	if limit > 0 {
		opt.SetLimit(int64(limit))
	}
	return findMany[domain.AuditLog](ctx, r.c, bson.M{}, opt)
}

type sequenceRepo struct{ c *mongo.Collection }

func (r *sequenceRepo) Next(ctx context.Context, name string) (int64, error) {
	var out struct {
		Seq int64 `bson:"seq"`
	}
	err := r.c.FindOneAndUpdate(ctx, bson.M{"_id": name}, bson.M{"$inc": bson.M{"seq": int64(1)}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&out)
	if err != nil {
		return 0, err
	}
	return out.Seq, nil
}

// ---- leaderboard aggregates (ports.BoardAgg) ----

var _ ports.BoardAgg = (*orderRepo)(nil)

func boardMatch(campaignID string, since time.Time, extra bson.M) bson.M {
	m := bson.M{"campaign_id": campaignID, "status": bson.M{"$in": soldStatuses()}}
	if !since.IsZero() {
		m["created_at"] = bson.M{"$gte": since}
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// BuyerTotals groups sold orders by (buyer.phone, buyer.show_name). The $match prefix
// (campaign_id, status) is served by the existing orders{campaign_id,status} index; the group
// stage runs on the matched set only. Name is the lexicographic max (stable, no sort stage).
func (r *orderRepo) BuyerTotals(ctx context.Context, campaignID string, since time.Time) ([]ports.BuyerTotal, error) {
	pipe := bson.A{
		bson.M{"$match": boardMatch(campaignID, since, nil)},
		bson.M{"$group": bson.M{
			"_id":   bson.M{"phone": "$buyer.phone", "show": bson.M{"$eq": bson.A{"$buyer.show_name", true}}},
			"name":  bson.M{"$max": "$buyer.name"},
			"packs": bson.M{"$sum": "$qty"},
		}},
	}
	cur, err := r.c.Aggregate(ctx, pipe)
	if err != nil {
		return nil, err
	}
	var agg []struct {
		ID struct {
			Phone string `bson:"phone"`
			Show  bool   `bson:"show"`
		} `bson:"_id"`
		Name  string `bson:"name"`
		Packs int    `bson:"packs"`
	}
	if err := cur.All(ctx, &agg); err != nil {
		return nil, err
	}
	out := make([]ports.BuyerTotal, len(agg))
	for i, a := range agg {
		out[i] = ports.BuyerTotal{Phone: a.ID.Phone, Name: a.Name, ShowName: a.ID.Show, Packs: a.Packs}
	}
	return out, nil
}

func (r *orderRepo) VolunteerPacks(ctx context.Context, campaignID string, since time.Time) (map[string]int, error) {
	pipe := bson.A{
		bson.M{"$match": boardMatch(campaignID, since, bson.M{"volunteer_id": bson.M{"$exists": true, "$ne": ""}})},
		bson.M{"$group": bson.M{"_id": "$volunteer_id", "packs": bson.M{"$sum": "$qty"}}},
	}
	cur, err := r.c.Aggregate(ctx, pipe)
	if err != nil {
		return nil, err
	}
	var agg []struct {
		ID    string `bson:"_id"`
		Packs int    `bson:"packs"`
	}
	if err := cur.All(ctx, &agg); err != nil {
		return nil, err
	}
	out := make(map[string]int, len(agg))
	for _, a := range agg {
		out[a.ID] = a.Packs
	}
	return out, nil
}
