package storetest

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

func TestCompareAndSetStatusAtomic(t *testing.T) {
	st := New()
	ctx := context.Background()
	_ = st.Orders.Create(ctx, &domain.Order{ID: "o", Status: domain.OrderPaymentInitiated})
	var wins, conflicts int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.Orders.CompareAndSetStatus(ctx, "o", []domain.OrderStatus{domain.OrderPaymentInitiated}, domain.OrderPaid)
			if err == nil {
				atomic.AddInt32(&wins, 1)
			} else if errors.Is(err, ports.ErrConflict) {
				atomic.AddInt32(&conflicts, 1)
			}
		}()
	}
	wg.Wait()
	if wins != 1 || conflicts != 49 {
		t.Fatalf("wins=%d conflicts=%d", wins, conflicts)
	}
}

func TestReserveStockNeverOversells(t *testing.T) {
	st := New()
	ctx := context.Background()
	_ = st.Products.Create(ctx, &domain.Product{ID: "p", StockLimit: 7})
	var ok int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if st.Products.ReserveStock(ctx, "p", 1) == nil {
				atomic.AddInt32(&ok, 1)
			}
		}()
	}
	wg.Wait()
	if ok != 7 {
		t.Fatalf("reserved %d, want 7", ok)
	}
	if err := st.Products.ReserveStock(ctx, "nope", 1); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestMarkEventSeenOnce(t *testing.T) {
	st := New()
	ctx := context.Background()
	_ = st.Payments.Create(ctx, &domain.Payment{ID: "1", TxnID: "RC-X", OrderID: "o"})
	var first int32
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if f, _ := st.Payments.MarkEventSeen(ctx, "RC-X", "e1"); f {
				atomic.AddInt32(&first, 1)
			}
		}()
	}
	wg.Wait()
	if first != 1 {
		t.Fatalf("first=%d", first)
	}
	if _, err := st.Payments.MarkEventSeen(ctx, "none", "e"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestIdempotencyKeyUniqueAndLookup(t *testing.T) {
	st := New()
	ctx := context.Background()
	_ = st.Orders.Create(ctx, &domain.Order{ID: "a", IdempotencyKey: "k"})
	if err := st.Orders.Create(ctx, &domain.Order{ID: "b", IdempotencyKey: "k"}); !errors.Is(err, ports.ErrDuplicate) {
		t.Fatalf("got %v", err)
	}
	// empty keys never collide
	if err := st.Orders.Create(ctx, &domain.Order{ID: "c"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Orders.Create(ctx, &domain.Order{ID: "d"}); err != nil {
		t.Fatal(err)
	}
	o, err := st.Orders.ByIdempotencyKey(ctx, "k")
	if err != nil || o.ID != "a" {
		t.Fatalf("%v %v", o, err)
	}
}

func TestLeaderboardAndStale(t *testing.T) {
	st := New()
	ctx := context.Background()
	_ = st.Volunteers.Create(ctx, &domain.Volunteer{ID: "v1", Name: "A", RefCode: "r1", CampaignID: "c"})
	_ = st.Volunteers.Create(ctx, &domain.Volunteer{ID: "v2", Name: "B", RefCode: "r2", CampaignID: "c"})
	if err := st.Volunteers.Create(ctx, &domain.Volunteer{ID: "v3", RefCode: "r2"}); !errors.Is(err, ports.ErrDuplicate) {
		t.Fatal(err)
	}
	_ = st.Orders.Create(ctx, &domain.Order{ID: "1", CampaignID: "c", VolunteerID: "v1", Qty: 2, Status: domain.OrderPaid})
	_ = st.Orders.Create(ctx, &domain.Order{ID: "2", CampaignID: "c", VolunteerID: "v2", Qty: 5, Status: domain.OrderCollected})
	_ = st.Orders.Create(ctx, &domain.Order{ID: "3", CampaignID: "c", VolunteerID: "v1", Qty: 9, Status: domain.OrderRefunded})
	rows, _ := st.Volunteers.Leaderboard(ctx, "c", 10)
	if len(rows) != 2 || rows[0].VolunteerID != "v2" || rows[0].Rank != 1 || rows[1].Packs != 2 {
		t.Fatalf("%+v", rows)
	}
	_ = st.Payments.Create(ctx, &domain.Payment{ID: "p", TxnID: "RC-1", Status: domain.PaymentInitiated, CreatedAt: time.Unix(100, 0)})
	got, _ := st.Payments.ListStaleInitiated(ctx, time.Unix(200, 0))
	if len(got) != 1 {
		t.Fatal(got)
	}
	got, _ = st.Payments.ListStaleInitiated(ctx, time.Unix(50, 0))
	if len(got) != 0 {
		t.Fatal(got)
	}
}

func TestMarkPaidOutAllOrNothing(t *testing.T) {
	st := New()
	ctx := context.Background()
	_ = st.Orders.Create(ctx, &domain.Order{ID: "a"})
	_ = st.Orders.Create(ctx, &domain.Order{ID: "b", PayoutID: "old"})
	if err := st.Orders.MarkPaidOut(ctx, []string{"a", "b"}, "p"); !errors.Is(err, ports.ErrConflict) {
		t.Fatal(err)
	}
	a, _ := st.Orders.ByID(ctx, "a")
	if a.PayoutID != "" {
		t.Fatal("partial write")
	}
}

func TestResolveAdminByPhone(t *testing.T) {
	d := New().Mahals.(*Directory)
	d.AddAdminPhone("+91 98765-43210", "m2", "B", "")
	d.AddAdminPhone("9876543210", "m1", "A", "MAHAL_ADMIN")
	d.AddAdminPhone("9876543210", "m0", "Root", "SUPER_ADMIN")
	d.AddAdmin("uid1", "m9", "U")
	ctx := context.Background()
	for _, in := range []string{"9876543210", "+919876543210", "098765 43210"} {
		a, err := d.ResolveAdminByPhone(ctx, in)
		if err != nil || a.MahalID != "m1" {
			t.Fatalf("%q: %v %v", in, a, err)
		}
	}
	if _, err := d.ResolveAdminByPhone(ctx, "1234"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := d.ResolveAdminByPhone(ctx, "9000000000"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatal(err)
	}
	if a, err := d.ResolveAdmin(ctx, "uid1"); err != nil || a.MahalID != "m9" {
		t.Fatal(a, err)
	}
	var _ ports.AdminByPhone = d
}

func TestBoardContractFake(t *testing.T) { BoardContract(t, New()) }
