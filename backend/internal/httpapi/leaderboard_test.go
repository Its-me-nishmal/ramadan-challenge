package httpapi

import (
	"encoding/json"
	"testing"
)

func TestPublicLeaderboardPagingAndValidation(t *testing.T) {
	h := newPhoneTestServer(t)
	type resp struct {
		Rows  []struct{ Rank, Packs int } `json:"rows"`
		Total int                         `json:"total"`
		Page  int                         `json:"page"`
		Pages int                         `json:"pages"`
		Limit int                         `json:"limit"`
	}
	get := func(path string) (int, resp) {
		c, b := doReq(t, h, "GET", path, nil, "")
		var r resp
		_ = json.Unmarshal(b, &r)
		return c, r
	}
	c, r := get("/v1/campaigns/demo/leaderboard?kind=vol&period=all&limit=2")
	if c != 200 || r.Limit != 2 || r.Page != 1 {
		t.Fatalf("vol all: %d %+v", c, r)
	}
	if r.Total > 0 && r.Rows[0].Rank != 1 {
		t.Fatalf("first row must be global rank 1: %+v", r)
	}
	if r.Total > 2 && (len(r.Rows) != 2 || r.Pages != (r.Total+1)/2) {
		t.Fatalf("paging wrong: %+v", r)
	}
	// Page past the end is empty, not an error; filter that matches nobody gives total 0.
	if c, r = get("/v1/campaigns/demo/leaderboard?kind=vol&page=999"); c != 200 || len(r.Rows) != 0 {
		t.Fatalf("past end: %d %+v", c, r)
	}
	if c, r = get("/v1/campaigns/demo/leaderboard?kind=vol&q=zzzznobody"); c != 200 || r.Total != 0 {
		t.Fatalf("no match: %d %+v", c, r)
	}
	if c, _ = get("/v1/campaigns/demo/leaderboard?kind=bogus"); c != 400 {
		t.Fatalf("bad kind: %d", c)
	}
	if c, _ = get("/v1/campaigns/demo/leaderboard?period=week"); c != 400 {
		t.Fatalf("bad period: %d", c)
	}
	if c, _ = get("/v1/campaigns/nope/leaderboard"); c != 404 {
		t.Fatalf("unknown campaign: %d", c)
	}
	if c, r = get("/v1/campaigns/demo/leaderboard?limit=1000"); c != 200 || r.Limit != 50 {
		t.Fatalf("limit clamp: %d %+v", c, r)
	}
}
