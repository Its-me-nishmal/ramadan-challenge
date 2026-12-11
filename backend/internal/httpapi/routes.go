package httpapi

import (
	"net/http"

	"ramadanchallenge/internal/ports"
)

func (s *Server) routes(mux *http.ServeMux) {
	vol := s.Auth.RequireRole(ports.RoleVolunteer, false, s.authFail)
	adm := s.Auth.RequireRole(ports.RoleMahalAdmin, false, s.authFail)
	sup := s.Auth.RequireRole(ports.RoleSuper, false, s.authFail)
	uid := s.Auth.RequireUID(false, s.authFail)
	// SSE routes: EventSource cannot set headers, so ?access_token= is accepted here only.
	volS := s.Auth.RequireRole(ports.RoleVolunteer, true, s.authFail)
	admS := s.Auth.RequireRole(ports.RoleMahalAdmin, true, s.authFail)
	supS := s.Auth.RequireRole(ports.RoleSuper, true, s.authFail)

	wrap := func(mw func(http.Handler) http.Handler, f http.HandlerFunc) http.Handler { return mw(f) }

	// public
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /v1/healthz", s.healthz)
	mux.HandleFunc("GET /v1/campaigns/{slug}/leaderboard", s.publicLeaderboard)
	mux.HandleFunc("GET /v1/campaigns/{slug}", s.getCampaign)
	mux.HandleFunc("GET /v1/campaigns/{slug}/stream", s.campaignStream)
	mux.HandleFunc("POST /v1/orders", s.rateLimited("orders", s.createOrder))
	mux.HandleFunc("GET /v1/refs/{ref}", s.rateLimited("refs", s.getRef))
	mux.HandleFunc("GET /v1/orders/{id}", s.getOrder)
	mux.HandleFunc("GET /v1/orders/{id}/stream", s.orderStream)
	mux.HandleFunc("POST /v1/webhooks/payu", s.rateLimited("webhook", s.payuWebhook))
	mux.HandleFunc("GET /v1/payu/return", s.payuReturn)
	mux.HandleFunc("POST /v1/payu/return", s.payuReturn)
	mux.HandleFunc("GET /v1/og/v/{file}", s.ogImage)

	// dev payment simulator (ENV!=production && PAYMENT_TEST_MODE=true only; routes absent otherwise)
	if s.devSimulatorOn() {
		mux.HandleFunc("POST /v1/dev/pay/{txnid}", s.rateLimited("devpay", s.devPay))
		mux.HandleFunc("GET "+devPayPage, s.devPayPageHandler)
		mux.HandleFunc("POST "+devPayPage, s.devPayPageHandler)
	}

	// auth
	mux.Handle("GET /v1/auth/me", wrap(uid, s.authMe))
	if !s.Cfg.Production() && s.Cfg.AuthDevBypass {
		mux.HandleFunc("POST /v1/auth/otp/send", s.devOtpSend)
		mux.HandleFunc("POST /v1/auth/otp/verify", s.devOtpVerify)
	}

	// volunteer
	mux.Handle("POST /v1/volunteers/register", wrap(uid, s.registerVolunteer))
	mux.Handle("GET /v1/volunteers/me", wrap(vol, s.volunteerMe))
	mux.Handle("GET /v1/volunteers/stream", wrap(volS, s.volunteerStream))
	mux.Handle("POST /v1/cash-orders", wrap(vol, s.rateLimited("cash", s.cashOrder)))

	// mahal admin
	mux.Handle("GET /v1/admin/campaigns", wrap(adm, s.adminCampaigns))
	mux.Handle("GET /v1/admin/orders", wrap(adm, s.adminOrders))
	mux.Handle("GET /v1/admin/pending", wrap(adm, s.adminPending))
	mux.Handle("POST /v1/admin/orders/{id}/transition", wrap(adm, s.adminTransition))
	mux.Handle("POST /v1/admin/cash/{id}/verify", wrap(adm, s.adminCashVerify))
	mux.Handle("GET /v1/admin/collections", wrap(adm, s.adminCollections))
	mux.Handle("GET /v1/admin/payouts", wrap(adm, s.adminPayouts))
	mux.Handle("GET /v1/admin/payouts/{id}/statement", wrap(adm, s.adminStatement))
	mux.Handle("GET /v1/admin/campaigns/{id}/board", wrap(s.admOrSuper, s.adminBoardGet))
	mux.Handle("PUT /v1/admin/campaigns/{id}/board", wrap(s.admOrSuper, s.adminBoardPut))
	mux.Handle("GET /v1/admin/campaigns/{id}/volunteers", wrap(s.admOrSuper, s.adminListVolunteers))
	mux.Handle("GET /v1/admin/campaigns/{id}/fulfilment", wrap(s.admOrSuper, s.adminFulfilmentGet))
	mux.Handle("PUT /v1/admin/campaigns/{id}/fulfilment", wrap(s.admOrSuper, s.adminFulfilmentPut))
	mux.Handle("GET /v1/admin/campaigns/{id}/page", wrap(s.admOrSuper, s.adminPageGet))
	mux.Handle("PUT /v1/admin/campaigns/{id}/page", wrap(s.admOrSuper, s.adminPagePut))
	mux.Handle("PUT /v1/admin/campaigns/{id}/volunteer-settings", wrap(s.admOrSuper, s.adminSetVolunteerSettings))
	mux.Handle("POST /v1/admin/campaigns/{id}/volunteers", wrap(s.admOrSuper, s.adminAddVolunteer))
	mux.Handle("POST /v1/admin/volunteers/{volId}/status", wrap(s.admOrSuper, s.adminSetVolunteerStatus))
	mux.Handle("GET /v1/admin/campaigns/{id}/products", wrap(s.admOrSuper, s.adminListProducts))
	mux.Handle("POST /v1/admin/campaigns/{id}/products", wrap(s.admOrSuper, s.adminProposeProduct))
	mux.Handle("PUT /v1/admin/products/{id}", wrap(s.admOrSuper, s.adminUpdateProduct))
	mux.Handle("GET /v1/admin/stream", wrap(admS, s.adminStream))

	// super
	mux.Handle("GET /v1/super/mahals", wrap(sup, s.superListMahals))
	mux.Handle("POST /v1/super/mahals", wrap(sup, s.superCreateMahal))
	mux.Handle("PATCH /v1/super/mahals/{id}", wrap(sup, s.superUpdateMahal))
	mux.Handle("GET /v1/super/campaigns", wrap(sup, s.superListCampaigns))
	mux.Handle("POST /v1/super/campaigns", wrap(sup, s.superCreateCampaign))
	mux.Handle("PUT /v1/super/campaigns/{id}", wrap(sup, s.superUpdateCampaign))
	mux.Handle("GET /v1/super/campaigns/{id}/products", wrap(sup, s.superListProducts))
	mux.Handle("POST /v1/super/campaigns/{id}/products", wrap(sup, s.superCreateProduct))
	mux.Handle("PUT /v1/super/products/{id}", wrap(sup, s.superUpdateProduct))
	mux.Handle("GET /v1/super/products/pending", wrap(sup, s.superListPendingProducts))
	mux.Handle("POST /v1/super/products/{id}/approve", wrap(sup, s.superApproveProduct))
	mux.Handle("POST /v1/super/mahals/{id}/approve", wrap(sup, s.superApproveMahal))
	mux.Handle("GET /v1/super/collections", wrap(sup, s.superCollections))
	mux.Handle("GET /v1/super/gst-meter", wrap(sup, s.superGST))
	mux.Handle("GET /v1/super/payouts/preview", wrap(sup, s.superPayoutPreview))
	mux.Handle("POST /v1/super/payouts", wrap(sup, s.superCreatePayout))
	mux.Handle("GET /v1/super/audit", wrap(sup, s.superAudit))
	mux.Handle("GET /v1/super/stream", wrap(supS, s.superStream))

	// web app (single-service deploy): catch-all, lowest priority, only when WEB_DIR is set
	if s.Cfg.WebDir != "" {
		mux.Handle("GET /", s.webApp(s.Cfg.WebDir))
	}
}
