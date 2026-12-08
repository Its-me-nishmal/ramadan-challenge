package ports

import (
	"context"

	"ramadanchallenge/internal/domain"
)

// Extensions added by Agent A (store/service). Do not rename.

// SoldStatuses are order statuses that count toward "packs sold" and the leaderboard.
var SoldStatuses = []domain.OrderStatus{
	domain.OrderPaid, domain.OrderCashVerified, domain.OrderPacked, domain.OrderReady,
	domain.OrderCollected, domain.OrderDelivered, domain.OrderRefundPending, domain.OrderDisputed,
}

// IsSold reports whether s is in SoldStatuses.
func IsSold(s domain.OrderStatus) bool {
	for _, x := range SoldStatuses {
		if x == s {
			return true
		}
	}
	return false
}

// SoldReleaser is implemented by ProductRepo implementations. UnsellStock moves
// units back from sold to available (used on refund). Services fall back to
// ReleaseStock when the repo does not implement it.
type SoldReleaser interface {
	UnsellStock(ctx context.Context, productID string, qty int) error
}

// ReceiptSetter is implemented by OrderRepo implementations; sets the receipt number once.
type ReceiptSetter interface {
	SetReceiptNo(ctx context.Context, orderID, receiptNo string) error
}

// AdminByPhone is implemented by MahalDirectory implementations. MahalFlow admins
// are keyed by phone, not Firebase UID. Matching uses the last 10 digits; SUPER_ADMIN
// records are ignored; with several mahals the lowest mahal_id wins.
type AdminByPhone interface {
	ResolveAdminByPhone(ctx context.Context, phone string) (*domain.AdminRef, error)
}

// Last10Digits strips non-digits and returns the last 10 digits ("" if fewer than 10).
func Last10Digits(p string) string {
	d := make([]byte, 0, len(p))
	for i := 0; i < len(p); i++ {
		if p[i] >= '0' && p[i] <= '9' {
			d = append(d, p[i])
		}
	}
	if len(d) < 10 {
		return ""
	}
	return string(d[len(d)-10:])
}
