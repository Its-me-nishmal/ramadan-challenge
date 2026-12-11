package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAdminFulfilmentSettings(t *testing.T) {
	h := newPhoneTestServer(t)
	const path = "/v1/admin/campaigns/camp-demo/fulfilment"

	c, b := doReq(t, h, "PUT", path, map[string]bool{"auto_pack": true, "auto_ready": true, "delivery": true, "address_required": true}, "9876543210")
	if c != 200 {
		t.Fatalf("put: %d %s", c, b)
	}
	c, b = doReq(t, h, "GET", path, nil, "9876543210")
	var f struct {
		AutoPack, AutoReady, Delivery, AddressRequired bool
	}
	_ = json.Unmarshal([]byte(strings.NewReplacer("auto_pack", "AutoPack", "auto_ready", "AutoReady", "address_required", "AddressRequired", "delivery", "Delivery").Replace(string(b))), &f)
	if c != 200 || !f.AutoPack || !f.AutoReady || !f.Delivery || !f.AddressRequired {
		t.Fatalf("get: %d %s", c, b)
	}
	// Buyers see delivery mode, never the auto flags.
	c, b = doReq(t, h, "GET", "/v1/campaigns/demo", nil, "")
	if c != 200 || !strings.Contains(string(b), `"fulfilment":{"delivery":true,"address_required":true}`) {
		t.Fatalf("public view: %d %s", c, b)
	}
	if c, _ = doReq(t, h, "PUT", path, map[string]bool{"auto_pack": true}, ""); c != 401 && c != 403 {
		t.Fatalf("anon put: %d", c)
	}
}
