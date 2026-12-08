# Ramadan Challenge web (buyer app, design system, mock API)

## Demo in 2 commands (no backend needed)
```
cd web && npm install
npm run dev:mock      # mock API on :4010 + Vite on :5173 (proxies /v1 and /mock)
```
Open http://localhost:5173/c/demo (also `/v/shihab`, `/poster`). Buy a pack, press "Pay success" on the mock PayU page; the order page flips Paid -> Packed -> Ready live. Mock total/ticker/stock/leaderboard/milestones move every 2-5 s.
`npm run mock` starts only the mock (`MOCK_PORT`, default 4010). `VITE_API_TARGET` points the Vite proxy at the real Go backend (default `http://localhost:8080`; `npm run dev`).

## Demo against the real Go backend (no DB, no PayU)
```
cd backend && ENV=dev PAYMENT_TEST_MODE=true AUTH_DEV_BYPASS=true go run ./cmd/server   # :8080, in-memory, seeded (slug demo, refs shihab/fathima/rashid)
cd web && npm run dev                                                                    # :5173, proxies /v1 to :8080
node web/scripts/e2e-smoke.mjs                                                           # HTTP+SSE smoke (backend must be running)
```
The checkout form-posts to the backend's dev pay page (`/v1/dev/pay-page`); press "Pay success" to flip the order live.

## Scripts
`dev`, `dev:mock`, `mock`, `build` (tsc strict + vite + PWA), `preview`, `typecheck`, `icons` (regenerates PNG icons).
Heavy commands on the shared 8 GB box: `tools/heavy.sh sh -c 'cd web && npm run build'`.

## Layout
- `src/styles/tokens.css` OKLCH design tokens (light/dark/manual toggle); `index.css` Tailwind v4 theme mapping.
- `src/ui/` shared components (see `src/ui/README.md`), `src/lib/` api, sse, i18n, theme, format.
- `src/features/{buyer,poster,pwa}`, `src/routes/*` (routes/{volunteer,admin,super} are placeholders for Agent D), `src/router.tsx` (TanStack code-based, lazy routes).
- `mock/server.mjs` zero-dep mock of public endpoints + SSE + `/mock/payu` hosted page.

## Env
`VITE_API_BASE` (default same origin), `VITE_DEFAULT_SLUG` (default `demo`).

## Contract additions (implemented by the backend, see CONTRACT.md "Integration changes")
`GET /v1/refs/{ref}` -> `{campaign_slug, volunteer_name}` (public) so `/v/:ref` can resolve its campaign; client falls back to `?c=<slug>`.
Campaign snapshot is read flat (`total_paise, packs_sold, goal_qty, products, leaderboard, recent`) with `campaign` object; a nested `totals` object is also tolerated.
Optional order view fields used: `campaign_slug`, `pickup_at`, `receipt_no`, `receipt_url`, `items[].name_ml/name_en`.
