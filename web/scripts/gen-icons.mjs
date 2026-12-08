// Generates PNG app icons (emerald tile + gold crescent) with zero deps. Run: npm run icons
import { deflateSync } from 'node:zlib'
import { writeFileSync, mkdirSync } from 'node:fs'

const crcTable = Array.from({ length: 256 }, (_, n) => { let c = n; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; return c >>> 0 })
const crc = (b) => { let c = 0xffffffff; for (const x of b) c = crcTable[(c ^ x) & 255] ^ (c >>> 8); return (c ^ 0xffffffff) >>> 0 }
const chunk = (t, d) => { const l = Buffer.alloc(4); l.writeUInt32BE(d.length); const td = Buffer.concat([Buffer.from(t), d]); const c = Buffer.alloc(4); c.writeUInt32BE(crc(td)); return Buffer.concat([l, td, c]) }
function png(size, { maskable, rounded }) {
  const bg = [11, 93, 70], gold = [232, 184, 74], cream = [247, 243, 234]
  const raw = Buffer.alloc((size * 4 + 1) * size)
  // maskable: content within the central 60% safe zone
  const s = maskable ? 0.6 : 0.82
  const cx = size / 2, cy = size / 2, R = (size * s) / 2.4
  const ox = cx + R * 0.38, oy = cy - R * 0.1, r2 = R * 0.82
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0
    for (let x = 0; x < size; x++) {
      let px = bg, a = 255
      if (rounded) { const rad = size * 0.22; const dx = Math.max(rad - x, x - (size - 1 - rad), 0), dy = Math.max(rad - y, y - (size - 1 - rad), 0); if (dx * dx + dy * dy > rad * rad) a = 0 }
      const d1 = Math.hypot(x - cx, y - cy), d2 = Math.hypot(x - ox, y - oy)
      if (d1 < R && d2 >= r2) px = gold
      if (Math.hypot(x - (cx + R * 0.95), y - (cy - R * 0.55)) < R * 0.1) px = cream
      const i = y * (size * 4 + 1) + 1 + x * 4
      raw[i] = px[0]; raw[i + 1] = px[1]; raw[i + 2] = px[2]; raw[i + 3] = a
    }
  }
  const ihdr = Buffer.alloc(13); ihdr.writeUInt32BE(size, 0); ihdr.writeUInt32BE(size, 4); ihdr[8] = 8; ihdr[9] = 6
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', ihdr), chunk('IDAT', deflateSync(raw, { level: 9 })), chunk('IEND', Buffer.alloc(0))])
}
mkdirSync('public/icons', { recursive: true })
writeFileSync('public/icons/icon-192.png', png(192, { rounded: true }))
writeFileSync('public/icons/icon-512.png', png(512, { rounded: true }))
writeFileSync('public/icons/maskable-512.png', png(512, { maskable: true }))
writeFileSync('public/icons/apple-touch-icon.png', png(180, {}))
console.log('icons written')
