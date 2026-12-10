package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/config"
	"ramadanchallenge/internal/devseed"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/realtime"
	"ramadanchallenge/internal/service"
	"ramadanchallenge/internal/store/storetest"
)

func newPhoneTestServer(t *testing.T) http.Handler {
	t.Helper()
	st := storetest.New()
	if err := devseed.Seed(context.Background(), st, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Env:              "dev",
		AuthDevBypass:    true,
		SuperAdminPhones: []string{"9000000000"},
		CORSOrigins:      []string{"http://localhost:5173"},
		PublicBaseURL:    "http://localhost:5173",
		StateCode:        "KL",
		FeeBPS:           500,
		GatewayBPS:       200,
		PaymentTest:      true,
	}
	hub := realtime.NewHub(realtime.Options{})
	gw := payments.NewPayU(payments.Config{Key: "k", Salt: "s", ReturnURL: "/r", TestMode: true})
	svc := service.New(st, hub, gw, service.SystemClock{}, service.Config{
		FeeBPS: cfg.FeeBPS, GatewayBPS: cfg.GatewayBPS, StateCode: cfg.StateCode,
		TrackSecret: []byte("test-secret-012345"), PublicBaseURL: cfg.PublicBaseURL,
	})
	if err := svc.Campaigns.RebuildCaches(context.Background()); err != nil {
		t.Fatal(err)
	}
	authn := auth.NewAuthenticator(nil, nil, st.Mahals.(auth.AdminPhoneResolver), st.Volunteers, false, true).
		WithSuperPhones(cfg.SuperAdminPhones)
	return New(Deps{
		Cfg: cfg, Store: *st, Orders: svc.Orders, Campaigns: svc.Campaigns,
		Payouts: svc.Payouts, GST: svc.GST, Hub: hub, Gateway: gw, Auth: authn,
	})
}

func doReq(t *testing.T, h http.Handler, method, path string, body any, phone string) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if phone != "" {
		req.Header.Set("X-Dev-Phone", phone)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func TestPhoneAuthOTPAndMe(t *testing.T) {
	h := newPhoneTestServer(t)

	// OTP send + verify
	code, b := doReq(t, h, "POST", "/v1/auth/otp/send", map[string]string{"phone": "9876543210"}, "")
	if code != 200 {
		t.Fatalf("otp send: %d %s", code, b)
	}
	var sendRes struct {
		OK     bool   `json:"ok"`
		DevOTP string `json:"dev_otp"`
	}
	_ = json.Unmarshal(b, &sendRes)
	if !sendRes.OK || sendRes.DevOTP != "123456" {
		t.Fatalf("otp send body: %s", b)
	}

	// Wrong OTP rejected
	if c, _ := doReq(t, h, "POST", "/v1/auth/otp/verify", map[string]string{"phone": "9876543210", "otp": "000000"}, ""); c != 401 {
		t.Fatalf("wrong otp want 401, got %d", c)
	}

	// Verify admin phone
	code, b = doReq(t, h, "POST", "/v1/auth/otp/verify", map[string]string{"phone": "+91 9876543210", "otp": "123456"}, "")
	if code != 200 {
		t.Fatalf("otp verify: %d %s", code, b)
	}
	var verRes struct {
		OK      bool   `json:"ok"`
		Phone   string `json:"phone"`
		Role    string `json:"role"`
		MahalID string `json:"mahal_id"`
	}
	_ = json.Unmarshal(b, &verRes)
	if !verRes.OK || verRes.Phone != "9876543210" || verRes.Role != "mahal_admin" || verRes.MahalID != devseed.MahalID {
		t.Fatalf("verify admin: %+v", verRes)
	}

	// /v1/auth/me for super, admin, volunteer, and unknown phone
	cases := []struct {
		phone    string
		wantRole string
	}{
		{"9000000000", "super"},
		{"9876543210", "mahal_admin"},
		{"9876543211", "volunteer"},
		{"9111111111", "public"},
	}
	for _, tc := range cases {
		c, body := doReq(t, h, "GET", "/v1/auth/me", nil, tc.phone)
		if c != 200 {
			t.Fatalf("me %s: %d %s", tc.phone, c, body)
		}
		var me authMeResp
		_ = json.Unmarshal(body, &me)
		if me.Role != tc.wantRole {
			t.Fatalf("me %s: got role %q want %q (%s)", tc.phone, me.Role, tc.wantRole, body)
		}
	}
}

func TestSuperMahalsCRUD(t *testing.T) {
	h := newPhoneTestServer(t)

	// List mahals
	c, b := doReq(t, h, "GET", "/v1/super/mahals", nil, "9000000000")
	if c != 200 {
		t.Fatalf("list mahals: %d %s", c, b)
	}
	var listRes struct {
		Mahals []domain.MahalRef `json:"mahals"`
	}
	_ = json.Unmarshal(b, &listRes)
	if len(listRes.Mahals) != 1 || listRes.Mahals[0].ID != devseed.MahalID {
		t.Fatalf("unexpected mahals: %+v", listRes.Mahals)
	}

	// Create mahal + bind admin phone
	c, b = doReq(t, h, "POST", "/v1/super/mahals", map[string]string{
		"name": "Baitul Noor", "city": "Malappuram", "state": "KL",
		"admin_phone": "9555555555", "admin_name": "Kareem",
	}, "9000000000")
	if c != 201 {
		t.Fatalf("create mahal: %d %s", c, b)
	}
	var created domain.MahalRef
	_ = json.Unmarshal(b, &created)
	if created.ID == "" || created.AdminPhone != "9555555555" || !created.Approved {
		t.Fatalf("created mahal: %+v", created)
	}

	// New admin phone logs in as mahal_admin for created mahal
	c, b = doReq(t, h, "GET", "/v1/auth/me", nil, "9555555555")
	var me authMeResp
	_ = json.Unmarshal(b, &me)
	if c != 200 || me.Role != "mahal_admin" || me.MahalID != created.ID {
		t.Fatalf("new mahal admin me: %d %+v", c, me)
	}

	// Update admin phone via PATCH
	c, b = doReq(t, h, "PATCH", "/v1/super/mahals/"+created.ID, map[string]any{
		"admin_phone": "9666666666", "admin_name": "Kareem Updated",
	}, "9000000000")
	if c != 200 {
		t.Fatalf("patch mahal: %d %s", c, b)
	}
	// Old phone no longer admin, new phone is admin
	_, bOld := doReq(t, h, "GET", "/v1/auth/me", nil, "9555555555")
	var meOld authMeResp
	_ = json.Unmarshal(bOld, &meOld)
	if meOld.Role != "public" {
		t.Fatalf("old phone should be public, got %+v", meOld)
	}
	_, bNew := doReq(t, h, "GET", "/v1/auth/me", nil, "9666666666")
	var meNew authMeResp
	_ = json.Unmarshal(bNew, &meNew)
	if meNew.Role != "mahal_admin" || meNew.MahalID != created.ID {
		t.Fatalf("new phone should be mahal_admin, got %+v", meNew)
	}
}

func TestVolunteerRegistrationAndApproval(t *testing.T) {
	h := newPhoneTestServer(t)

	// Public campaign exposes volunteer_reg_open=true
	c, b := doReq(t, h, "GET", "/v1/campaigns/demo", nil, "")
	if c != 200 {
		t.Fatalf("get campaign: %d %s", c, b)
	}
	var snap struct {
		Campaign struct {
			VolunteerRegOpen bool `json:"volunteer_reg_open"`
		} `json:"campaign"`
	}
	_ = json.Unmarshal(b, &snap)
	if !snap.Campaign.VolunteerRegOpen {
		t.Fatal("expected volunteer_reg_open=true in devseed")
	}

	// Register new volunteer -> pending
	c, b = doReq(t, h, "POST", "/v1/volunteers/register", map[string]string{
		"campaign_slug": "demo", "name": "Amina",
	}, "9777777777")
	if c != 201 {
		t.Fatalf("register: %d %s", c, b)
	}
	var regVol domain.Volunteer
	_ = json.Unmarshal(b, &regVol)
	if regVol.Status != "pending" {
		t.Fatalf("expected pending, got %q", regVol.Status)
	}

	// GET /v1/volunteers/me returns 200 with pending status
	c, b = doReq(t, h, "GET", "/v1/volunteers/me", nil, "9777777777")
	if c != 200 {
		t.Fatalf("vol me pending: %d %s", c, b)
	}
	var meRes volunteerMeResp
	_ = json.Unmarshal(b, &meRes)
	if meRes.CampaignSlug != "demo" {
		t.Fatalf("expected campaign_slug demo, got %q", meRes.CampaignSlug)
	}
	if meRes.Volunteer == nil || meRes.Volunteer.Status != "pending" {
		t.Fatalf("expected volunteer status pending, got %+v", meRes.Volunteer)
	}

	// Admin lists volunteers
	c, b = doReq(t, h, "GET", "/v1/admin/campaigns/camp-demo/volunteers", nil, "9876543210")
	if c != 200 {
		t.Fatalf("admin list volunteers: %d %s", c, b)
	}
	var adminVols struct {
		Settings   adminVolunteerSettings `json:"settings"`
		Volunteers []adminVolunteerView   `json:"volunteers"`
	}
	_ = json.Unmarshal(b, &adminVols)
	if !adminVols.Settings.VolunteerRegOpen || adminVols.Settings.AutoApproveVolunteers || len(adminVols.Volunteers) != 4 {
		t.Fatalf("admin vols: %+v", adminVols)
	}

	// Admin approves pending volunteer
	c, b = doReq(t, h, "POST", "/v1/admin/volunteers/"+regVol.ID+"/status", map[string]string{"status": "active"}, "9876543210")
	if c != 200 {
		t.Fatalf("approve vol: %d %s", c, b)
	}
	var approved domain.Volunteer
	_ = json.Unmarshal(b, &approved)
	if approved.Status != "active" {
		t.Fatalf("expected active, got %q", approved.Status)
	}

	// Admin adds volunteer directly -> active
	c, b = doReq(t, h, "POST", "/v1/admin/campaigns/camp-demo/volunteers", map[string]string{
		"name": "Direct Vol", "phone": "9888888888",
	}, "9876543210")
	if c != 201 {
		t.Fatalf("admin add vol: %d %s", c, b)
	}
	var direct domain.Volunteer
	_ = json.Unmarshal(b, &direct)
	if direct.Status != "active" || direct.Phone != "9888888888" {
		t.Fatalf("direct vol: %+v", direct)
	}

	// Admin closes volunteer registration
	c, b = doReq(t, h, "PUT", "/v1/admin/campaigns/camp-demo/volunteer-settings", map[string]bool{
		"volunteer_reg_open": false, "auto_approve_volunteers": true,
	}, "9876543210")
	if c != 200 {
		t.Fatalf("put settings: %d %s", c, b)
	}

	// Registration now returns 403 reg_closed
	c, b = doReq(t, h, "POST", "/v1/volunteers/register", map[string]string{
		"campaign_slug": "demo", "name": "Blocked",
	}, "9444444444")
	if c != 403 {
		t.Fatalf("expected 403 reg_closed, got %d %s", c, b)
	}
}
