package mongo

import (
	"context"
	"os"
	"regexp"
	"testing"
	"time"

	mgo "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
	"ramadanchallenge/internal/store/storetest"
)

// Integration test: runs only when RC_TEST_MONGO_URI is set. Uses a throwaway database.
func TestIntegrationStore(t *testing.T) {
	uri := os.Getenv("RC_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("RC_TEST_MONGO_URI not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mgo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(ctx)
	db := client.Database("rc_test_" + time.Now().Format("150405"))
	defer db.Drop(ctx)
	if err := EnsureIndexes(ctx, db); err != nil {
		t.Fatal(err)
	}
	st := NewStore(client, db, nil)
	if err := st.Products.Create(ctx, &domain.Product{ID: "p1", CampaignID: "c1", StockLimit: 2, Active: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.Products.ReserveStock(ctx, "p1", 2); err != nil {
		t.Fatal(err)
	}
	if err := st.Products.ReserveStock(ctx, "p1", 1); err != ports.ErrOutOfStock {
		t.Fatalf("want out of stock, got %v", err)
	}
	o := &domain.Order{ID: "o1", CampaignID: "c1", Status: domain.OrderCreated, IdempotencyKey: "k1"}
	if err := st.Orders.Create(ctx, o); err != nil {
		t.Fatal(err)
	}
	if err := st.Orders.Create(ctx, &domain.Order{ID: "o2", IdempotencyKey: "k1"}); err != ports.ErrDuplicate {
		t.Fatalf("want duplicate, got %v", err)
	}
	if _, err := st.Orders.CompareAndSetStatus(ctx, "o1", []domain.OrderStatus{domain.OrderCreated}, domain.OrderPaid); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Orders.CompareAndSetStatus(ctx, "o1", []domain.OrderStatus{domain.OrderCreated}, domain.OrderPaid); err != ports.ErrConflict {
		t.Fatalf("want conflict, got %v", err)
	}
	storetest.BoardContract(t, st)
	n1, _ := st.Sequences.Next(ctx, "receipt")
	n2, _ := st.Sequences.Next(ctx, "receipt")
	if n2 != n1+1 {
		t.Fatalf("sequence %d %d", n1, n2)
	}
}

func TestPhoneRegex(t *testing.T) {
	re := regexp.MustCompile(phoneRegex("9876543210"))
	for _, ok := range []string{"9876543210", "+91 98765-43210", "919876543210", "09876543210"} {
		if !re.MatchString(ok) {
			t.Errorf("should match %q", ok)
		}
	}
	for _, bad := range []string{"98765432100", "1234567890", "+1 9876543210 5"} {
		if re.MatchString(bad) {
			t.Errorf("should not match %q", bad)
		}
	}
	var _ ports.AdminByPhone = (*MahalDirectory)(nil)
}
