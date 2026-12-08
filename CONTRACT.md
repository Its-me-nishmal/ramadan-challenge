# Ramadan Challenge — Build Contract (v1)

Source of truth for all agents. Product spec: `/Users/aethmacmini/Desktop/Works/docs/ramadan-challenge-SPEC.md` (read it first).
This file freezes interfaces so agents can work in parallel without colliding. Do not change a frozen item without writing the change in your final report.

## 0. Hard rules (every agent)
1. Machine has 8 GB RAM / 8 cores. Run ALL heavy commands through `tools/heavy.sh` (one at a time): `go build`, `go test`, `go vet`, `npm install`, `npm run build`, `vite`. Example: `tools/heavy.sh sh -c 'cd backend && go test ./...'`. Light commands (ls, cat, grep, gofmt) need no lock. If a command hangs more than 3 minutes, kill it and report.
2. Stay inside your owned paths (section 1). Never edit another agent's files. If you need a change there, describe it in your final report.
3. No git commits, no git init, no pushes. No secrets in files. Use `.env.example` only.
4. Never connect to any real database or real PayU. Tests use in-memory fakes. Optional Mongo integration tests must skip unless `RC_TEST_MONGO_URI` is set. Never write to MahalFlow's database (it is read-only, behind `ports.MahalDirectory`).
5. Money is `int64` paise everywhere. No floats for money. Fee = `domain.FeeOf(amount, bps)`.
6. Code, comments, docs: English. UI copy: Malayalam primary + English secondary (i18n keys, `ml` and `en`).
7. Keep final report short: files created, how to run tests, known gaps, any frozen-item change.

## 1. Ownership map
| Path | Owner |
|---|---|
| `backend/internal/domain/**`, `backend/internal/ports/**`, `backend/go.mod` | FROZEN (lead). Agents may fix compile errors only, and must report it |
| `backend/internal/store/**` (Mongo impl + in-memory fake `storetest`), `backend/internal/service/**` (orders, campaigns, payouts, gst meter, state machine) | Agent A |
| `backend/internal/payments/**`, `backend/internal/realtime/**` (SSE hub + HTTP SSE handler), `backend/internal/httpapi/**`, `backend/internal/auth/**`, `backend/internal/config/**`, `backend/cmd/server/**` | Agent B |
| `web/**` except `web/src/routes/{volunteer,admin,super}/**` | Agent C (scaffold, design system, buyer app, poster, PWA, mock server) |
| `web/src/routes/{volunteer,admin,super}/**`, `web/src/features/{offline,admin}/**` | Agent D (wave 2) |

## 2. Stack
Go 1.27 (stdlib `net/http` ServeMux is fine, or Fiber; B decides, keep dependencies minimal), `go.mongodb.org/mongo-driver/v2`, Firebase ID-token verification (copy approach from `/Users/aethmacmini/Desktop/Works/mahal-flow-new/backend-go/internal/gateway/firebaseauth/verifier.go`), PayU hash logic (read `.../gateway/pg/client.go` and `.../api/payu_security.go`, copy the idea, do not import). No Redis.
Web: Vite + React + TypeScript, Tailwind CSS v4 (CSS variables for tokens), Radix primitives (shadcn style), `motion`, TanStack Query + Router, `vite-plugin-pwa` (Workbox), `qrcode`, `html-to-image`. Node 26 / npm 11.

## 3. Env vars (backend)
`PORT` `ENV` (dev|production) `CORS_ORIGINS` `MONGO_URI` `DB_NAME` (default `ramadan_challenge`) `MAHALFLOW_MONGO_URI` (read-only) `MAHALFLOW_DB_NAME` `FIREBASE_PROJECT_ID` `AUTH_DEV_BYPASS` (dev only) `SUPER_ADMIN_UIDS` (comma list) `PG_API_URL` `PG_API_KEY` `PG_SALT` `PG_INFO_API_URL` `PG_RETURN_URL` `PUBLIC_BASE_URL` `CAMPAIGN_STATE_CODE` (default `KL`) `FEE_BPS` (default 500) `GATEWAY_BPS` (default 200) `PAYMENT_TEST_MODE`.
txnid format: `RC-<campaign short>-<ulid-ish>`; must start with `RC-`.

## 4. REST API (all JSON, prefix `/v1`, errors `{ "error": { "code": "...", "message": "..." } }`)
Public
- `GET /campaigns/{slug}` -> `CampaignSnapshot` (campaign, products with `stock_left`, totals, leaderboard top 10, recent sales)
- `POST /orders` body `{campaign_slug, product_id, qty, buyer_name, buyer_phone, pickup_point, volunteer_ref?, show_name?: bool}` header `Idempotency-Key` -> `{order_id, track_token, payu: {action_url, fields:{...}}}` (form-post params for PayU redirect)
- `GET /orders/{id}?t=<track_token>` -> order public view (status, items, pickup point, receipt no)
- `POST /webhooks/payu` -> verifies hash, idempotent per (txnid,event), ignores non-`RC-` txnid with HTTP 200, never leaks details
- `GET /payu/return` (surl/furl landing) -> redirects to web `/o/{order_id}?t=...`
- `GET /og/v/{ref}.png` -> volunteer OG image (simple, can be stubbed with 1200x630 PNG generated in Go `image` pkg)
- `GET /healthz`
Volunteer (Firebase token, role `volunteer`)
- `POST /volunteers/register` `{campaign_slug, name}` -> volunteer (ref_code)
- `GET /volunteers/me` -> profile, stats, rank
- `POST /cash-orders` header `Idempotency-Key` `{product_id, qty, buyer_name, buyer_phone, amount_paise, client_ts}` -> order (status `cash_recorded`)
Mahal admin (role `mahal_admin`, every query scoped to token-derived mahal_id)
- `GET /admin/campaigns`, `GET /admin/orders?campaign_id&status`, `GET /admin/pending?campaign_id` -> `PendingBoard`
- `POST /admin/orders/{id}/transition` `{to}`; `POST /admin/cash/{id}/verify`
- `GET /admin/payouts`, `GET /admin/payouts/{id}/statement` (HTML or PDF-ready HTML)
Super (role `super`)
- campaign/product CRUD, `POST /super/mahals/{id}/approve`, `GET /super/gst-meter`, `POST /super/payouts` `{mahal_id, campaign_id, utr, order_ids[]}`, `GET /super/audit`

Auth: `Authorization: Bearer <Firebase ID token>`. Role resolution: super via `SUPER_ADMIN_UIDS`; mahal admin via `ports.MahalDirectory.ResolveAdmin`; volunteer via `VolunteerRepo.ByFirebaseUID`. Dev bypass only when `ENV!=production && AUTH_DEV_BYPASS=true`: headers `X-Dev-Role`, `X-Dev-Mahal`, `X-Dev-Volunteer`, `X-Dev-UID`.

## 5. SSE ("magic" layer) — frozen
Endpoints (GET, `text/event-stream`):
- `/v1/campaigns/{slug}/stream` (public)
- `/v1/orders/{id}/stream?t=<track_token>` (buyer tracking; server closes after terminal status)
- `/v1/volunteers/stream` (volunteer auth; token via `Authorization` header OR `?access_token=` because EventSource cannot set headers)
- `/v1/admin/stream` (mahal admin; same token rule)
- `/v1/super/stream` (super; same token rule)
Wire format: `id: <int64 monotonic per scope>` `event: <type>` `data: <json>`; first line `retry: 2000`; comment heartbeat `: ping` every 15 s; headers `Cache-Control: no-cache, no-transform`, `X-Accel-Buffering: no`; support `Last-Event-ID` replay from a per-scope ring buffer (256 events); on replay gap send a fresh `snapshot`. Slow consumers are dropped, never block publishers. Flush after every event. Context cancel unsubscribes.
Scopes: `camp:<id>`, `order:<id>`, `vol:<id>`, `admin:<mahalID>`, `super`.

Event types and `data` shapes:
- camp: `snapshot {total_paise, packs_sold, goal_qty, products:[{id,name_ml,name_en,price_paise,stock_left}], leaderboard:[{rank,name,packs}], recent:[sale]}`; `total {total_paise, packs_sold, delta_paise}`; `sale {first_name|null, qty, product_id, area|null, at}` (name only if buyer `show_name`; otherwise null -> UI says "Someone"); `stock {product_id, stock_left}`; `leaderboard {rows:[...]}`; `milestone {kind:"percent"|"packs", value}` fired once at 25/50/75/100 % of goal.
- order: `status {status, at}` for each transition; `receipt {number, url}` when issued.
- volunteer: `my_sale {order_id, qty, amount_paise}`; `rank {rank, delta}`; `cash_state {id, state}`.
- admin: `pending_counts {payment_initiated, paid_not_packed, ready_not_collected, cash_to_verify, payout_pending}`; `order {order}`; `alert {kind, message}`.
- super: `gst_meter {fy, total_paise, threshold_paise, pct, level:"ok"|"warn"|"danger"}`; `campaign_totals {campaign_id, total_paise}`.
Producers: services publish via `ports.Hub.Publish(scope, type, data)` after the DB write succeeds. Counters are in-memory caches rebuilt from the ledger on boot.

## 6. Order state machine (service-enforced, compare-and-set in store)
online: `created -> payment_initiated -> paid -> packed -> ready -> collected|delivered`; failure: `payment_initiated -> payment_failed`; `created|payment_initiated -> cancelled`; `paid.. -> refund_pending -> refunded`; any paid state -> `disputed` on dispute event.
cash: `cash_recorded -> cash_verified -> packed -> ready -> collected|delivered`.
Only `OrderService.OnPayment` may move online orders to `paid`/`payment_failed`/`refunded`/`disputed`. Stock is reserved at order create and released on `payment_failed|cancelled|refunded`. Ledger rows (paise): `sale(+price)` on paid/cash_verified, `gateway_fee(-FeeOf(price,GATEWAY_BPS))` for online only, `our_fee(+FeeOf(price,FEE_BPS))` recorded at payout eligibility, `refund(-price)`, `supplier_payout(-(price-fee))` when a payout is created. GST meter sums FY (Apr-Mar, IST) `sale` entries; thresholds 3,000,000 / 3,700,000 / 4,000,000 rupees as warn/danger/limit.

## 7. Magic checklist (UI must use SSE for all of these)
Live odometer total; "someone just bought" ticker; stock countdown and "last few left" chip; milestone celebration (restrained); buyer order-tracking page that flips status live and shows success the instant the webhook lands (no manual refresh); volunteer live sales and rank change toasts; admin pending board counts and rows updating live with subtle row highlight; super GST meter live. All animation respects `prefers-reduced-motion`. Poster generator offline-capable.

## 8. Definition of done per agent
- A: `go vet` clean, service tests green (table tests for state machine, fees rounding, stock reservation, idempotency, payout math) using fakes; Mongo store compiles with indexes created in `EnsureIndexes`.
- B: `go vet` clean; SSE hub tests (fan-out, replay, slow-consumer drop, cancel) with `-race`; webhook tests (hash ok/bad, replay, non-RC txnid -> 200 ignored); httptest e2e: create order -> simulate PayU success webhook -> SSE client receives `status` + `total`; `cmd/server` builds; `.env.example` written at `backend/.env.example`.
- C: `npm run build` passes; mock server `web/mock/server.mjs` (plain Node, no deps beyond stdlib) implements every public + SSE endpoint above with fake data and simulated live sales so the UI demos without the backend; buyer flow, poster generator, PWA manifest + service worker, i18n ml/en, Lighthouse-minded (code-split routes).

## Integration changes (Agent E)
All additive; frozen `domain` structs untouched. Details in `backend/README.md`.
1. `GET /v1/refs/{ref}` (public, rate limited, case-insensitive) -> `{campaign_slug, volunteer_name}`; 404 for unknown ref or draft campaign.
2. `GET /v1/campaigns/{slug}` now returns flat `total_paise, packs_sold, goal_qty, products, leaderboard, recent` plus
   `campaign: {id, mahal_id, mahal_name (MahalDirectory, cached 10 min), slug, title_ml, title_en, state_code, goal_qty, starts_at?, ends_at?, status,
   pickup_points: [{id,name_ml,name_en}], refund_note_ml, refund_note_en, created_at, updated_at}`.
   Storage stays `[]string`; id = the stored string (send it as `pickup_point` to `POST /orders`); `"ml | en"` strings are split, plain strings fill both.
3. `GET /v1/orders/{id}?t=` adds `items:[{product_id,name_ml,name_en,qty,price_paise}]`, `campaign_slug`, `receipt_url` (when issued), reserved `pickup_at`;
   `pickup_point` is the English display name. Still no phone.
4. Dev only (`ENV!=production`): SSE routes accept `?dev_role=&dev_mahal=&dev_volunteer=&dev_uid=` like the `X-Dev-*` headers when `AUTH_DEV_BYPASS=true`.
5. Dev only (`ENV!=production && PAYMENT_TEST_MODE=true`): `POST /v1/dev/pay/{txnid}` `{outcome: success|failed}` (same path as the webhook), `GET|POST /v1/dev/pay-page`
   (stand-in for PayU hosted page; `POST /orders` returns it as `payu.action_url` in this mode).
6. Dev boot with `ENV=dev` and empty `MONGO_URI`: in-memory store auto-seeded (`internal/devseed`): campaign `demo`, volunteers `shihab|fathima|rashid`.
7. New port extension `ports.EventForgetter` (`ports_ext_e.go`), implemented by the Mongo and in-memory payment repos: transient `OnPayment` failures un-mark the event so gateway retries are processed.
8. Behaviour fixes: concurrent duplicate `POST /orders` waits for the winner's payment row instead of answering 404; state-gate error no longer echoes the configured state code; `MaxHeaderBytes` 32 KB.

## Leaderboard v2 (frozen)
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

