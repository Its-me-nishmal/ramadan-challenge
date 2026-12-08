package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"ramadanchallenge/internal/devseed"
)

func TestLeaderboardV2SnapshotAndAdminBoard(t *testing.T) {
	e := newReal(t, nil)
	c := e.buy(t, devseed.Product5ID, 3)
	if code := e.simulate(t, txnOf(t, c), "success"); code != 200 {
		t.Fatalf("simulate %d", code)
	}
	code, b, _ := e.do(t, "GET", "/v1/campaigns/demo", nil, nil)
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	var m map[string]any
	must2(t, json.Unmarshal(b, &m))
	for _, k := range []string{"leaderboard", "leaderboard_today", "top_buyers", "top_buyers_today"} {
		if _, ok := m[k].([]any); !ok {
			t.Fatalf("%s must be an array: %v", k, m[k])
		}
	}
	tb := m["top_buyers"].([]any)
	if len(tb) != 1 || tb[0].(map[string]any)["name"] != "Asha" || tb[0].(map[string]any)["packs"].(float64) != 3 {
		t.Fatalf("top_buyers %v", tb)
	}
	if strings.Contains(string(b), "9876543210") || strings.Contains(string(b), "Nair") || strings.Contains(string(b), "hidden_volunteer") {
		t.Fatalf("snapshot leaks: %s", b)
	}
	board := m["campaign"].(map[string]any)["board"].(map[string]any)
	if board["enabled"] != true || board["show_volunteers"] != true || board["show_buyers"] != true || len(board) != 3 {
		t.Fatalf("board %v", board)
	}

	path := "/v1/admin/campaigns/" + devseed.CampaignID + "/board"
	// auth matrix
	if code, _, _ := e.do(t, "GET", path, nil, nil); code != 401 {
		t.Fatalf("anon %d", code)
	}
	for name, h := range map[string]map[string]string{"volunteer": volShihab, "other mahal": adm2} {
		if code, _, _ := e.do(t, "GET", path, nil, h); code != 403 {
			t.Fatalf("%s GET %d", name, code)
		}
		body := map[string]any{"enabled": true, "show_volunteers": true, "show_buyers": true}
		if code, _, _ := e.do(t, "PUT", path, body, h); code != 403 {
			t.Fatalf("%s PUT %d", name, code)
		}
	}
	for name, h := range map[string]map[string]string{"admin": adm1, "super": superH} {
		code, b, _ := e.do(t, "GET", path, nil, h)
		if code != 200 {
			t.Fatalf("%s GET %d %s", name, code, b)
		}
		var v struct {
			Settings   map[string]any   `json:"settings"`
			Volunteers []map[string]any `json:"volunteers"`
			Buyers     []map[string]any `json:"buyers"`
		}
		must2(t, json.Unmarshal(b, &v))
		if len(v.Volunteers) != 3 || len(v.Buyers) != 1 || v.Buyers[0]["name"] != "Asha" || v.Buyers[0]["shown"] != true ||
			v.Settings["enabled"] != true || v.Settings["hidden_volunteer_ids"] == nil {
			t.Fatalf("%s view %s", name, b)
		}
		if strings.Contains(string(b), "9876543210") {
			t.Fatalf("phone leaked: %s", b)
		}
	}

	// validation
	for name, body := range map[string]any{
		"missing flags":     map[string]any{"enabled": true},
		"unknown id":        map[string]any{"enabled": true, "show_volunteers": true, "show_buyers": true, "hidden_volunteer_ids": []string{"nope"}},
		"foreign volunteer": map[string]any{"enabled": true, "show_volunteers": true, "show_buyers": true, "hidden_volunteer_ids": []string{"vol-2"}},
	} {
		if code, b, _ := e.do(t, "PUT", path, body, adm1); code != 400 {
			t.Fatalf("%s: %d %s", name, code, b)
		}
	}
	if code, _, _ := e.do(t, "PUT", path+"x", map[string]any{}, adm1); code == 200 {
		t.Fatal("bad path accepted")
	}

	// update: hide a volunteer, buyers off, then verify public snapshot + audit
	body := map[string]any{"enabled": true, "show_volunteers": true, "show_buyers": false, "hidden_volunteer_ids": []string{"vol-shihab"}}
	code, b, _ = e.do(t, "PUT", path, body, adm1)
	if code != 200 {
		t.Fatalf("put %d %s", code, b)
	}
	var s map[string]any
	must2(t, json.Unmarshal(b, &s))
	if s["show_buyers"] != false || len(s["hidden_volunteer_ids"].([]any)) != 1 {
		t.Fatalf("put result %s", b)
	}
	_, b, _ = e.do(t, "GET", "/v1/campaigns/demo", nil, nil)
	must2(t, json.Unmarshal(b, &m))
	if len(m["top_buyers"].([]any)) != 0 || len(m["top_buyers_today"].([]any)) != 0 {
		t.Fatalf("buyers must be hidden: %s", b)
	}
	if strings.Contains(string(b), "vol-shihab") {
		t.Fatalf("hidden id exposed publicly: %s", b)
	}
	code, b, _ = e.do(t, "GET", "/v1/super/audit", nil, superH)
	if code != 200 || !strings.Contains(string(b), "campaign.board.update") {
		t.Fatalf("audit %d %s", code, b)
	}
}

func txnOf(t *testing.T, c created) string {
	t.Helper()
	return c.Payu.Fields["txnid"]
}
