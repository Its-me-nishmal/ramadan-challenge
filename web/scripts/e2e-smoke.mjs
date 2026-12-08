#!/usr/bin/env node
// HTTP + SSE level end-to-end smoke test against a RUNNING backend (this script starts nothing).
//
//   cd backend && ENV=dev PAYMENT_TEST_MODE=true AUTH_DEV_BYPASS=true go run ./cmd/server   # :8080, in-memory + seeded
//   node web/scripts/e2e-smoke.mjs
//
// Env: API_BASE (default http://localhost:8080), SLUG (demo), REF (shihab), VOLUNTEER_ID (vol-shihab),
//      WEB_BASE (optional, e.g. http://localhost:5173 -> also checks the Vite proxy path).
// No browser needed: it exercises exactly the endpoints the buyer app and volunteer app use.
import { randomUUID } from 'node:crypto'

const API = (process.env.API_BASE ?? 'http://localhost:8080').replace(/\/$/, '')
const SLUG = process.env.SLUG ?? 'demo'
const REF = process.env.REF ?? 'shihab'
const VOL = process.env.VOLUNTEER_ID ?? 'vol-shihab'
const WEB = process.env.WEB_BASE?.replace(/\/$/, '')
const TIMEOUT_MS = 10_000

let failed = 0
const ok = (cond, msg) => { if (cond) console.log(`  ok   ${msg}`); else { failed++; console.error(`  FAIL ${msg}`) } }
const step = (s) => console.log(`\n# ${s}`)
const die = (m) => { console.error(`\nABORT: ${m}`); process.exit(1) }

async function json(path, init = {}) {
  const res = await fetch(API + path, init)
  const text = await res.text()
  let body; try { body = JSON.parse(text) } catch { body = text }
  return { status: res.status, body }
}

/** Minimal SSE client: collects {event, data} frames until aborted. */
function sse(path) {
  const ac = new AbortController()
  const events = []
  const waiters = []
  const done = (async () => {
    const res = await fetch(API + path, { signal: ac.signal, headers: { Accept: 'text/event-stream' } })
    if (res.status !== 200) die(`SSE ${path} -> HTTP ${res.status}`)
    const dec = new TextDecoder(); let buf = ''
    for await (const chunk of res.body) {
      buf += dec.decode(chunk, { stream: true })
      let i
      while ((i = buf.indexOf('\n\n')) >= 0) {
        const raw = buf.slice(0, i); buf = buf.slice(i + 2)
        const f = { event: 'message', data: '' }
        for (const l of raw.split('\n')) {
          if (l.startsWith('event: ')) f.event = l.slice(7)
          else if (l.startsWith('data: ')) f.data += l.slice(6)
        }
        if (!f.data) continue
        try { f.data = JSON.parse(f.data) } catch { /* keep string */ }
        events.push(f)
        for (const w of [...waiters]) w()
      }
    }
  })().catch((e) => { if (e.name !== 'AbortError') console.error('sse error', e.message) })
  return {
    events,
    close: () => ac.abort(),
    done,
    /** resolves with the first event (already seen or future) matching pred */
    waitFor(pred, label) {
      return new Promise((resolve, reject) => {
        const check = () => { const f = events.find(pred); if (f) { clear(); resolve(f); return true } return false }
        const t = setTimeout(() => { clear(); reject(new Error(`timeout waiting for ${label}`)) }, TIMEOUT_MS)
        const w = () => check()
        const clear = () => { clearTimeout(t); const i = waiters.indexOf(w); if (i >= 0) waiters.splice(i, 1) }
        waiters.push(w); check()
      })
    },
  }
}

try {
  step('health')
  const h = await fetch(API + '/healthz').catch(() => null)
  if (!h || h.status !== 200) die(`backend not reachable at ${API}. Start it first (see header of this file).`)
  ok(true, `healthz ${API}`)

  step('campaign snapshot')
  const snap = await json(`/v1/campaigns/${SLUG}`)
  ok(snap.status === 200, 'GET /v1/campaigns/:slug -> 200')
  const camp = snap.body.campaign
  ok(camp && camp.mahal_name && camp.slug === SLUG, `campaign.mahal_name = "${camp?.mahal_name}"`)
  ok(Array.isArray(camp?.pickup_points) && camp.pickup_points.length > 0 && camp.pickup_points[0].id, 'pickup_points [{id,name_ml,name_en}]')
  ok(camp?.refund_note_en && camp?.refund_note_ml, 'refund notes present')
  ok(typeof snap.body.total_paise === 'number' && Array.isArray(snap.body.products) && snap.body.products.length > 0, 'flat totals + products')
  ok(['leaderboard', 'leaderboard_today', 'top_buyers', 'top_buyers_today'].every((k) => Array.isArray(snap.body[k])), 'leaderboards v2 arrays present')
  ok(camp?.board && typeof camp.board.enabled === 'boolean', 'campaign.board flags')
  {
    const adm = { 'X-Dev-Role': 'mahal_admin', 'X-Dev-Mahal': process.env.MAHAL_ID ?? camp?.mahal_id ?? '', 'X-Dev-UID': 'smoke-admin' }
    const b = await json(`/v1/admin/campaigns/${camp?.id}/board`, { headers: adm })
    if (b.status === 200) {
      ok(b.body.settings && Array.isArray(b.body.volunteers) && Array.isArray(b.body.buyers), 'GET admin board shape')
      const put = await json(`/v1/admin/campaigns/${camp.id}/board`, { method: 'PUT', headers: { ...adm, 'Content-Type': 'application/json' }, body: JSON.stringify(b.body.settings) })
      ok(put.status === 200 || put.status === 204, `PUT admin board (same settings) -> ${put.status}`)
    } else console.log(`  skip admin board (HTTP ${b.status}; needs dev auth bypass)`)
  }
  const product = snap.body.products[0]
  const before = { total: snap.body.total_paise, packs: snap.body.packs_sold, stock: product.stock_left }

  step('volunteer attribution path (/v/:ref -> /v1/refs)')
  const ref = await json(`/v1/refs/${REF}`)
  ok(ref.status === 200 && ref.body.campaign_slug === SLUG && ref.body.volunteer_name, `refs/${REF} -> ${JSON.stringify(ref.body)}`)
  ok((await json('/v1/refs/definitely-not-a-ref')).status === 404, 'unknown ref -> 404')
  const volMe0 = await json('/v1/volunteers/me', { headers: { 'X-Dev-Role': 'volunteer', 'X-Dev-Volunteer': VOL } })
  ok(volMe0.status === 200, 'volunteer /me via dev headers (needs AUTH_DEV_BYPASS=true)')

  step('subscribe SSE streams')
  const camp$ = sse(`/v1/campaigns/${SLUG}/stream`)
  await camp$.waitFor((f) => f.event === 'snapshot', 'campaign snapshot event')
  ok(true, 'campaign stream: snapshot received')
  const vol$ = sse(`/v1/volunteers/stream?dev_role=volunteer&dev_volunteer=${VOL}&dev_uid=smoke`)
  await vol$.waitFor((f) => f.event === 'rank', 'volunteer snapshot (rank)')
  ok(true, 'volunteer stream via ?dev_* query params')

  step('create order (attributed to the volunteer)')
  const qty = 2
  const created = await json('/v1/orders', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'Idempotency-Key': randomUUID() },
    body: JSON.stringify({ campaign_slug: SLUG, product_id: product.id, qty, buyer_name: 'Smoke Test', buyer_phone: '9876543210',
      pickup_point: camp.pickup_points[0].id, volunteer_ref: REF, show_name: true }),
  })
  ok(created.status === 201 && created.body.order_id && created.body.track_token, `POST /v1/orders -> ${created.status}`)
  if (created.status !== 201) die(JSON.stringify(created.body))
  const { order_id: oid, track_token: tok, payu } = created.body
  const txnid = payu.fields.txnid
  ok(txnid?.startsWith('RC-'), `txnid ${txnid}`)
  const order$ = sse(`/v1/orders/${oid}/stream?t=${encodeURIComponent(tok)}`)
  const first = await order$.waitFor((f) => f.event === 'status', 'order initial status')
  ok(first.data.status === 'payment_initiated', `order stream initial status = ${first.data.status}`)
  const view0 = await json(`/v1/orders/${oid}?t=${encodeURIComponent(tok)}`)
  ok(view0.status === 200 && view0.body.items?.[0]?.name_en && view0.body.campaign_slug === SLUG, 'order view has items[] + campaign_slug')
  ok(!JSON.stringify(view0.body).includes('9876543210'), 'order view does not leak buyer phone')

  step('dev simulator: pay success')
  const sim = await json(`/v1/dev/pay/${txnid}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ outcome: 'success' }) })
  ok(sim.status === 200, `POST /v1/dev/pay/:txnid -> ${sim.status} (needs PAYMENT_TEST_MODE=true, ENV=dev)`)
  const total = await camp$.waitFor((f) => f.event === 'total' && f.data.packs_sold >= before.packs + qty, 'campaign total event')
  ok(total.data.total_paise === before.total + product.price_paise * qty, `SSE total +${product.price_paise * qty} -> ${total.data.total_paise}`)
  await camp$.waitFor((f) => f.event === 'sale', 'sale event'); ok(true, 'SSE sale event (ticker)')
  await camp$.waitFor((f) => f.event === 'stock' && f.data.product_id === product.id && f.data.stock_left === before.stock - qty, 'stock event')
  ok(true, `SSE stock ${product.id} -> ${before.stock - qty}`)
  const paid = await order$.waitFor((f) => f.event === 'status' && f.data.status === 'paid', 'order paid status')
  ok(!!paid, 'order stream: status paid')
  await order$.waitFor((f) => f.event === 'receipt', 'order receipt event'); ok(true, 'order stream: receipt issued')
  const view1 = await json(`/v1/orders/${oid}?t=${encodeURIComponent(tok)}`)
  ok(view1.body.status === 'paid' && view1.body.receipt_no && view1.body.receipt_url, `order view paid, receipt ${view1.body.receipt_no}`)

  step('volunteer attribution result')
  const mySale = await vol$.waitFor((f) => f.event === 'my_sale' && f.data.order_id === oid, 'volunteer my_sale')
  ok(mySale.data.qty === qty, 'volunteer SSE my_sale for this order')
  const volMe1 = await json('/v1/volunteers/me', { headers: { 'X-Dev-Role': 'volunteer', 'X-Dev-Volunteer': VOL } })
  ok(volMe1.body.packs === volMe0.body.packs + qty, `volunteer packs ${volMe0.body.packs} -> ${volMe1.body.packs}`)

  step('replay is harmless')
  const again = await json(`/v1/dev/pay/${txnid}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ outcome: 'success' }) })
  const after = await json(`/v1/campaigns/${SLUG}`)
  ok(again.status === 200 && after.body.packs_sold === before.packs + qty, 'second success webhook did not double count')

  if (WEB) {
    step('web dev server proxy')
    const r = await fetch(`${WEB}/v1/campaigns/${SLUG}`)
    ok(r.status === 200, `${WEB}/v1/campaigns/${SLUG} via Vite proxy -> ${r.status}`)
    const page = await fetch(`${WEB}/c/${SLUG}`)
    ok(page.status === 200 && (await page.text()).includes('<div id="root"'), 'SPA shell served for /c/:slug')
  }
  camp$.close(); vol$.close(); order$.close()
} catch (e) {
  failed++
  console.error('\nERROR:', e.message)
}
console.log(failed ? `\nSMOKE FAILED (${failed})` : '\nSMOKE PASSED')
process.exit(failed ? 1 : 0)
