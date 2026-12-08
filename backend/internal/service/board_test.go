package service

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

func buyer(name, phone string, show bool) func(*ports.CreateOrderInput) {
	return func(i *ports.CreateOrderInput) { i.BuyerName, i.BuyerPhone, i.ShowName = name, phone, show }
}

func volRef(r string) func(*ports.CreateOrderInput) {
	return func(i *ports.CreateOrderInput) { i.VolunteerRef = r }
}

func both(fs ...func(*ports.CreateOrderInput)) func(*ports.CreateOrderInput) {
	return func(i *ports.CreateOrderInput) {
		for _, f := range fs {
			f(i)
		}
	}
}

// wideWindow lets the fake clock travel across days without leaving the campaign window.
func (e *env) wideWindow() {
	e.t.Helper()
	c, err := e.st.Campaigns.ByID(e.ctx, "c1")
	must(e.t, err)
	c.StartsAt, c.EndsAt = e.clk.Now().Add(-72*time.Hour), e.clk.Now().Add(72*time.Hour)
	must(e.t, e.st.Campaigns.Update(e.ctx, c))
}

func (e *env) board() *ports.BoardRows {
	e.t.Helper()
	b, err := e.svc.Campaigns.PublicBoard(e.ctx, "c1")
	must(e.t, err)
	return b
}

func (e *env) setBoard(in ports.BoardSettingsInput) {
	e.t.Helper()
	_, err := e.svc.Campaigns.UpdateBoard(e.ctx, e.admin, "c1", in)
	must(e.t, err)
}

var allOn = ports.BoardSettingsInput{Enabled: true, ShowVolunteers: true, ShowBuyers: true}

func TestBoardBuyersFirstNameOnlyAndShowName(t *testing.T) {
	e := newEnv(t, 100, 100)
	e.paidOrder(3, buyer("Asha Nair", "9111111111", true))
	e.paidOrder(2, buyer("Asha Nair", "9111111111", true)) // grouped by phone
	e.paidOrder(9, buyer("Secret Person", "9222222222", false))
	e.paidOrder(1, buyer("Bilal Khan", "9333333333", true))
	if b := e.board(); len(b.Buyers) != 0 || len(b.BuyersToday) != 0 {
		t.Fatalf("buyers default off: %+v", b)
	}
	e.setBoard(allOn)
	b := e.board()
	if len(b.Buyers) != 2 || b.Buyers[0].Name != "Asha" || b.Buyers[0].Packs != 5 || b.Buyers[0].Rank != 1 || b.Buyers[1].Name != "Bilal" {
		t.Fatalf("%+v", b.Buyers)
	}
	if len(b.BuyersToday) != 2 || b.BuyersToday[0].Packs != 5 {
		t.Fatalf("today %+v", b.BuyersToday)
	}
	raw, _ := json.Marshal(b)
	for _, bad := range []string{"9111111111", "Nair", "Secret", "Khan", "amount"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("leaked %q in %s", bad, raw)
		}
	}
	// admin view lists the hidden buyer masked to first name, shown=false
	av, err := e.svc.Campaigns.AdminBoard(e.ctx, e.admin, "c1")
	must(t, err)
	if len(av.Buyers) != 3 || av.Buyers[0].Name != "Secret" || av.Buyers[0].Shown || av.Buyers[0].Packs != 9 {
		t.Fatalf("%+v", av.Buyers)
	}
	raw, _ = json.Marshal(av)
	if strings.Contains(string(raw), "9222222222") || strings.Contains(string(raw), "Person") {
		t.Fatalf("admin leaked: %s", raw)
	}
}

func TestBoardSettingsFiltering(t *testing.T) {
	e := newEnv(t, 100, 100)
	v2 := domain.Volunteer{ID: "v2", CampaignID: "c1", Name: "Vol Two", RefCode: "VOL2", Status: "active"}
	must(t, e.st.Volunteers.Create(e.ctx, &v2))
	e.paidOrder(5, volRef("VOL1"), buyer("A One", "9000000001", true))
	e.paidOrder(2, volRef("VOL2"), buyer("B Two", "9000000002", true))
	e.setBoard(allOn)
	if b := e.board(); len(b.Rows) != 2 || b.Rows[0].Name != "Vol One" {
		t.Fatalf("%+v", b.Rows)
	}
	// hidden volunteer excluded, ranks recomputed
	e.setBoard(ports.BoardSettingsInput{Enabled: true, ShowVolunteers: true, ShowBuyers: true, HiddenVolunteers: []string{"v1", "v1"}})
	b := e.board()
	if len(b.Rows) != 1 || b.Rows[0].Name != "Vol Two" || b.Rows[0].Rank != 1 || len(b.TodayRows) != 1 || b.TodayRows[0].Rank != 1 {
		t.Fatalf("%+v", b)
	}
	snap, _ := e.svc.Campaigns.Snapshot(e.ctx, "dates-m1")
	if len(snap.Leaderboard) != 1 || snap.Campaign.Board.IsHidden("v1") != true {
		t.Fatalf("snapshot %+v", snap.Leaderboard)
	}
	// volunteers off: volunteer arrays empty, buyers stay
	e.setBoard(ports.BoardSettingsInput{Enabled: true, ShowVolunteers: false, ShowBuyers: true})
	if b := e.board(); len(b.Rows) != 0 || len(b.TodayRows) != 0 || len(b.Buyers) != 2 {
		t.Fatalf("%+v", b)
	}
	// board disabled: everything empty (non-nil)
	e.setBoard(ports.BoardSettingsInput{Enabled: false, ShowVolunteers: true, ShowBuyers: true})
	b = e.board()
	raw, _ := json.Marshal(b)
	if string(raw) != `{"rows":[],"today_rows":[],"buyers":[],"buyers_today":[]}` {
		t.Fatalf("%s", raw)
	}
}

func TestBoardEventShapeAndPublishOnChange(t *testing.T) {
	e := newEnv(t, 100, 100)
	e.setBoard(allOn)
	e.hub.reset()
	e.paidOrder(1, volRef("VOL1"))
	evs := e.hub.find("camp:c1", "leaderboard")
	if len(evs) != 1 {
		t.Fatalf("%d leaderboard events", len(evs))
	}
	var d map[string][]map[string]any
	must(t, json.Unmarshal(evs[0].Data, &d))
	for _, k := range []string{"rows", "today_rows", "buyers", "buyers_today"} {
		if len(d[k]) != 1 {
			t.Fatalf("%s: %v", k, d)
		}
	}
	e.hub.reset()
	e.setBoard(ports.BoardSettingsInput{Enabled: true, ShowVolunteers: false, ShowBuyers: true})
	evs = e.hub.find("camp:c1", "leaderboard")
	if len(evs) != 1 || !strings.Contains(string(evs[0].Data), `"rows":[]`) {
		t.Fatalf("settings change event: %v", evs)
	}
}

func TestBoardTodayRollover(t *testing.T) {
	e := newEnv(t, 100, 100) // clock: 2027-02-10 10:00 UTC = 15:30 IST
	e.wideWindow()
	e.setBoard(allOn)
	e.paidOrder(4, volRef("VOL1"), buyer("Asha Nair", "9111111111", true))
	if b := e.board(); len(b.TodayRows) != 1 || b.TodayRows[0].Packs != 4 || len(b.BuyersToday) != 1 {
		t.Fatalf("%+v", b)
	}
	// 18:30 UTC is 00:00 IST. At 18:29 UTC it is still the same IST day.
	e.clk.set(time.Date(2027, 2, 10, 18, 29, 0, 0, time.UTC))
	e.svc.Campaigns.RolloverTick(e.ctx)
	if b := e.board(); len(b.TodayRows) != 1 {
		t.Fatalf("rolled too early: %+v", b)
	}
	e.hub.reset()
	e.clk.set(time.Date(2027, 2, 10, 18, 31, 0, 0, time.UTC))
	// lazy: a read never serves stale today, even before the tick ran
	if b := e.board(); len(b.TodayRows) != 0 || len(b.BuyersToday) != 0 || len(b.Rows) != 1 || b.Rows[0].Packs != 4 || len(b.Buyers) != 1 {
		t.Fatalf("stale today served: %+v", b)
	}
	snap, err := e.svc.Campaigns.Snapshot(e.ctx, "dates-m1")
	must(t, err)
	if len(snap.Leaderboard) != 1 {
		t.Fatalf("%+v", snap.Leaderboard)
	}
	// active tick republishes for connected clients (fresh cache: roll happens in the tick)
	e.clk.set(time.Date(2027, 2, 11, 18, 31, 0, 0, time.UTC))
	e.svc.Campaigns.RolloverTick(e.ctx)
	evs := e.hub.find("camp:c1", "leaderboard")
	if len(evs) != 1 || !strings.Contains(string(evs[0].Data), `"today_rows":[]`) || !strings.Contains(string(evs[0].Data), `"packs":4`) {
		t.Fatalf("tick event: %v", evs)
	}
	e.svc.Campaigns.RolloverTick(e.ctx)
	if n := len(e.hub.find("camp:c1", "leaderboard")); n != 1 {
		t.Fatalf("tick republished without a rollover: %d", n)
	}
	// new sale on the new day lands in today
	e.paidOrder(2, volRef("VOL1"), buyer("Asha Nair", "9111111111", true))
	b := e.board()
	if b.TodayRows[0].Packs != 2 || b.Rows[0].Packs != 6 || b.BuyersToday[0].Packs != 2 || b.Buyers[0].Packs != 6 {
		t.Fatalf("%+v", b)
	}
}

func refund(e *env, res *ports.CreateOrderResult, id string) {
	must(e.t, e.svc.Orders.OnPayment(e.ctx, ports.PaymentEvent{TxnID: res.Payment.TxnID, EventID: id, Kind: ports.PayEventRefund, AmountPaise: res.Payment.AmountPaise}))
}

func TestBoardRefundDecrements(t *testing.T) {
	e := newEnv(t, 100, 100)
	e.setBoard(allOn)
	e.wideWindow()
	o1 := e.paidOrder(3, volRef("VOL1"), buyer("Asha Nair", "9111111111", true))
	e.paidOrder(1, volRef("VOL1"), buyer("Asha Nair", "9111111111", true))
	e.hub.reset()
	refund(e, o1, "r1") // same day
	b := e.board()
	if b.Rows[0].Packs != 1 || b.TodayRows[0].Packs != 1 || b.Buyers[0].Packs != 1 || b.BuyersToday[0].Packs != 1 {
		t.Fatalf("%+v", b)
	}
	if len(e.hub.find("camp:c1", "leaderboard")) != 1 {
		t.Fatal("refund must publish leaderboard")
	}
	// order created today, refunded after rollover: today (new day) must stay untouched, all-time drops
	o3 := e.paidOrder(5, volRef("VOL1"), buyer("Zed Z", "9444444444", true))
	e.clk.set(time.Date(2027, 2, 10, 19, 0, 0, 0, time.UTC))
	e.paidOrder(2, volRef("VOL1"), buyer("Zed Z", "9444444444", true)) // new day
	refund(e, o3, "r3")
	b = e.board()
	if b.TodayRows[0].Packs != 2 || b.Rows[0].Packs != 3 || b.BuyersToday[0].Packs != 2 {
		t.Fatalf("%+v", b)
	}
	// a full refund removes the volunteer from the board
	e2 := newEnv(t, 10, 10)
	e2.setBoard(allOn)
	r := e2.paidOrder(1, volRef("VOL1"))
	refund(e2, r, "rx")
	if b := e2.board(); len(b.Rows) != 0 || len(b.TodayRows) != 0 || len(b.Buyers) != 0 {
		t.Fatalf("%+v", b)
	}
}

func TestBoardRebuildCachesIncludesTodayAndBuyers(t *testing.T) {
	e := newEnv(t, 100, 100)
	e.wideWindow()
	e.setBoard(ports.BoardSettingsInput{Enabled: true, ShowVolunteers: true, ShowBuyers: true, HiddenVolunteers: nil})
	e.paidOrder(2, volRef("VOL1"), buyer("Asha Nair", "9111111111", true))
	e.paidOrder(7, buyer("Hidden H", "9555555555", false))
	// order from "yesterday" (IST) must count all-time but not today after reboot
	e.clk.set(time.Date(2027, 2, 9, 10, 0, 0, 0, time.UTC))
	e.paidOrder(4, volRef("VOL1"), buyer("Old Timer", "9666666666", true))
	e.clk.set(time.Date(2027, 2, 10, 10, 0, 0, 0, time.UTC))
	s2 := New(e.st, &fakeHub{}, nil, e.clk, Config{TrackSecret: []byte("secret")})
	must(t, s2.Campaigns.RebuildCaches(e.ctx))
	b, err := s2.Campaigns.PublicBoard(e.ctx, "c1")
	must(t, err)
	if len(b.Rows) != 1 || b.Rows[0].Packs != 6 || len(b.TodayRows) != 1 || b.TodayRows[0].Packs != 2 {
		t.Fatalf("vols %+v", b)
	}
	if len(b.Buyers) != 2 || b.Buyers[0].Name != "Old" || b.Buyers[0].Packs != 4 || b.Buyers[1].Name != "Asha" {
		t.Fatalf("buyers %+v", b.Buyers)
	}
	if len(b.BuyersToday) != 1 || b.BuyersToday[0].Name != "Asha" || b.BuyersToday[0].Packs != 2 {
		t.Fatalf("buyers today %+v", b.BuyersToday)
	}
	av, err := s2.Campaigns.AdminBoard(e.ctx, e.admin, "c1")
	must(t, err)
	if len(av.Buyers) != 3 || av.Buyers[0].Name != "Hidden" || av.Buyers[0].Shown || av.Buyers[0].PacksToday != 7 {
		t.Fatalf("admin buyers %+v", av.Buyers)
	}
}

func TestBoardAdminAuthAndValidation(t *testing.T) {
	e := newEnv(t, 100, 100)
	e.paidOrder(1, volRef("VOL1"))
	if _, err := e.svc.Campaigns.AdminBoard(e.ctx, e.other, "c1"); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("other mahal: %v", err)
	}
	if _, err := e.svc.Campaigns.AdminBoard(e.ctx, ports.Actor{Role: ports.RoleVolunteer, VolunteerID: "v1"}, "c1"); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("volunteer: %v", err)
	}
	if _, err := e.svc.Campaigns.UpdateBoard(e.ctx, e.other, "c1", allOn); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("other mahal put: %v", err)
	}
	if _, err := e.svc.Campaigns.AdminBoard(e.ctx, e.super, "c1"); err != nil {
		t.Fatalf("super: %v", err)
	}
	if _, err := e.svc.Campaigns.AdminBoard(e.ctx, e.admin, "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	bad := allOn
	bad.HiddenVolunteers = []string{"not-mine"}
	if _, err := e.svc.Campaigns.UpdateBoard(e.ctx, e.admin, "c1", bad); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("unknown id: %v", err)
	}
	// volunteer of another campaign is rejected too
	must(t, e.st.Campaigns.Create(e.ctx, &domain.Campaign{ID: "c2", MahalID: "m1", Slug: "c2", StateCode: "KL", Status: domain.CampaignLive}))
	must(t, e.st.Volunteers.Create(e.ctx, &domain.Volunteer{ID: "vx", CampaignID: "c2", Name: "X", RefCode: "VX", Status: "active"}))
	bad.HiddenVolunteers = []string{"vx"}
	if _, err := e.svc.Campaigns.UpdateBoard(e.ctx, e.admin, "c1", bad); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("foreign volunteer: %v", err)
	}
	// valid update: audit with before/after, persisted, admin view reflects it
	out, err := e.svc.Campaigns.UpdateBoard(e.ctx, e.admin, "c1", ports.BoardSettingsInput{Enabled: true, ShowVolunteers: true, ShowBuyers: true, HiddenVolunteers: []string{"v1"}})
	must(t, err)
	if !out.ShowBuyers || len(out.HiddenVolunteers) != 1 {
		t.Fatalf("%+v", out)
	}
	logs, _ := e.st.Audit.List(e.ctx, 10)
	if len(logs) != 1 || logs[0].Action != "campaign.board.update" || !strings.Contains(string(logs[0].Before), `"show_buyers":false`) || !strings.Contains(string(logs[0].After), `"hidden_volunteer_ids":["v1"]`) {
		t.Fatalf("audit %+v", logs)
	}
	camp, _ := e.st.Campaigns.ByID(e.ctx, "c1")
	if !camp.Board.ShowBuyers || !camp.Board.IsHidden("v1") {
		t.Fatalf("not persisted: %+v", camp.Board)
	}
	av, err := e.svc.Campaigns.AdminBoard(e.ctx, e.admin, "c1")
	must(t, err)
	if len(av.Volunteers) != 1 || !av.Volunteers[0].Hidden || av.Volunteers[0].Packs != 1 || av.Volunteers[0].PacksToday != 1 || len(av.Settings.HiddenVolunteers) != 1 {
		t.Fatalf("%+v", av)
	}
}

func TestBoardOldCampaignDefaults(t *testing.T) {
	var b domain.BoardSettings // zero value = what an old document decodes to
	if !b.Enabled() || !b.ShowVolunteers() || b.ShowBuyers {
		t.Fatalf("defaults wrong: %+v", b)
	}
	raw, _ := json.Marshal(domain.Campaign{Board: domain.BoardSettings{HiddenVolunteers: []string{"secret-id"}}})
	if strings.Contains(string(raw), "secret-id") || !strings.Contains(string(raw), `"board":{"enabled":true,"show_volunteers":true,"show_buyers":false}`) {
		t.Fatalf("%s", raw)
	}
}
