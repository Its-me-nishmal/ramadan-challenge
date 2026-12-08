# Ramadan Challenge backend (Go)

Stdlib `net/http` REST + SSE API. Mongo in production, in-memory store in dev. Contract: `../CONTRACT.md`.

## Run (dev, no database, no PayU, no Firebase)
```
cd backend
ENV=dev PORT=8080 PAYMENT_TEST_MODE=true AUTH_DEV_BYPASS=true go run ./cmd/server
# another terminal
cd web && npm run dev          # Vite on :5173, proxies /v1 and /healthz to http://localhost:8080
```
With `ENV=dev` and `MONGO_URI` empty the server uses the in-memory store (lost on exit) and seeds it at boot:
mahal `demo-mahal` ("Al-Noor Mahal Committee, Kozhikode"), live campaign slug `demo` (KL, goal 1000, 3 pickup points),
products `prod-demo-5` (Rs 500, stock 400) and `prod-demo-10` (Rs 1000, stock 200), volunteers with ref codes
`shihab`, `fathima`, `rashid` (ids `vol-shihab`, ...). Open http://localhost:5173/c/demo and `/v/shihab`.
Buy a pack: the web app form-POSTs to `/v1/dev/pay-page` (stand-in for PayU hosted page), press "Pay success", the order page flips live.
`PG_API_KEY`/`PG_SALT` default to throwaway dev values in simulator mode; `PG_RETURN_URL` defaults to `/v1/payu/return`.

Dev identities (only when `ENV!=production && AUTH_DEV_BYPASS=true`): headers `X-Dev-Role` (volunteer|mahal_admin|super),
`X-Dev-Volunteer: vol-shihab`, `X-Dev-Mahal: demo-mahal`, `X-Dev-UID`. SSE routes (`/v1/volunteers|admin|super/stream`) also accept
`?dev_role=&dev_mahal=&dev_volunteer=&dev_uid=` because EventSource cannot set headers. Both are dead in production
(the authenticator forces bypass off, config refuses `AUTH_DEV_BYPASS=true` in production).

### Dev payment simulator
Exposed only when `ENV!=production && PAYMENT_TEST_MODE=true` (routes do not exist otherwise).
`POST /v1/dev/pay/{txnid}` body `{"outcome":"success"|"failed"}` builds a correctly hashed PayU webhook form and runs it through
`payments.Webhook.Handle`, the same code path as `POST /v1/webhooks/payu`. Idempotent per txnid+outcome.
`txnid` is in the `POST /v1/orders` response at `payu.fields.txnid`.
```
curl -s localhost:8080/v1/dev/pay/RC-DEMO-XXXX -d '{"outcome":"success"}' -H 'Content-Type: application/json'
```

## Env
See `.env.example` (every variable commented). Production requires: `MONGO_URI`, `FIREBASE_PROJECT_ID`, `PG_API_KEY`, `PG_SALT`,
`PG_RETURN_URL`, `MAHALFLOW_MONGO_URI`/`MAHALFLOW_DB_NAME`, `TRACK_SECRET`, `PUBLIC_BASE_URL`, `CORS_ORIGINS`; `AUTH_DEV_BYPASS` and
`PAYMENT_TEST_MODE` must be false. `TRUST_PROXY=true` only behind a reverse proxy that appends to `X-Forwarded-For`
(the right-most entry is used for rate limiting).

## Tests
Heavy commands go through the shared lock:
```
tools/heavy.sh sh -c 'cd backend && go vet ./... && go test -race -count=1 ./...'
node web/scripts/e2e-smoke.mjs        # needs the dev server above running; HTTP+SSE level, no browser
```
Mongo integration tests skip unless `RC_TEST_MONGO_URI` is set. Never point it at a shared database.

Layout: `internal/domain` + `internal/ports` (frozen), `internal/service` (orders, campaigns, payouts, GST), `internal/store/{mongo,storetest}`,
`internal/payments` (PayU hash, webhook, reconcile, simulator form), `internal/realtime` (SSE hub), `internal/httpapi`, `internal/auth`,
`internal/devseed` (dev data), `cmd/server`.

## Endpoints (prefix `/v1`, errors `{error:{code,message}}`)
Public: `GET /campaigns/{slug}` (+`/stream`), `GET /refs/{ref}`, `POST /orders` (Idempotency-Key), `GET /orders/{id}?t=` (+`/stream`),
`POST /webhooks/payu`, `GET|POST /payu/return`, `GET /og/v/{ref}.png`, `GET /healthz`.
Volunteer: `POST /volunteers/register`, `GET /volunteers/me`, `GET /volunteers/stream`, `POST /cash-orders`.
Mahal admin (tenant = token mahal): `GET /admin/{campaigns,orders,pending,payouts,payouts/{id}/statement,stream}`,
`POST /admin/orders/{id}/transition`, `POST /admin/cash/{id}/verify` (id = cash entry id).
Super: `/super/campaigns`, `/super/campaigns/{id}/products`, `/super/products/{id}`, `POST /super/mahals/{id}/approve`, `GET /super/gst-meter`,
`GET /super/payouts/preview`, `POST /super/payouts`, `GET /super/audit`, `GET /super/stream`.
Dev only: `POST /dev/pay/{txnid}`, `GET|POST /dev/pay-page`.

## Hardening notes (what is enforced and tested, `internal/httpapi/integration_test.go`)
- Tenant isolation on every `/admin` route (orders, campaigns, pending, transition, cash verify, payouts, statement, SSE scope); volunteer idempotency keys are namespaced per volunteer.
- Concurrent duplicate `POST /orders` and `/cash-orders` collapse to one order and one stock reservation; no oversell under 40 concurrent buyers; receipt numbers unique.
- Webhook: hash verified, per-(txnid,event) idempotent, amount mismatch ignored with 200, late failure cannot undo paid, bare status codes only.
  A transient processing failure un-marks the event (`ports.EventForgetter`) so PayU's retry is processed instead of swallowed.
- Rate limiter keys on the socket peer unless `TRUST_PROXY`; logs never contain query strings (SSE `access_token`, `dev_*`, track token).
- Body limits: JSON 64 KB, webhook 256 KB, headers 32 KB. Unknown errors are logged and answered `internal`; decoder text and config values are not echoed.
- GST financial year uses fixed IST (Apr 1 00:00 IST boundary tested). Hub scopes are reclaimed by `RunGC`; clients cannot create scopes (stream routes validate the slug / track token / role first).

## Leaderboard v2
Rows are always `{rank,name,packs}` (no money, no phones). Four boards, top 10 each:
`leaderboard` (volunteers all-time), `leaderboard_today`, `top_buyers`, `top_buyers_today`.

- **Settings** on `domain.Campaign.Board` (`BoardSettings`, bson `board`): `enabled` (default true), `show_volunteers` (default true), `show_buyers` (default false; devseed demo = true), `hidden_volunteers` (ids, admin-only). Stored inverted (`Disabled`, `HideVolunteers`) so old documents without `board` stay enabled with volunteers shown. Public campaign JSON exposes only `board:{enabled,show_volunteers,show_buyers}`.
- **Filtering**: board disabled => all four arrays empty; `show_volunteers=false` => volunteer arrays empty; `show_buyers=false` => buyer arrays empty; hidden volunteers are excluded and ranks recomputed. Buyer boards count only orders with `buyer.show_name=true`, grouped by buyer phone, display first name only.
- **"Today"** = IST (UTC+05:30) calendar day of the order's `created_at` (stable, so a refund always decrements the same bucket the sale incremented). Lazy rollover on every read/apply (stale today is never served) plus `CampaignSvc.RunRollover` (started in `cmd/server`) republishing at 00:00 IST.
- **Snapshot** `GET /v1/campaigns/{slug}` and SSE `snapshot` event add `leaderboard_today`, `top_buyers`, `top_buyers_today`; `leaderboard` honours the settings.
- **SSE** `leaderboard` event data: `{rows, today_rows, buyers, buyers_today}`; published on every sold/refund change, on settings change and at IST midnight.
- **Admin API** (mahal admin for own campaign, super for any, else 403; unknown campaign 404):
  - `GET /v1/admin/campaigns/{id}/board` -> `{settings:{enabled,show_volunteers,show_buyers,hidden_volunteer_ids}, volunteers:[{id,name,packs,packs_today,hidden}], buyers:[{name,packs,packs_today,shown}]}`. Unfiltered; buyers include `show_name=false` ones (`shown:false`), name is first name only, never phone. Volunteers list includes registered volunteers with 0 packs.
  - `PUT` same path, body `{enabled,show_volunteers,show_buyers,hidden_volunteer_ids}` (all three booleans required, else 400; ids must belong to the campaign, else 400) -> updated settings object (same shape as `settings`). Audit log `campaign.board.update` with before/after; republishes `leaderboard`.
- **Code**: `internal/service/board.go`, `internal/httpapi/board.go`, `internal/ports/ports_ext_board.go` (`BoardService`, `BoardAgg`). Store aggregates `BuyerTotals` / `VolunteerPacks` on the orders repo (fake + Mongo, shared contract `storetest.BoardContract`; Mongo run needs `RC_TEST_MONGO_URI`).
- **Efficiency**: caches (`campCache`) hold per-volunteer and per-buyer counters, updated incrementally on sale/refund and rebuilt on boot by `RebuildCaches` (all-time + today + buyers). Mongo aggregations run only on boot/rebuild: `$match {campaign_id, status in SoldStatuses[, created_at >= IST day start]}` hits the existing `orders{campaign_id,status}` index, then `$group` by `buyer.phone` (+show_name). No new index; add `{campaign_id,status,created_at}` only if campaigns grow past ~100k orders.

## Known gaps
- In-memory store (`storetest`) has no transaction rollback: a crash mid-`OnPayment` can leave partial state. Mongo `RunTx` is transactional (needs a replica set).
- `pickup_at` in the public order view is reserved and never set (no source field yet).
- Pickup points are stored as strings; `"Malayalam | English"` is split for display, plain strings are used for both languages. The point id is the stored string.
- Refund notes are constants in `internal/httpapi/views.go`, not per campaign.
- Campaign SSE `snapshot` carries totals/products/leaderboard/recent but not the `campaign` object (client keeps the one from the REST snapshot).
- `GET /refs/{ref}` returns the volunteer's display name as registered (public by design: it is on their share link).
- Admin routes answer 403 (not 404) for another tenant's campaign/order ids (ids are 128-bit random, so no enumeration risk in practice).
- Real PayU, Firebase and MahalFlow paths are untested here (no network/secrets by rule).
