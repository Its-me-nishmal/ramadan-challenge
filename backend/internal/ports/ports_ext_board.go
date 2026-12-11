package ports

import (
	"context"
	"time"
)

// Extensions added for Leaderboard v2 (see CONTRACT.md "Leaderboard v2").

// BoardRows are the four public leaderboards. Rows are {rank,name,packs}; never money, never phones.
type BoardRows struct {
	Rows        []LeaderRow `json:"rows"`
	TodayRows   []LeaderRow `json:"today_rows"`
	Buyers      []LeaderRow `json:"buyers"`
	BuyersToday []LeaderRow `json:"buyers_today"`
}

// BoardSettingsView is the admin view of campaign board settings.
type BoardSettingsView struct {
	Enabled          bool     `json:"enabled"`
	ShowVolunteers   bool     `json:"show_volunteers"`
	ShowBuyers       bool     `json:"show_buyers"`
	HiddenVolunteers []string `json:"hidden_volunteer_ids"`
}

type BoardVolunteerAdmin struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Packs      int    `json:"packs"`
	PacksToday int    `json:"packs_today"`
	Hidden     bool   `json:"hidden"`
}

type BoardBuyerAdmin struct {
	Name       string `json:"name"` // first name only
	Packs      int    `json:"packs"`
	PacksToday int    `json:"packs_today"`
	Shown      bool   `json:"shown"`
}

type BoardAdminView struct {
	Settings   BoardSettingsView     `json:"settings"`
	Volunteers []BoardVolunteerAdmin `json:"volunteers"`
	Buyers     []BoardBuyerAdmin     `json:"buyers"`
}

// BoardSettingsInput is the full replacement body of PUT .../board.
type BoardSettingsInput struct {
	Enabled          bool
	ShowVolunteers   bool
	ShowBuyers       bool
	HiddenVolunteers []string
}

// BoardService is implemented by the campaign service (assert from ports.CampaignService).
type BoardService interface {
	// PublicBoard returns the four boards honouring campaign settings (empty arrays when off).
	PublicBoard(ctx context.Context, campaignID string) (*BoardRows, error)
	AdminBoard(ctx context.Context, a Actor, campaignID string) (*BoardAdminView, error)
	UpdateBoard(ctx context.Context, a Actor, campaignID string, in BoardSettingsInput) (*BoardSettingsView, error)
	// RolloverTick republishes boards of campaigns whose "today" bucket just rolled (IST midnight).
	RolloverTick(ctx context.Context)
}

// BuyerTotal is one (buyer phone, show_name) group of sold orders. Phone never leaves the service.
type BuyerTotal struct {
	Phone    string
	Name     string // latest buyer name in the group (max by created_at, ties by name)
	ShowName bool
	Packs    int
}

// BoardAgg is implemented by OrderRepo implementations. since.IsZero() means all-time;
// otherwise orders with created_at >= since (the IST day start) are counted.
// Mongo: $match {campaign_id, status $in sold, created_at >= since} uses the existing
// (campaign_id,status) index; grouping by buyer.phone is done in the pipeline. Only run on
// boot/rebuild; live updates are incremental in the service caches.
type BoardAgg interface {
	BuyerTotals(ctx context.Context, campaignID string, since time.Time) ([]BuyerTotal, error)
	// VolunteerPacks returns packs per volunteer id (sold statuses, volunteer_id set).
	VolunteerPacks(ctx context.Context, campaignID string, since time.Time) (map[string]int, error)
}

// FullBoarder is implemented by the campaign service: the complete (uncapped) ranking of one public board.
type FullBoarder interface {
	FullBoard(ctx context.Context, campaignID, kind string, today bool) ([]LeaderRow, error)
}

// AutoSweeper is implemented by the order service: apply auto-pack/auto-ready to already-sold orders.
type AutoSweeper interface {
	SweepAuto(ctx context.Context, campaignID string) int
}
