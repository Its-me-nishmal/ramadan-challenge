// Package storetest is a thread-safe in-memory implementation of ports.Store for tests.
package storetest

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

type db struct {
	mu         sync.Mutex
	seq        int64
	campaigns  map[string]*domain.Campaign
	products   map[string]*domain.Product
	orders     map[string]*domain.Order
	orderSeq   map[string]int64
	payments   map[string]*domain.Payment // by txnid
	ledger     []domain.LedgerEntry
	volunteers map[string]*domain.Volunteer
	cash       map[string]*domain.CashEntry
	payouts    map[string]*domain.SupplierPayout
	audit      []domain.AuditLog
	sequences  map[string]int64
}

// New returns a fresh in-memory store. st.Mahals is a *Directory (seedable).
func New() *ports.Store {
	d := &db{
		campaigns: map[string]*domain.Campaign{}, products: map[string]*domain.Product{},
		orders: map[string]*domain.Order{}, orderSeq: map[string]int64{}, payments: map[string]*domain.Payment{},
		volunteers: map[string]*domain.Volunteer{}, cash: map[string]*domain.CashEntry{},
		payouts: map[string]*domain.SupplierPayout{}, sequences: map[string]int64{},
	}
	return &ports.Store{
		Campaigns: (*campaignRepo)(d), Products: (*productRepo)(d), Orders: (*orderRepo)(d),
		Payments: (*paymentRepo)(d), Ledger: (*ledgerRepo)(d), Volunteers: (*volunteerRepo)(d),
		Cash: (*cashRepo)(d), Payouts: (*payoutRepo)(d), Audit: (*auditRepo)(d), Sequences: (*sequenceRepo)(d),
		Mahals: NewDirectory(),
		RunTx:  func(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) },
	}
}

// ---- Directory ----

// Directory is a seedable fake ports.MahalDirectory.
type Directory struct {
	mu     sync.Mutex
	seq    int64
	mahals map[string]domain.MahalRef
	admins map[string]domain.AdminRef
	phones []phoneAdmin
}

type phoneAdmin struct {
	phone, role string
	ref         domain.AdminRef
}

func NewDirectory() *Directory {
	return &Directory{mahals: map[string]domain.MahalRef{}, admins: map[string]domain.AdminRef{}}
}

func (d *Directory) AddMahal(id, name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mahals[id] = domain.MahalRef{ID: id, Name: name, Approved: true}
}

func (d *Directory) ListMahals(_ context.Context) ([]domain.MahalRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]domain.MahalRef, 0, len(d.mahals))
	for _, m := range d.mahals {
		if m.AdminPhone == "" {
			for _, p := range d.phones {
				if p.ref.MahalID == m.ID && p.role != "SUPER_ADMIN" {
					m.AdminPhone = ports.Last10Digits(p.phone)
					if m.AdminName == "" {
						m.AdminName = p.ref.Name
					}
					break
				}
			}
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (d *Directory) CreateMahal(_ context.Context, in ports.CreateMahalInput) (*domain.MahalRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seq++
	id := fmt.Sprintf("mahal-%d", d.seq)
	for _, exists := d.mahals[id]; exists; _, exists = d.mahals[id] {
		d.seq++
		id = fmt.Sprintf("mahal-%d", d.seq)
	}
	phone := ports.Last10Digits(in.AdminPhone)
	m := domain.MahalRef{
		ID:         id,
		Name:       in.Name,
		City:       in.City,
		State:      in.State,
		AdminPhone: phone,
		AdminName:  in.AdminName,
		Approved:   true,
	}
	d.mahals[id] = m
	if phone != "" {
		d.phones = append(d.phones, phoneAdmin{phone: phone, ref: domain.AdminRef{MahalID: id, Name: in.AdminName}})
	}
	return &m, nil
}

func (d *Directory) UpdateMahal(_ context.Context, id string, in ports.UpdateMahalInput) (*domain.MahalRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	m, ok := d.mahals[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	if in.Name != nil {
		m.Name = *in.Name
	}
	if in.City != nil {
		m.City = *in.City
	}
	if in.State != nil {
		m.State = *in.State
	}
	if in.AdminPhone != nil {
		phone := ports.Last10Digits(*in.AdminPhone)
		m.AdminPhone = phone
		kept := d.phones[:0]
		for _, p := range d.phones {
			if p.ref.MahalID != id || p.role == "SUPER_ADMIN" {
				kept = append(kept, p)
			}
		}
		d.phones = kept
		if phone != "" {
			name := m.AdminName
			if in.AdminName != nil {
				name = *in.AdminName
			}
			d.phones = append(d.phones, phoneAdmin{phone: phone, ref: domain.AdminRef{MahalID: id, Name: name}})
		}
	}
	if in.AdminName != nil {
		m.AdminName = *in.AdminName
		for i := range d.phones {
			if d.phones[i].ref.MahalID == id && d.phones[i].role != "SUPER_ADMIN" {
				d.phones[i].ref.Name = *in.AdminName
			}
		}
	}
	if in.Approved != nil {
		m.Approved = *in.Approved
	}
	d.mahals[id] = m
	return &m, nil
}

func (d *Directory) AddAdmin(firebaseUID, mahalID, name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.admins[firebaseUID] = domain.AdminRef{FirebaseUID: firebaseUID, MahalID: mahalID, Name: name}
}

// AddAdminPhone seeds a phone-keyed admin (role "" = MAHAL_ADMIN, "SUPER_ADMIN" is ignored on lookup).
func (d *Directory) AddAdminPhone(phone, mahalID, name, role string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.phones = append(d.phones, phoneAdmin{phone: phone, role: role, ref: domain.AdminRef{MahalID: mahalID, Name: name}})
}

func (d *Directory) ResolveAdminByPhone(_ context.Context, phone string) (*domain.AdminRef, error) {
	key := ports.Last10Digits(phone)
	if key == "" {
		return nil, ports.ErrNotFound
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var best *domain.AdminRef
	for _, a := range d.phones {
		if a.role == "SUPER_ADMIN" || ports.Last10Digits(a.phone) != key {
			continue
		}
		if best == nil || a.ref.MahalID < best.MahalID {
			r := a.ref
			best = &r
		}
	}
	if best == nil {
		return nil, ports.ErrNotFound
	}
	return best, nil
}

func (d *Directory) Mahal(_ context.Context, id string) (*domain.MahalRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	m, ok := d.mahals[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return &m, nil
}

func (d *Directory) ResolveAdmin(_ context.Context, uid string) (*domain.AdminRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	a, ok := d.admins[uid]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return &a, nil
}

// ---- campaigns ----

type campaignRepo db

func (r *campaignRepo) BySlug(_ context.Context, slug string) (*domain.Campaign, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.campaigns {
		if c.Slug == slug {
			cp := *c
			return &cp, nil
		}
	}
	return nil, ports.ErrNotFound
}

func (r *campaignRepo) ByID(_ context.Context, id string) (*domain.Campaign, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.campaigns[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (r *campaignRepo) Create(_ context.Context, c *domain.Campaign) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.campaigns[c.ID]; ok {
		return ports.ErrDuplicate
	}
	for _, x := range r.campaigns {
		if x.Slug == c.Slug {
			return ports.ErrDuplicate
		}
	}
	cp := *c
	r.campaigns[c.ID] = &cp
	return nil
}

func (r *campaignRepo) Update(_ context.Context, c *domain.Campaign) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.campaigns[c.ID]; !ok {
		return ports.ErrNotFound
	}
	for _, x := range r.campaigns {
		if x.Slug == c.Slug && x.ID != c.ID {
			return ports.ErrDuplicate
		}
	}
	cp := *c
	r.campaigns[c.ID] = &cp
	return nil
}

func (r *campaignRepo) list(match func(*domain.Campaign) bool) []domain.Campaign {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []domain.Campaign{}
	for _, c := range r.campaigns {
		if match(c) {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt) || (out[i].CreatedAt.Equal(out[j].CreatedAt) && out[i].ID < out[j].ID)
	})
	return out
}

func (r *campaignRepo) ListByMahal(_ context.Context, mahalID string) ([]domain.Campaign, error) {
	return r.list(func(c *domain.Campaign) bool { return c.MahalID == mahalID }), nil
}

func (r *campaignRepo) ListAll(_ context.Context) ([]domain.Campaign, error) {
	return r.list(func(*domain.Campaign) bool { return true }), nil
}

// ---- products ----

type productRepo db

func (r *productRepo) ByID(_ context.Context, id string) (*domain.Product, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.products[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (r *productRepo) ListByCampaign(_ context.Context, campaignID string) ([]domain.Product, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []domain.Product{}
	for _, p := range r.products {
		if p.CampaignID == campaignID {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *productRepo) Create(_ context.Context, p *domain.Product) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.products[p.ID]; ok {
		return ports.ErrDuplicate
	}
	cp := *p
	r.products[p.ID] = &cp
	return nil
}

// Update replaces editable fields; stock counters are never overwritten.
func (r *productRepo) Update(_ context.Context, p *domain.Product) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.products[p.ID]
	if !ok {
		return ports.ErrNotFound
	}
	cp := *p
	cp.StockReserved, cp.StockSold = cur.StockReserved, cur.StockSold
	r.products[p.ID] = &cp
	return nil
}

func (r *productRepo) ReserveStock(_ context.Context, id string, qty int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.products[id]
	if !ok {
		return ports.ErrNotFound
	}
	if qty <= 0 || p.StockReserved+p.StockSold+qty > p.StockLimit {
		return ports.ErrOutOfStock
	}
	p.StockReserved += qty
	return nil
}

func (r *productRepo) ReleaseStock(_ context.Context, id string, qty int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.products[id]
	if !ok {
		return ports.ErrNotFound
	}
	if qty <= 0 || p.StockReserved < qty {
		return ports.ErrConflict
	}
	p.StockReserved -= qty
	return nil
}

func (r *productRepo) ConfirmSold(_ context.Context, id string, qty int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.products[id]
	if !ok {
		return ports.ErrNotFound
	}
	if qty <= 0 || p.StockReserved < qty {
		return ports.ErrConflict
	}
	p.StockReserved -= qty
	p.StockSold += qty
	return nil
}

func (r *productRepo) UnsellStock(_ context.Context, id string, qty int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.products[id]
	if !ok {
		return ports.ErrNotFound
	}
	if qty <= 0 || p.StockSold < qty {
		return ports.ErrConflict
	}
	p.StockSold -= qty
	return nil
}

// ---- orders ----

type orderRepo db

func (r *orderRepo) Create(_ context.Context, o *domain.Order) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.orders[o.ID]; ok {
		return ports.ErrDuplicate
	}
	if o.IdempotencyKey != "" {
		for _, x := range r.orders {
			if x.IdempotencyKey == o.IdempotencyKey {
				return ports.ErrDuplicate
			}
		}
	}
	cp := *o
	r.seq++
	r.orders[o.ID] = &cp
	r.orderSeq[o.ID] = r.seq
	return nil
}

func cloneOrder(o *domain.Order) *domain.Order {
	cp := *o
	if o.CollectedAt != nil {
		t := *o.CollectedAt
		cp.CollectedAt = &t
	}
	return &cp
}

func (r *orderRepo) ByID(_ context.Context, id string) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orders[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return cloneOrder(o), nil
}

func (r *orderRepo) ByIdempotencyKey(_ context.Context, key string) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if key == "" {
		return nil, ports.ErrNotFound
	}
	for _, o := range r.orders {
		if o.IdempotencyKey == key {
			return cloneOrder(o), nil
		}
	}
	return nil, ports.ErrNotFound
}

func (r *orderRepo) CompareAndSetStatus(_ context.Context, id string, from []domain.OrderStatus, to domain.OrderStatus) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orders[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	match := false
	for _, f := range from {
		if f == o.Status {
			match = true
			break
		}
	}
	if !match {
		return nil, ports.ErrConflict
	}
	now := time.Now().UTC()
	o.Status = to
	o.UpdatedAt = now
	if to == domain.OrderCollected || to == domain.OrderDelivered {
		o.CollectedAt = &now
	}
	return cloneOrder(o), nil
}

func (r *orderRepo) List(_ context.Context, f ports.OrderFilter) ([]domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	type row struct {
		o   domain.Order
		seq int64
	}
	var rows []row
	for id, o := range r.orders {
		if f.CampaignID != "" && o.CampaignID != f.CampaignID {
			continue
		}
		if f.MahalID != "" && o.MahalID != f.MahalID {
			continue
		}
		if f.Volunteer != "" && o.VolunteerID != f.Volunteer {
			continue
		}
		if len(f.Status) > 0 {
			ok := false
			for _, s := range f.Status {
				if s == o.Status {
					ok = true
				}
			}
			if !ok {
				continue
			}
		}
		rows = append(rows, row{*cloneOrder(o), r.orderSeq[id]})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].seq > rows[j].seq }) // newest first
	if f.Limit > 0 && len(rows) > f.Limit {
		rows = rows[:f.Limit]
	}
	out := make([]domain.Order, len(rows))
	for i := range rows {
		out[i] = rows[i].o
	}
	return out, nil
}

func (r *orderRepo) CountsByStatus(_ context.Context, campaignID string) (map[domain.OrderStatus]int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := map[domain.OrderStatus]int{}
	for _, o := range r.orders {
		if o.CampaignID == campaignID {
			m[o.Status]++
		}
	}
	return m, nil
}

// MarkPaidOut is all-or-nothing: ErrConflict if any order is already paid out.
func (r *orderRepo) MarkPaidOut(_ context.Context, ids []string, payoutID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		o, ok := r.orders[id]
		if !ok {
			return ports.ErrNotFound
		}
		if o.PayoutID != "" {
			return ports.ErrConflict
		}
	}
	for _, id := range ids {
		r.orders[id].PayoutID = payoutID
	}
	return nil
}

func (r *orderRepo) SetReceiptNo(_ context.Context, id, no string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orders[id]
	if !ok {
		return ports.ErrNotFound
	}
	if o.ReceiptNo != "" {
		return ports.ErrConflict
	}
	o.ReceiptNo = no
	return nil
}

// ---- payments ----

type paymentRepo db

func (r *paymentRepo) Create(_ context.Context, p *domain.Payment) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.payments[p.TxnID]; ok {
		return ports.ErrDuplicate
	}
	cp := *p
	cp.EventsSeen = append([]string(nil), p.EventsSeen...)
	r.payments[p.TxnID] = &cp
	return nil
}

func clonePayment(p *domain.Payment) *domain.Payment {
	cp := *p
	cp.EventsSeen = append([]string(nil), p.EventsSeen...)
	return &cp
}

func (r *paymentRepo) ByTxnID(_ context.Context, txnid string) (*domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.payments[txnid]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return clonePayment(p), nil
}

func (r *paymentRepo) ByOrderID(_ context.Context, orderID string) (*domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.payments {
		if p.OrderID == orderID {
			return clonePayment(p), nil
		}
	}
	return nil, ports.ErrNotFound
}

func (r *paymentRepo) SetStatus(_ context.Context, txnid string, st domain.PaymentStatus, ref string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.payments[txnid]
	if !ok {
		return ports.ErrNotFound
	}
	p.Status = st
	if ref != "" {
		p.PayURef = ref
	}
	p.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *paymentRepo) MarkEventSeen(_ context.Context, txnid, eventID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.payments[txnid]
	if !ok {
		return false, ports.ErrNotFound
	}
	for _, e := range p.EventsSeen {
		if e == eventID {
			return false, nil
		}
	}
	p.EventsSeen = append(p.EventsSeen, eventID)
	return true, nil
}

// SetDetails implements ports.PaymentDetailsRecorder.
func (r *paymentRepo) SetDetails(_ context.Context, txnid string, d domain.PaymentDetails) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.payments[txnid]
	if !ok {
		return ports.ErrNotFound
	}
	p.Detail = &d
	return nil
}

// ForgetEvent implements ports.EventForgetter.
func (r *paymentRepo) ForgetEvent(_ context.Context, txnid, eventID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.payments[txnid]
	if !ok {
		return ports.ErrNotFound
	}
	kept := p.EventsSeen[:0:0]
	for _, e := range p.EventsSeen {
		if e != eventID {
			kept = append(kept, e)
		}
	}
	p.EventsSeen = kept
	return nil
}

func (r *paymentRepo) ListStaleInitiated(_ context.Context, before time.Time) ([]domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []domain.Payment{}
	for _, p := range r.payments {
		if p.Status == domain.PaymentInitiated && p.CreatedAt.Before(before) {
			out = append(out, *clonePayment(p))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// ---- ledger ----

type ledgerRepo db

func (r *ledgerRepo) Append(_ context.Context, entries ...domain.LedgerEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range entries {
		for _, x := range r.ledger {
			if x.ID == e.ID {
				return ports.ErrDuplicate
			}
		}
	}
	r.ledger = append(r.ledger, entries...)
	return nil
}

// TotalsByCampaign returns SIGNED sums (gateway fee and refund are negative).
func (r *ledgerRepo) TotalsByCampaign(_ context.Context, campaignID string) (ports.LedgerTotals, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var t ports.LedgerTotals
	for _, e := range r.ledger {
		if e.CampaignID != campaignID {
			continue
		}
		switch e.Type {
		case domain.LedgerSale:
			t.SalePaise += e.AmountPaise
		case domain.LedgerGatewayFee:
			t.GatewayFeePaise += e.AmountPaise
		case domain.LedgerRefund:
			t.RefundPaise += e.AmountPaise
		}
	}
	for _, o := range r.orders {
		if o.CampaignID == campaignID && ports.IsSold(o.Status) {
			t.PacksSold += o.Qty
		}
	}
	return t, nil
}

func (r *ledgerRepo) SalesTotalBetween(_ context.Context, from, to time.Time) (domain.Paise, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var sum domain.Paise
	for _, e := range r.ledger {
		if e.Type == domain.LedgerSale && !e.CreatedAt.Before(from) && e.CreatedAt.Before(to) {
			sum += e.AmountPaise
		}
	}
	return sum, nil
}

func (r *ledgerRepo) ListByMahal(_ context.Context, mahalID, campaignID string) ([]domain.LedgerEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []domain.LedgerEntry{}
	for _, e := range r.ledger {
		if e.MahalID == mahalID && (campaignID == "" || e.CampaignID == campaignID) {
			out = append(out, e)
		}
	}
	return out, nil
}

// ---- volunteers ----

type volunteerRepo db

func (r *volunteerRepo) Create(_ context.Context, v *domain.Volunteer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.volunteers[v.ID]; ok {
		return ports.ErrDuplicate
	}
	for _, x := range r.volunteers {
		if x.RefCode == v.RefCode {
			return ports.ErrDuplicate
		}
	}
	cp := *v
	r.volunteers[v.ID] = &cp
	return nil
}

func (r *volunteerRepo) find(match func(*domain.Volunteer) bool) (*domain.Volunteer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, v := range r.volunteers {
		if match(v) {
			cp := *v
			return &cp, nil
		}
	}
	return nil, ports.ErrNotFound
}

func (r *volunteerRepo) ByID(_ context.Context, id string) (*domain.Volunteer, error) {
	return r.find(func(v *domain.Volunteer) bool { return v.ID == id })
}

func (r *volunteerRepo) ByRef(_ context.Context, ref string) (*domain.Volunteer, error) {
	return r.find(func(v *domain.Volunteer) bool { return v.RefCode == ref })
}

func (r *volunteerRepo) ByFirebaseUID(_ context.Context, uid string) (*domain.Volunteer, error) {
	return r.find(func(v *domain.Volunteer) bool { return v.FirebaseUID == uid })
}

func (r *volunteerRepo) ByPhone(_ context.Context, phone string) (*domain.Volunteer, error) {
	key := ports.Last10Digits(phone)
	if key == "" {
		return nil, ports.ErrNotFound
	}
	return r.find(func(v *domain.Volunteer) bool { return ports.Last10Digits(v.Phone) == key })
}

func (r *volunteerRepo) UpdateStatus(_ context.Context, id, status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.volunteers[id]
	if !ok {
		return ports.ErrNotFound
	}
	v.Status = status
	return nil
}

func (r *volunteerRepo) ListByCampaign(_ context.Context, campaignID string) ([]domain.Volunteer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []domain.Volunteer{}
	for _, v := range r.volunteers {
		if v.CampaignID == campaignID {
			out = append(out, *v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Leaderboard ranks volunteers by packs in SoldStatuses orders. limit<=0 means all.
func (r *volunteerRepo) Leaderboard(_ context.Context, campaignID string, limit int) ([]ports.LeaderRow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	packs := map[string]int{}
	for _, o := range r.orders {
		if o.CampaignID == campaignID && o.VolunteerID != "" && ports.IsSold(o.Status) {
			packs[o.VolunteerID] += o.Qty
		}
	}
	rows := []ports.LeaderRow{}
	for id, n := range packs {
		name := ""
		if v, ok := r.volunteers[id]; ok {
			name = v.Name
		}
		rows = append(rows, ports.LeaderRow{Name: name, Packs: n, VolunteerID: id})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Packs != rows[j].Packs {
			return rows[i].Packs > rows[j].Packs
		}
		return rows[i].VolunteerID < rows[j].VolunteerID
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows, nil
}

// ---- cash ----

type cashRepo db

func (r *cashRepo) Create(_ context.Context, c *domain.CashEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.cash[c.ID]; ok {
		return ports.ErrDuplicate
	}
	for _, x := range r.cash {
		if x.OrderID == c.OrderID {
			return ports.ErrDuplicate
		}
	}
	cp := *c
	r.cash[c.ID] = &cp
	return nil
}

func (r *cashRepo) ByID(_ context.Context, id string) (*domain.CashEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.cash[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (r *cashRepo) ByOrderID(_ context.Context, orderID string) (*domain.CashEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.cash {
		if c.OrderID == orderID {
			cp := *c
			return &cp, nil
		}
	}
	return nil, ports.ErrNotFound
}

// Verify is atomic: ErrConflict if already verified.
func (r *cashRepo) Verify(_ context.Context, id, by string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.cash[id]
	if !ok {
		return ports.ErrNotFound
	}
	if c.VerifiedAt != nil {
		return ports.ErrConflict
	}
	t := at
	c.VerifiedBy, c.VerifiedAt = by, &t
	return nil
}

// ---- payouts / audit / sequences ----

type payoutRepo db

func (r *payoutRepo) Create(_ context.Context, p *domain.SupplierPayout) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.payouts[p.ID]; ok {
		return ports.ErrDuplicate
	}
	cp := *p
	cp.OrderIDs = append([]string(nil), p.OrderIDs...)
	r.payouts[p.ID] = &cp
	return nil
}

func (r *payoutRepo) ListByMahal(_ context.Context, mahalID string) ([]domain.SupplierPayout, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []domain.SupplierPayout{}
	for _, p := range r.payouts {
		if p.MahalID == mahalID {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *payoutRepo) ByID(_ context.Context, id string) (*domain.SupplierPayout, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.payouts[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	cp := *p
	return &cp, nil
}

type auditRepo db

func (r *auditRepo) Append(_ context.Context, a *domain.AuditLog) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.audit = append(r.audit, *a)
	return nil
}

// List returns newest first.
func (r *auditRepo) List(_ context.Context, limit int) ([]domain.AuditLog, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]domain.AuditLog, 0, len(r.audit))
	for i := len(r.audit) - 1; i >= 0; i-- {
		out = append(out, r.audit[i])
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

type sequenceRepo db

func (r *sequenceRepo) Next(_ context.Context, name string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sequences[name]++
	return r.sequences[name], nil
}

// ---- leaderboard aggregates (ports.BoardAgg) ----

var _ ports.BoardAgg = (*orderRepo)(nil)

func (r *orderRepo) BuyerTotals(_ context.Context, campaignID string, since time.Time) ([]ports.BuyerTotal, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	type key struct {
		phone string
		show  bool
	}
	type acc struct {
		t  ports.BuyerTotal
		at time.Time
	}
	m := map[key]*acc{}
	for _, o := range r.orders {
		if o.CampaignID != campaignID || !ports.IsSold(o.Status) || (!since.IsZero() && o.CreatedAt.Before(since)) {
			continue
		}
		k := key{o.Buyer.Phone, o.Buyer.ShowName}
		a := m[k]
		if a == nil {
			a = &acc{t: ports.BuyerTotal{Phone: o.Buyer.Phone, ShowName: o.Buyer.ShowName, Name: o.Buyer.Name}, at: o.CreatedAt}
			m[k] = a
		} else if o.CreatedAt.After(a.at) || (o.CreatedAt.Equal(a.at) && o.Buyer.Name > a.t.Name) {
			a.t.Name, a.at = o.Buyer.Name, o.CreatedAt
		}
		a.t.Packs += o.Qty
	}
	out := make([]ports.BuyerTotal, 0, len(m))
	for _, a := range m {
		out = append(out, a.t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Phone != out[j].Phone {
			return out[i].Phone < out[j].Phone
		}
		return !out[i].ShowName && out[j].ShowName
	})
	return out, nil
}

func (r *orderRepo) VolunteerPacks(_ context.Context, campaignID string, since time.Time) (map[string]int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]int{}
	for _, o := range r.orders {
		if o.CampaignID == campaignID && o.VolunteerID != "" && ports.IsSold(o.Status) && (since.IsZero() || !o.CreatedAt.Before(since)) {
			out[o.VolunteerID] += o.Qty
		}
	}
	return out, nil
}

// BoardContract is the shared contract test for leaderboard v2 storage (run against the fake and,
// when RC_TEST_MONGO_URI is set, against Mongo). Uses campaign ids "board-c" and "board-other".
func BoardContract(t *testing.T, st *ports.Store) {
	t.Helper()
	ctx := context.Background()
	day := time.Date(2027, 2, 10, 0, 0, 0, 0, time.UTC)
	c := &domain.Campaign{ID: "board-c", MahalID: "m", Slug: "board-c", Status: domain.CampaignLive, CreatedAt: day,
		Board: domain.BoardSettings{Disabled: true, HideVolunteers: true, ShowBuyers: true, HiddenVolunteers: []string{"v1"}}}
	if err := st.Campaigns.Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	got, err := st.Campaigns.ByID(ctx, "board-c")
	if err != nil || got.Board.Enabled() || got.Board.ShowVolunteers() || !got.Board.ShowBuyers || !got.Board.IsHidden("v1") {
		t.Fatalf("board settings roundtrip: %+v %v", got, err)
	}
	got.Board = domain.BoardSettings{}
	if err := st.Campaigns.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	if got, _ = st.Campaigns.ByID(ctx, "board-c"); !got.Board.Enabled() || !got.Board.ShowVolunteers() || got.Board.ShowBuyers {
		t.Fatalf("zero board must mean enabled: %+v", got.Board)
	}
	mk := func(id, camp, vol, phone, name string, show bool, qty int, st2 domain.OrderStatus, at time.Time) domain.Order {
		return domain.Order{ID: id, CampaignID: camp, VolunteerID: vol, Qty: qty, Status: st2, CreatedAt: at,
			Buyer: domain.Buyer{Name: name, Phone: phone, ShowName: show}}
	}
	orders := []domain.Order{
		mk("b1", "board-c", "v1", "111", "Asha Old", true, 2, domain.OrderPaid, day.Add(1*time.Hour)),
		mk("b2", "board-c", "v1", "111", "Asha New", true, 3, domain.OrderCollected, day.Add(30*time.Hour)),
		mk("b3", "board-c", "v2", "111", "Asha New", false, 4, domain.OrderPaid, day.Add(31*time.Hour)),
		mk("b4", "board-c", "", "222", "Bilal", true, 5, domain.OrderCashVerified, day.Add(32*time.Hour)),
		mk("b5", "board-c", "v1", "222", "Bilal", true, 9, domain.OrderRefunded, day.Add(33*time.Hour)), // not sold
		mk("b6", "board-other", "v1", "111", "Other", true, 9, domain.OrderPaid, day.Add(33*time.Hour)),
	}
	for i := range orders {
		if err := st.Orders.Create(ctx, &orders[i]); err != nil {
			t.Fatal(err)
		}
	}
	agg, ok := st.Orders.(ports.BoardAgg)
	if !ok {
		t.Fatal("orders repo must implement ports.BoardAgg")
	}
	type k struct {
		phone string
		show  bool
	}
	toMap := func(rows []ports.BuyerTotal) map[k]ports.BuyerTotal {
		m := map[k]ports.BuyerTotal{}
		for _, r := range rows {
			m[k{r.Phone, r.ShowName}] = r
		}
		return m
	}
	rows, err := agg.BuyerTotals(ctx, "board-c", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	m := toMap(rows)
	if len(rows) != 3 || m[k{"111", true}].Packs != 5 || m[k{"111", true}].Name != "Asha Old" && m[k{"111", true}].Name != "Asha New" ||
		m[k{"111", false}].Packs != 4 || m[k{"222", true}].Packs != 5 || m[k{"222", true}].Name != "Bilal" {
		t.Fatalf("all-time buyer totals: %+v", rows)
	}
	rows, err = agg.BuyerTotals(ctx, "board-c", day.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	m = toMap(rows)
	if len(rows) != 3 || m[k{"111", true}].Packs != 3 || m[k{"111", true}].Name != "Asha New" || m[k{"111", false}].Packs != 4 {
		t.Fatalf("since buyer totals: %+v", rows)
	}
	vp, err := agg.VolunteerPacks(ctx, "board-c", time.Time{})
	if err != nil || len(vp) != 2 || vp["v1"] != 5 || vp["v2"] != 4 {
		t.Fatalf("volunteer packs: %v %v", vp, err)
	}
	vp, err = agg.VolunteerPacks(ctx, "board-c", day.Add(24*time.Hour))
	if err != nil || len(vp) != 2 || vp["v1"] != 3 || vp["v2"] != 4 {
		t.Fatalf("volunteer packs today: %v %v", vp, err)
	}
}
