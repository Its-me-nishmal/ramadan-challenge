// Zero-dependency mock of the PUBLIC Ramadan Challenge API + SSE streams (CONTRACT.md sections 4-5).
// Run: node mock/server.mjs   (MOCK_PORT=4010, WEB_ORIGIN for payu return redirect, default relative)
import http from 'node:http'
import { randomBytes } from 'node:crypto'
import { deflateSync } from 'node:zlib'

const PORT = Number(process.env.MOCK_PORT ?? 4010)
const SLUG = 'demo'
const now = () => new Date().toISOString()
const rnd = (a, b) => a + Math.floor(Math.random() * (b - a + 1))

/* ------------------------------- data ------------------------------- */
const campaign = {
  id: 'camp_demo', slug: SLUG,
  title_ml: 'റമദാൻ ചലഞ്ച് 2027: ഈത്തപ്പഴ പായ്ക്ക്', title_en: 'Ramadan Challenge 2027: Dates Pack',
  mahal_name: 'Al-Noor Mahal Committee, Kozhikode', mahal_verified: true, volunteer_reg_open: true, goal_qty: 2000,
  pickup_points: [
    { id: 'pp1', name_ml: 'മഹല്ല് ഓഫീസ്', name_en: 'Mahal Office' },
    { id: 'pp2', name_ml: 'ജുമാ മസ്ജിദ് ഹാൾ', name_en: 'Juma Masjid Hall' },
    { id: 'pp3', name_ml: 'മദ്രസ ഗേറ്റ്', name_en: 'Madrasa Gate' },
  ],
  refund_note_ml: 'പായ്ക്ക് ലഭ്യമല്ലെങ്കിൽ മുഴുവൻ തുകയും തിരികെ', refund_note_en: 'Full refund if your pack is unavailable',
}
const products = [
  { id: 'p_ajwa', name_ml: 'അജ്‌വ ഈത്തപ്പഴ പായ്ക്ക് 500g', name_en: 'Ajwa Dates Pack 500g', price_paise: 45000, stock_left: 260 },
  { id: 'p_medjool', name_ml: 'മെജ്ജൂൾ ഫാമിലി പായ്ക്ക് 1kg', name_en: 'Medjool Family Pack 1kg', price_paise: 85000, stock_left: 34 },
]
const state = { total_paise: 0, packs_sold: 430, leaderboard: [
  { rank: 1, name: 'Shihab', packs: 74 }, { rank: 2, name: 'Fathima', packs: 61 }, { rank: 3, name: 'Rashid', packs: 55 }, { rank: 4, name: 'Nasrin', packs: 41 }, { rank: 5, name: 'Anwar', packs: 33 },
], today: { Shihab: 9, Fathima: 12, Rashid: 4, Nasrin: 6, Anwar: 2 },
  buyers: [{ name: 'Aysha K', packs: 12, today: 3, shown: true }, { name: 'Hamza P', packs: 9, today: 0, shown: true }, { name: 'Safiya', packs: 7, today: 2, shown: true }, { name: 'Private buyer', packs: 20, today: 5, shown: false }],
  board: { enabled: true, show_volunteers: true, show_buyers: true, hidden_volunteer_ids: [] },
  recent: [], fired: new Set() }
const volId = (name) => `vol-${name.toLowerCase()}`
const rank = (list) => list.map((r, i) => ({ rank: i + 1, name: r.name, packs: r.packs }))
function boardData() {
  const b = state.board
  const vols = state.leaderboard.filter((r) => !b.hidden_volunteer_ids.includes(volId(r.name)))
  const byPacks = (k) => (a, c) => c[k] - a[k]
  const bs = state.buyers.filter((x) => x.shown)
  return {
    rows: b.enabled && b.show_volunteers ? rank(vols).slice(0, 10) : [],
    today_rows: b.enabled && b.show_volunteers ? rank(vols.map((r) => ({ name: r.name, packs: state.today[r.name] ?? 0 })).filter((r) => r.packs > 0).sort(byPacks('packs'))).slice(0, 10) : [],
    buyers: b.enabled && b.show_buyers ? rank([...bs].sort(byPacks('packs'))).slice(0, 10) : [],
    buyers_today: b.enabled && b.show_buyers ? rank(bs.map((x) => ({ name: x.name, packs: x.today })).filter((x) => x.packs > 0).sort(byPacks('packs'))).slice(0, 10) : [],
  }
}
function boardAdmin() {
  return {
    settings: state.board,
    volunteers: state.leaderboard.map((r) => ({ id: volId(r.name), name: r.name, packs: r.packs, packs_today: state.today[r.name] ?? 0, hidden: state.board.hidden_volunteer_ids.includes(volId(r.name)) })),
    buyers: state.buyers.map((x) => ({ name: x.name, packs: x.packs, packs_today: x.today, shown: x.shown })),
  }
}
state.total_paise = 430 * 55000 // ~ avg price
const NAMES = ['Aysha', 'Muhammed', 'Safiya', 'Hamza', 'Zainab', 'Ibrahim', 'Rinsha', 'Yusuf', 'Shamla', 'Jabir']
const AREAS = ['Kozhikode', 'Calicut Beach', 'Feroke', 'Mavoor', 'Nadakkavu', null]
const REFS = { shihab: { campaign_slug: SLUG, volunteer_name: 'Shihab' }, demo: { campaign_slug: SLUG, volunteer_name: 'Demo Volunteer' } }
const orders = new Map()

/* -------------------------------- hub -------------------------------- */
const scopes = new Map() // scope -> { seq, ring: [], subs:Set }
function scope(name) { let s = scopes.get(name); if (!s) { s = { seq: 0, ring: [], subs: new Set() }; scopes.set(name, s) } return s }
function publish(name, type, data) {
  const s = scope(name); const id = ++s.seq
  const frame = `id: ${id}\nevent: ${type}\ndata: ${JSON.stringify(data)}\n\n`
  s.ring.push({ id, frame }); if (s.ring.length > 256) s.ring.shift()
  for (const res of s.subs) res.write(frame)
}
function snapshotData() {
  const d = boardData(), b = state.board
  return { campaign: { ...campaign, board: { enabled: b.enabled, show_volunteers: b.show_volunteers, show_buyers: b.show_buyers } }, total_paise: state.total_paise, packs_sold: state.packs_sold, goal_qty: campaign.goal_qty, products, leaderboard: d.rows, leaderboard_today: d.today_rows, top_buyers: d.buyers, top_buyers_today: d.buyers_today, recent: state.recent }
}
function sse(req, res, name, initial) {
  res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache, no-transform', Connection: 'keep-alive', 'X-Accel-Buffering': 'no', 'Access-Control-Allow-Origin': '*' })
  res.write('retry: 2000\n\n')
  const s = scope(name)
  const last = Number(req.headers['last-event-id'] ?? 0)
  const first = s.ring[0]?.id ?? s.seq + 1
  if (last && last >= first - 1) { for (const e of s.ring) if (e.id > last) res.write(e.frame) }
  else if (initial) { const id = ++s.seq; res.write(`id: ${id}\nevent: snapshot\ndata: ${JSON.stringify(initial())}\n\n`) }
  s.subs.add(res)
  const hb = setInterval(() => res.write(': ping\n\n'), 15000)
  req.on('close', () => { clearInterval(hb); s.subs.delete(res) })
}

/* ------------------------------ simulation ------------------------------ */
function applySale({ qty, product, firstName, area, buyerName }) {
  product.stock_left = Math.max(0, product.stock_left - qty)
  const amount = product.price_paise * qty
  state.total_paise += amount; state.packs_sold += qty
  const sale = { first_name: firstName, qty, product_id: product.id, area, at: now() }
  state.recent = [sale, ...state.recent].slice(0, 20)
  publish(`camp:${campaign.id}`, 'sale', sale)
  publish(`camp:${campaign.id}`, 'total', { total_paise: state.total_paise, packs_sold: state.packs_sold, delta_paise: amount })
  publish(`camp:${campaign.id}`, 'stock', { product_id: product.id, stock_left: product.stock_left })
  if (buyerName && Math.random() < 0.5) {
    const row = state.leaderboard[rnd(0, state.leaderboard.length - 1)]; row.packs += qty
    state.today[row.name] = (state.today[row.name] ?? 0) + qty
    state.leaderboard.sort((a, b) => b.packs - a.packs).forEach((r, i) => (r.rank = i + 1))
    publish(`camp:${campaign.id}`, 'leaderboard', boardData())
  }
  for (const pct of [25, 50, 75, 100]) {
    if (!state.fired.has(pct) && state.packs_sold * 100 >= campaign.goal_qty * pct) { state.fired.add(pct); publish(`camp:${campaign.id}`, 'milestone', { kind: 'percent', value: pct }) }
  }
}
for (const pct of [25, 50, 75, 100]) if (state.packs_sold * 100 >= campaign.goal_qty * pct) state.fired.add(pct)
function tick() {
  const p = Math.random() < 0.7 ? products[0] : products[1]
  if (p.stock_left <= 6) { p.stock_left = p.id === 'p_ajwa' ? 260 : 120; publish(`camp:${campaign.id}`, 'stock', { product_id: p.id, stock_left: p.stock_left }) }
  else applySale({ qty: rnd(1, 3), product: p, firstName: Math.random() < 0.55 ? NAMES[rnd(0, NAMES.length - 1)] : null, area: AREAS[rnd(0, AREAS.length - 1)], buyerName: true })
  setTimeout(tick, rnd(2000, 5000))
}
setTimeout(tick, 2500)

function setStatus(o, status) {
  o.status = status; o.updated_at = now()
  publish(`order:${o.id}`, 'status', { status, at: now() })
}
function runOrderFlow(o) {
  setStatus(o, 'paid')
  const p = products.find((x) => x.id === o.items[0].product_id)
  applySale({ qty: o.items[0].qty, product: p, firstName: o.show_name ? o.buyer_name.split(' ')[0] : null, area: null, buyerName: false })
  setTimeout(() => { o.receipt_no = `RC-2027-${String(rnd(1, 99999)).padStart(5, '0')}`; o.receipt_url = `/mock/receipt/${o.id}`; publish(`order:${o.id}`, 'receipt', { number: o.receipt_no, url: o.receipt_url }) }, 1500)
  setTimeout(() => setStatus(o, 'packed'), 5000)
  setTimeout(() => { setStatus(o, 'ready'); o.pickup_at = new Date(Date.now() + 86400000).toISOString() }, 10000)
}

/* ------------------------------- helpers ------------------------------- */
const CORS = { 'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': 'Content-Type, Authorization, Idempotency-Key, Last-Event-ID', 'Access-Control-Allow-Methods': 'GET,POST,PUT,OPTIONS' }
function json(res, code, body) { res.writeHead(code, { 'Content-Type': 'application/json', ...CORS }); res.end(JSON.stringify(body)) }
const err = (res, code, c, message) => json(res, code, { error: { code: c, message } })
function body(req) { return new Promise((resolve) => { let b = ''; req.on('data', (c) => (b += c)); req.on('end', () => resolve(b)) }) }
function orderView(o) { const { track_token, show_name, buyer_phone, ...v } = o; return v }
function pngSolid(w, h, [r, g, b]) {
  const crcT = Array.from({ length: 256 }, (_, n) => { let c = n; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; return c >>> 0 })
  const crc = (buf) => { let c = 0xffffffff; for (const x of buf) c = crcT[(c ^ x) & 255] ^ (c >>> 8); return (c ^ 0xffffffff) >>> 0 }
  const ch = (t, d) => { const l = Buffer.alloc(4); l.writeUInt32BE(d.length); const td = Buffer.concat([Buffer.from(t), d]); const c = Buffer.alloc(4); c.writeUInt32BE(crc(td)); return Buffer.concat([l, td, c]) }
  const row = Buffer.alloc(1 + w * 3); for (let x = 0; x < w; x++) { row[1 + x * 3] = r; row[2 + x * 3] = g; row[3 + x * 3] = b }
  const raw = Buffer.concat(Array.from({ length: h }, () => row))
  const ihdr = Buffer.alloc(13); ihdr.writeUInt32BE(w, 0); ihdr.writeUInt32BE(h, 4); ihdr[8] = 8; ihdr[9] = 2
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), ch('IHDR', ihdr), ch('IDAT', deflateSync(raw)), ch('IEND', Buffer.alloc(0))])
}
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))
const idem = new Map()

/* -------------------------------- server -------------------------------- */
const server = http.createServer(async (req, res) => {
  const u = new URL(req.url, `http://${req.headers.host}`)
  const p = u.pathname
  if (req.method === 'OPTIONS') { res.writeHead(204, CORS); return res.end() }
  let m
  try {
    if (p === '/healthz' || p === '/v1/healthz') return json(res, 200, { ok: true, mock: true })

    if ((m = p.match(/^\/v1\/campaigns\/([^/]+)$/)) && req.method === 'GET') {
      if (m[1] !== SLUG) return err(res, 404, 'not_found', 'campaign not found')
      return json(res, 200, snapshotData())
    }
    if ((m = p.match(/^\/v1\/campaigns\/([^/]+)\/stream$/))) {
      if (m[1] !== SLUG) return err(res, 404, 'not_found', 'campaign not found')
      return sse(req, res, `camp:${campaign.id}`, snapshotData)
    }
    if (p === '/v1/orders' && req.method === 'POST') {
      const key = req.headers['idempotency-key']
      if (!key) return err(res, 400, 'idempotency_key_required', 'Idempotency-Key header required')
      if (idem.has(key)) return json(res, 200, idem.get(key))
      const b = JSON.parse((await body(req)) || '{}')
      const prod = products.find((x) => x.id === b.product_id)
      if (b.campaign_slug !== SLUG || !prod) return err(res, 404, 'not_found', 'campaign or product not found')
      if (!Number.isInteger(b.qty) || b.qty < 1) return err(res, 422, 'invalid_qty', 'qty must be >= 1')
      if (prod.stock_left < b.qty) return err(res, 409, 'out_of_stock', 'not enough stock')
      if (!/^[6-9]\d{9}$/.test(b.buyer_phone ?? '') || !b.buyer_name || !b.pickup_point) return err(res, 422, 'validation', 'invalid buyer fields')
      const id = 'ord_' + randomBytes(5).toString('hex'), token = randomBytes(12).toString('hex')
      const pickup = campaign.pickup_points.find((x) => x.id === b.pickup_point)
      const o = { id, track_token: token, status: 'payment_initiated', items: [{ product_id: prod.id, name_ml: prod.name_ml, name_en: prod.name_en, qty: b.qty, price_paise: prod.price_paise }],
        amount_paise: prod.price_paise * b.qty, pickup_point: pickup?.name_en ?? b.pickup_point, campaign_slug: SLUG, buyer_name: b.buyer_name, buyer_phone: b.buyer_phone, show_name: !!b.show_name, receipt_no: null, receipt_url: null, created_at: now(), updated_at: now() }
      orders.set(id, o)
      const txnid = `RC-DEMO-${randomBytes(6).toString('hex')}`
      const result = { order_id: id, track_token: token, payu: { action_url: '/mock/payu', fields: { key: 'mock', txnid, amount: (o.amount_paise / 100).toFixed(2), productinfo: prod.name_en, firstname: b.buyer_name, email: 'buyer@example.com', phone: b.buyer_phone, udf1: id, udf2: token, hash: 'mock' } } }
      idem.set(key, result)
      return json(res, 201, result)
    }
    if ((m = p.match(/^\/v1\/orders\/([^/]+)$/)) && req.method === 'GET') {
      const o = orders.get(m[1]); if (!o || o.track_token !== u.searchParams.get('t')) return err(res, 404, 'not_found', 'order not found')
      return json(res, 200, orderView(o))
    }
    if ((m = p.match(/^\/v1\/orders\/([^/]+)\/stream$/))) {
      const o = orders.get(m[1]); if (!o || o.track_token !== u.searchParams.get('t')) return err(res, 404, 'not_found', 'order not found')
      return sse(req, res, `order:${o.id}`, () => ({ status: o.status, at: o.updated_at }))
    }
    if ((m = p.match(/^\/v1\/admin\/campaigns\/([^/]+)\/board$/))) {
      if (m[1] !== campaign.id) return err(res, 404, 'not_found', 'campaign not found')
      if (req.method === 'PUT') {
        let b; try { b = JSON.parse(await body(req)) } catch { return err(res, 400, 'bad_json', 'invalid body') }
        state.board = { enabled: !!b.enabled, show_volunteers: !!b.show_volunteers, show_buyers: !!b.show_buyers, hidden_volunteer_ids: Array.isArray(b.hidden_volunteer_ids) ? b.hidden_volunteer_ids.map(String) : [] }
        publish(`camp:${campaign.id}`, 'snapshot', snapshotData())
        return json(res, 200, boardAdmin())
      }
      return json(res, 200, boardAdmin())
    }
    if (p === '/v1/webhooks/payu' && req.method === 'POST') { await body(req); res.writeHead(200, CORS); return res.end('ok') }
    if (p === '/v1/payu/return') {
      const o = orders.get(u.searchParams.get('order_id') ?? '')
      res.writeHead(302, { Location: `${process.env.WEB_ORIGIN ?? ''}/o/${o?.id ?? ''}?t=${o?.track_token ?? ''}` }); return res.end()
    }
    if ((m = p.match(/^\/v1\/og\/v\/([^/]+)\.png$/))) { res.writeHead(200, { 'Content-Type': 'image/png', 'Cache-Control': 'public, max-age=300', ...CORS }); return res.end(pngSolid(1200, 630, [11, 93, 70])) }
    if ((m = p.match(/^\/v1\/refs\/([^/]+)$/))) { const r = REFS[m[1].toLowerCase()] ?? { campaign_slug: SLUG, volunteer_name: m[1] }; return json(res, 200, r) }

    /* ---- mock PayU hosted page ---- */
    if (p === '/mock/payu') {
      const raw = req.method === 'POST' ? await body(req) : u.search.slice(1)
      const f = new URLSearchParams(raw)
      const oid = f.get('udf1') ?? '', tok = f.get('udf2') ?? ''
      res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
      return res.end(`<!doctype html><meta name=viewport content="width=device-width,initial-scale=1"><title>Mock PayU</title>
<body style="font-family:system-ui;max-width:420px;margin:40px auto;padding:16px"><h1>Mock PayU</h1><p>Order <b>${esc(oid)}</b><br>Amount <b>₹${esc(f.get('amount') ?? '')}</b></p>
<p><a href="/mock/payu/result?o=${esc(oid)}&t=${esc(tok)}&ok=1"><button style="font-size:18px;padding:14px 22px;background:#0b5d46;color:#fff;border:0;border-radius:12px">Pay success</button></a>
<a href="/mock/payu/result?o=${esc(oid)}&t=${esc(tok)}&ok=0"><button style="font-size:18px;padding:14px 22px;margin-left:8px;border-radius:12px">Pay fail</button></a></p></body>`)
    }
    if (p === '/mock/payu/result') {
      const o = orders.get(u.searchParams.get('o') ?? '')
      if (o && o.status === 'payment_initiated') { if (u.searchParams.get('ok') === '1') runOrderFlow(o); else setStatus(o, 'payment_failed') }
      res.writeHead(302, { Location: `${process.env.WEB_ORIGIN ?? ''}/o/${o?.id ?? ''}?t=${o?.track_token ?? ''}` }); return res.end()
    }
    if ((m = p.match(/^\/mock\/receipt\/(.+)$/))) { res.writeHead(200, { 'Content-Type': 'text/html' }); return res.end(`<h1>Receipt ${esc(orders.get(m[1])?.receipt_no ?? '')}</h1>`) }
    return err(res, 404, 'not_found', 'no such route')
  } catch (e) { console.error(e); return err(res, 500, 'internal', 'mock error') }
})
server.listen(PORT, () => console.log(`mock API on http://localhost:${PORT}  (campaign slug: ${SLUG}, ref: shihab)`))
