package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// Leaderboard v2.
//
// "Today" definition: the IST (UTC+05:30) calendar day of the ORDER's created_at. created_at never
// changes, so a sale and its later refund always land in the same day bucket and the refund
// decrements exactly what the sale added (an order created 23:59 and paid after midnight counts
// for the day it was created). Rollover is lazy (every read/apply first rolls the cache if the IST
// day changed, so a stale "today" is never served) plus an active tick (RunRollover) that
// republishes the boards at 00:00 IST for connected SSE clients.

var istZone = time.FixedZone("IST", 5*3600+1800)

func istDayKey(t time.Time) string { return t.In(istZone).Format("2006-01-02") }

// istDayStart is 00:00 IST of t's IST day, as a UTC instant.
func istDayStart(t time.Time) time.Time {
	l := t.In(istZone)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, istZone).UTC()
}

type buyerStat struct {
	name      string
	packs     int // all sold orders (admin view)
	today     int
	showPacks int // orders with buyer.show_name=true (public board)
	showToday int
}

func firstName(n string) string {
	f := strings.Fields(n)
	if len(f) == 0 {
		return "Anonymous"
	}
	s := f[0]
	if utf8.RuneCountInString(s) > 30 {
		s = string([]rune(s)[:30])
	}
	return s
}

func buyerKey(phone, name string) string {
	if phone != "" {
		return phone
	}
	return "n:" + name
}

// loadBoardAgg fills volsToday and buyers from the store. Caller holds c.mu (or owns cc).
func (c *core) loadBoardAgg(ctx context.Context, campaignID string, cc *campCache) error {
	agg, ok := c.st.Orders.(ports.BoardAgg)
	if !ok {
		return nil
	}
	since := istDayStart(c.now())
	vt, err := agg.VolunteerPacks(ctx, campaignID, since)
	if err != nil {
		return err
	}
	cc.volsToday = vt
	for _, today := range []bool{false, true} {
		s := time.Time{}
		if today {
			s = since
		}
		rows, err := agg.BuyerTotals(ctx, campaignID, s)
		if err != nil {
			return err
		}
		for _, r := range rows {
			k := buyerKey(r.Phone, r.Name)
			b := cc.buyers[k]
			if b == nil {
				b = &buyerStat{}
				cc.buyers[k] = b
			}
			if b.name == "" || r.ShowName {
				b.name = r.Name
			}
			if today {
				b.today += r.Packs
				if r.ShowName {
					b.showToday += r.Packs
				}
			} else {
				b.packs += r.Packs
				if r.ShowName {
					b.showPacks += r.Packs
				}
			}
		}
	}
	return nil
}

// rollLocked resets the "today" bucket when the IST day changed. Returns true if it rolled.
func (cc *campCache) rollLocked(now time.Time) bool {
	k := istDayKey(now)
	if cc.dayKey == k {
		return false
	}
	cc.dayKey = k
	cc.volsToday = map[string]int{}
	for _, b := range cc.buyers {
		b.today, b.showToday = 0, 0
	}
	return true
}

// boardAdd applies +qty (sale) or -qty (refund) of order o. Caller holds c.mu and has rolled.
func (cc *campCache) boardAdd(o *domain.Order, qty int, volName string) {
	isToday := istDayKey(o.CreatedAt) == cc.dayKey
	if o.VolunteerID != "" && isToday {
		if cc.volsToday == nil {
			cc.volsToday = map[string]int{}
		}
		cc.volsToday[o.VolunteerID] += qty
		if cc.volsToday[o.VolunteerID] < 0 {
			cc.volsToday[o.VolunteerID] = 0
		}
	}
	k := buyerKey(o.Buyer.Phone, o.Buyer.Name)
	b := cc.buyers[k]
	if b == nil {
		b = &buyerStat{}
		if cc.buyers == nil {
			cc.buyers = map[string]*buyerStat{}
		}
		cc.buyers[k] = b
	}
	if qty > 0 && (b.name == "" || o.Buyer.ShowName || b.showPacks == 0) {
		b.name = o.Buyer.Name
	}
	add := func(p *int, d int) {
		*p += d
		if *p < 0 {
			*p = 0
		}
	}
	add(&b.packs, qty)
	if isToday {
		add(&b.today, qty)
	}
	if o.Buyer.ShowName {
		add(&b.showPacks, qty)
		if isToday {
			add(&b.showToday, qty)
		}
	}
}

// rankAll ranks every positive entry (no top-N cap): packs desc, then id asc for stable ties.
func rankAll(m map[string]int, name func(string) string, hide func(string) bool) []ports.LeaderRow {
	rows := make([]ports.LeaderRow, 0, len(m))
	for id, n := range m {
		if n > 0 && !hide(id) {
			rows = append(rows, ports.LeaderRow{Name: name(id), Packs: n, VolunteerID: id})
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

func rankRows(m map[string]int, name func(string) string, hide func(string) bool) []ports.LeaderRow {
	rows := topRows(rankAll(m, name, hide), 10)
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows
}

// FullBoard returns every ranked row of one public board (kind "vol" or "buy"), honouring campaign
// board settings (disabled / hidden volunteers / buyers off). Buyers are first names only.
func (s *CampaignSvc) FullBoard(ctx context.Context, campaignID, kind string, today bool) ([]ports.LeaderRow, error) {
	c := s.c
	if err := c.ensureCache(ctx, campaignID); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cc := c.camps[campaignID]
	cc.rollLocked(c.now())
	if !cc.board.Enabled() {
		return []ports.LeaderRow{}, nil
	}
	switch kind {
	case "vol":
		if !cc.board.ShowVolunteers() {
			return []ports.LeaderRow{}, nil
		}
		m := make(map[string]int, len(cc.vols))
		if today {
			for id, n := range cc.volsToday {
				m[id] = n
			}
		} else {
			for id, v := range cc.vols {
				m[id] = v.packs
			}
		}
		name := func(id string) string {
			if v := cc.vols[id]; v != nil {
				return v.name
			}
			return ""
		}
		return rankAll(m, name, cc.board.IsHidden), nil
	case "buy":
		if !cc.board.ShowBuyers {
			return []ports.LeaderRow{}, nil
		}
		m := make(map[string]int, len(cc.buyers))
		for k, b := range cc.buyers {
			if today {
				m[k] = b.showToday
			} else {
				m[k] = b.showPacks
			}
		}
		name := func(k string) string { return firstName(cc.buyers[k].name) }
		return rankAll(m, name, func(string) bool { return false }), nil
	}
	return nil, fmt.Errorf("%w: kind must be vol or buy", ports.ErrInvalid)
}

// boardRows computes the four public boards honouring settings. Caller holds c.mu and has rolled.
func (cc *campCache) boardRows() ports.BoardRows {
	out := ports.BoardRows{Rows: []ports.LeaderRow{}, TodayRows: []ports.LeaderRow{}, Buyers: []ports.LeaderRow{}, BuyersToday: []ports.LeaderRow{}}
	if !cc.board.Enabled() {
		return out
	}
	if cc.board.ShowVolunteers() {
		all := make(map[string]int, len(cc.vols))
		for id, v := range cc.vols {
			all[id] = v.packs
		}
		name := func(id string) string {
			if v := cc.vols[id]; v != nil {
				return v.name
			}
			return ""
		}
		hide := cc.board.IsHidden
		out.Rows = rankRows(all, name, hide)
		out.TodayRows = rankRows(cc.volsToday, name, hide)
	}
	if cc.board.ShowBuyers {
		all := map[string]int{}
		today := map[string]int{}
		for k, b := range cc.buyers {
			all[k], today[k] = b.showPacks, b.showToday
		}
		name := func(k string) string { return firstName(cc.buyers[k].name) }
		none := func(string) bool { return false }
		out.Buyers = rankRows(all, name, none)
		out.BuyersToday = rankRows(today, name, none)
	}
	return out
}

func boardSettingsView(b domain.BoardSettings) ports.BoardSettingsView {
	h := append([]string{}, b.HiddenVolunteers...)
	return ports.BoardSettingsView{Enabled: b.Enabled(), ShowVolunteers: b.ShowVolunteers(), ShowBuyers: b.ShowBuyers, HiddenVolunteers: h}
}

func (s *CampaignSvc) PublicBoard(ctx context.Context, campaignID string) (*ports.BoardRows, error) {
	c := s.c
	if err := c.ensureCache(ctx, campaignID); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cc := c.camps[campaignID]
	cc.rollLocked(c.now())
	r := cc.boardRows()
	return &r, nil
}

func (s *CampaignSvc) AdminBoard(ctx context.Context, a ports.Actor, campaignID string) (*ports.BoardAdminView, error) {
	c := s.c
	camp, err := c.st.Campaigns.ByID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if err := c.requireAdmin(a, camp.MahalID); err != nil {
		return nil, err
	}
	if err := c.ensureCache(ctx, campaignID); err != nil {
		return nil, err
	}
	vols, err := c.st.Volunteers.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cc := c.camps[campaignID]
	cc.rollLocked(c.now())
	view := &ports.BoardAdminView{Settings: boardSettingsView(cc.board), Volunteers: []ports.BoardVolunteerAdmin{}, Buyers: []ports.BoardBuyerAdmin{}}
	for _, v := range vols {
		row := ports.BoardVolunteerAdmin{ID: v.ID, Name: v.Name, PacksToday: cc.volsToday[v.ID], Hidden: cc.board.IsHidden(v.ID)}
		if st := cc.vols[v.ID]; st != nil {
			row.Packs = st.packs
		}
		view.Volunteers = append(view.Volunteers, row)
	}
	sort.Slice(view.Volunteers, func(i, j int) bool {
		x, y := view.Volunteers[i], view.Volunteers[j]
		if x.Packs != y.Packs {
			return x.Packs > y.Packs
		}
		if x.Name != y.Name {
			return x.Name < y.Name
		}
		return x.ID < y.ID
	})
	for _, b := range cc.buyers {
		if b.packs > 0 {
			view.Buyers = append(view.Buyers, ports.BoardBuyerAdmin{Name: firstName(b.name), Packs: b.packs, PacksToday: b.today, Shown: b.showPacks > 0})
		}
	}
	sort.Slice(view.Buyers, func(i, j int) bool {
		x, y := view.Buyers[i], view.Buyers[j]
		if x.Packs != y.Packs {
			return x.Packs > y.Packs
		}
		if x.Name != y.Name {
			return x.Name < y.Name
		}
		return !x.Shown && y.Shown
	})
	return view, nil
}

func (s *CampaignSvc) UpdateBoard(ctx context.Context, a ports.Actor, campaignID string, in ports.BoardSettingsInput) (*ports.BoardSettingsView, error) {
	c := s.c
	camp, err := c.st.Campaigns.ByID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if err := c.requireAdmin(a, camp.MahalID); err != nil {
		return nil, err
	}
	if len(in.HiddenVolunteers) > 1000 {
		return nil, fmt.Errorf("%w: too many hidden_volunteer_ids", ports.ErrInvalid)
	}
	vols, err := c.st.Volunteers.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(vols))
	for _, v := range vols {
		known[v.ID] = true
	}
	seen := map[string]bool{}
	hidden := []string{}
	for _, id := range in.HiddenVolunteers {
		if !known[id] {
			return nil, fmt.Errorf("%w: unknown volunteer id", ports.ErrInvalid)
		}
		if !seen[id] {
			seen[id] = true
			hidden = append(hidden, id)
		}
	}
	sort.Strings(hidden)
	if err := c.ensureCache(ctx, campaignID); err != nil {
		return nil, err
	}
	before := boardSettingsView(camp.Board)
	camp.Board = domain.BoardSettings{Disabled: !in.Enabled, HideVolunteers: !in.ShowVolunteers, ShowBuyers: in.ShowBuyers, HiddenVolunteers: hidden}
	camp.UpdatedAt = c.now()
	if err := c.st.Campaigns.Update(ctx, camp); err != nil {
		return nil, err
	}
	after := boardSettingsView(camp.Board)
	c.mu.Lock()
	cc := c.camps[campaignID]
	cc.board = camp.Board
	cc.rollLocked(c.now())
	rows := cc.boardRows()
	c.mu.Unlock()
	c.audit(ctx, a, "campaign.board.update", "campaign:"+campaignID, before, after)
	c.pub("camp:"+campaignID, "leaderboard", rows)
	return &after, nil
}

// RolloverTick rolls every cached campaign whose IST day changed and republishes its boards.
func (s *CampaignSvc) RolloverTick(ctx context.Context) {
	c := s.c
	type pubRow struct {
		id   string
		rows ports.BoardRows
	}
	var out []pubRow
	c.mu.Lock()
	now := c.now()
	for id, cc := range c.camps {
		if cc.rollLocked(now) {
			out = append(out, pubRow{id, cc.boardRows()})
		}
	}
	c.mu.Unlock()
	for _, p := range out {
		c.pub("camp:"+p.id, "leaderboard", p.rows)
	}
}

// NextISTMidnight returns the next 00:00 IST strictly after t.
func NextISTMidnight(t time.Time) time.Time { return istDayStart(t).Add(24 * time.Hour) }

// RunRollover blocks until ctx is done, calling RolloverTick just after every IST midnight.
func (s *CampaignSvc) RunRollover(ctx context.Context) {
	for {
		wait := NextISTMidnight(s.c.clk.Now()).Sub(s.c.clk.Now()) + time.Second
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
			s.RolloverTick(ctx)
		}
	}
}
