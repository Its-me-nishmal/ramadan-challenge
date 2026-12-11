// Package devseed fills the IN-MEMORY dev store with a demo mahal, a live campaign, products and
// volunteers so the web app can be exercised end to end without a database. Dev only: the caller
// (cmd/server) refuses to use it when MONGO_URI is set or ENV=production.
package devseed

import (
	"context"
	"fmt"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// Demo ids and slugs (stable so the web app and the smoke script can rely on them).
const (
	MahalID      = "demo-mahal"
	MahalName    = "Al-Noor Mahal Committee, Kozhikode"
	CampaignID   = "camp-demo"
	CampaignSlug = "demo"
	Product5ID   = "prod-demo-5"
	Product10ID  = "prod-demo-10"
)

// Volunteer is a seeded demo volunteer (use with X-Dev-Phone or X-Dev-Role: volunteer, X-Dev-Volunteer: <ID>).
type Volunteer struct{ ID, Name, Ref, UID, Phone string }

// Volunteers are the three seeded volunteers.
var Volunteers = []Volunteer{
	{"vol-shihab", "Shihab", "shihab", "dev-vol-shihab", "9876543211"},
	{"vol-fathima", "Fathima", "fathima", "dev-vol-fathima", "9876543212"},
	{"vol-rashid", "Rashid", "rashid", "dev-vol-rashid", "9876543213"},
}

type mahalAdder interface{ AddMahal(id, name string) }
type adminPhoneAdder interface {
	AddAdminPhone(phone, mahalID, name, role string)
}

// Seed writes the demo data. Idempotent only on a fresh store (returns the repo's duplicate error otherwise).
func Seed(ctx context.Context, st *ports.Store, now time.Time) error {
	if a, ok := st.Mahals.(mahalAdder); ok {
		a.AddMahal(MahalID, MahalName)
	}
	if ap, ok := st.Mahals.(adminPhoneAdder); ok {
		ap.AddAdminPhone("9876543210", MahalID, "Mahal Admin", "")
	}
	camp := &domain.Campaign{
		ID: CampaignID, MahalID: MahalID, Slug: CampaignSlug,
		TitleML: "റമദാൻ ചലഞ്ച്: ഈത്തപ്പഴ പായ്ക്ക്", TitleEN: "Ramadan Challenge: Dates Pack",
		StateCode: "KL", GoalQty: 1000, Status: domain.CampaignLive,
		StartsAt: now.Add(-24 * time.Hour), EndsAt: now.Add(60 * 24 * time.Hour),
		Board:                 domain.BoardSettings{ShowBuyers: true},
		VolunteerRegOpen:      true,
		AutoApproveVolunteers: false,
		PickupPoints:          []string{"മഹല്ല് ഓഫീസ് | Mahal Office", "ജുമാ മസ്ജിദ് ഹാൾ | Juma Masjid Hall", "മദ്രസ ഗേറ്റ് | Madrasa Gate"},
		CreatedAt:             now, UpdatedAt: now,
	}
	if err := st.Campaigns.Create(ctx, camp); err != nil {
		return fmt.Errorf("seed campaign: %w", err)
	}
	prods := []domain.Product{
		{ID: Product5ID, CampaignID: CampaignID, SKU: "DATES-5", NameML: "ഈത്തപ്പഴ പായ്ക്ക് (5 പായ്ക്ക്)", NameEN: "Dates Pack (5 packs)", ImageURL: "/products/dates.png",
			PricePaise: 500_00, SupplierPricePaise: 475_00, StockLimit: 400, Active: true},
		{ID: Product10ID, CampaignID: CampaignID, SKU: "NUTS-10", NameML: "നട്സ് കിറ്റ്", NameEN: "Nuts Kit", ImageURL: "/products/nuts-kit.png",
			PricePaise: 1000_00, SupplierPricePaise: 950_00, StockLimit: 200, Active: true},
	}
	for i := range prods {
		if err := st.Products.Create(ctx, &prods[i]); err != nil {
			return fmt.Errorf("seed product: %w", err)
		}
	}
	for _, v := range Volunteers {
		if err := st.Volunteers.Create(ctx, &domain.Volunteer{ID: v.ID, CampaignID: CampaignID, Name: v.Name,
			Phone: v.Phone, RefCode: v.Ref, FirebaseUID: v.UID, Status: "active", CreatedAt: now}); err != nil {
			return fmt.Errorf("seed volunteer: %w", err)
		}
	}
	return nil
}
