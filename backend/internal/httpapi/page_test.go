package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"ramadanchallenge/internal/domain"
)

func TestAdminPageSettings(t *testing.T) {
	h := newPhoneTestServer(t)
	const path = "/v1/admin/campaigns/camp-demo/page"

	c, b := doReq(t, h, "PUT", path, map[string]string{
		"about_en": "  Our mahal serves 200 families.\r\nJoin us!  ", "about_ml": "ഞങ്ങളുടെ മഹല്ല്",
		"notice_en": "Pickup closes Friday", "accent": "teal",
	}, "9876543210")
	if c != 200 {
		t.Fatalf("put page: %d %s", c, b)
	}
	var got domain.PageSettings
	_ = json.Unmarshal(b, &got)
	if got.AboutEN != "Our mahal serves 200 families.\nJoin us!" || got.Accent != "teal" || got.NoticeEN != "Pickup closes Friday" {
		t.Fatalf("unexpected saved page: %+v", got)
	}

	// Public campaign snapshot exposes it.
	c, b = doReq(t, h, "GET", "/v1/campaigns/demo", nil, "")
	if c != 200 || !strings.Contains(string(b), `"accent":"teal"`) {
		t.Fatalf("public snapshot missing page: %d %s", c, b)
	}

	// Validation: unknown accent, over-long text.
	if c, _ = doReq(t, h, "PUT", path, map[string]string{"accent": "neon"}, "9876543210"); c != 400 {
		t.Fatalf("bad accent: want 400, got %d", c)
	}
	if c, _ = doReq(t, h, "PUT", path, map[string]string{"notice_en": strings.Repeat("x", 141)}, "9876543210"); c != 400 {
		t.Fatalf("long notice: want 400, got %d", c)
	}
	if c, _ = doReq(t, h, "PUT", path, map[string]string{"about_ml": strings.Repeat("മ", 401)}, "9876543210"); c != 400 {
		t.Fatalf("long about: want 400, got %d", c)
	}

	// Anonymous / non-admin cannot edit.
	if c, _ = doReq(t, h, "PUT", path, map[string]string{"about_en": "x"}, ""); c != 401 && c != 403 {
		t.Fatalf("anon put: want 401/403, got %d", c)
	}

	// Clearing works.
	c, b = doReq(t, h, "PUT", path, map[string]string{}, "9876543210")
	_ = json.Unmarshal(b, &got)
	if c != 200 || got.AboutEN != "" || got.Accent != "" {
		t.Fatalf("clear: %d %+v", c, got)
	}
}
