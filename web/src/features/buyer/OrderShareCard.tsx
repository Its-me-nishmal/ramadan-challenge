import type { OrderView } from '@/lib/types'
import { rupees } from '@/lib/format'

export const CARD_W = 1080
export const CARD_H = 1350
const font = "'Noto Sans Malayalam Variable','Inter Variable',system-ui,sans-serif"
const GOLD = '#e8c46a'

/** Share image for a paid order. Fixed pixel size, inline styles only (html-to-image safe). Never contains the private order link: the QR points at the public campaign page. */
export function OrderShareCard({ order, qr, link, lang }: { order: OrderView; qr: string; link: string; lang: 'ml' | 'en' }) {
  const ml = lang === 'ml'
  const no = order.receipt_no ? `#${order.receipt_no}` : `#${order.id.slice(-6).toUpperCase()}`
  const where = order.delivery ? (ml ? 'വീട്ടിലെത്തിക്കൽ' : 'Home delivery') : order.pickup_point
  const first = (order.buyer_name ?? '').trim().split(/\s+/)[0] ?? ''
  const items = order.items.slice(0, 4)
  const more = order.items.length - items.length
  return (
    <div style={{ width: CARD_W, height: CARD_H, position: 'relative', overflow: 'hidden', fontFamily: font, color: '#fff', boxSizing: 'border-box', background: 'linear-gradient(160deg,#04261f 0%,#0b3b34 48%,#0d4a3c 100%)' }}>
      <div style={{ position: 'absolute', inset: 0, background: "url('/images/hero-night.jpg') 50% 20% / cover no-repeat", opacity: 0.38 }} />
      <div style={{ position: 'absolute', inset: 0, background: 'linear-gradient(180deg,rgba(4,38,31,0.15) 0%,rgba(4,38,31,0.78) 38%,#04261f 100%)' }} />
      <div style={{ position: 'absolute', right: -120, top: -120, width: 420, height: 420, borderRadius: 999, border: `2px solid ${GOLD}33` }} />
      <div style={{ position: 'absolute', right: -60, top: -60, width: 300, height: 300, borderRadius: 999, border: `2px solid ${GOLD}22` }} />

      <div style={{ position: 'relative', padding: '72px 72px 0', display: 'flex', alignItems: 'center', gap: 20 }}>
        <svg width="56" height="56" viewBox="0 0 24 24" fill={GOLD} aria-hidden="true"><path d="M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5a8.5 8.5 0 1 0 11 11z" /></svg>
        <div style={{ fontSize: 34, letterSpacing: 9, fontWeight: 700, color: GOLD }}>RAMADAN CHALLENGE</div>
      </div>

      <div style={{ position: 'relative', margin: '128px 72px 0', background: '#ffffff', color: '#14161a', borderRadius: 56, padding: '0 56px 48px', boxShadow: '0 40px 90px rgba(0,0,0,0.45)' }}>
        <div style={{ width: 148, height: 148, borderRadius: 999, background: 'linear-gradient(145deg,#12b886,#0a8f62)', margin: '-74px auto 0', display: 'grid', placeItems: 'center', border: '10px solid #fff', boxShadow: '0 14px 34px rgba(10,143,98,0.45)' }}>
          <svg width="74" height="74" viewBox="0 0 24 24" fill="none" stroke="#fff" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>
        </div>
        <div style={{ textAlign: 'center', marginTop: 26 }}>
          <div style={{ fontSize: 64, fontWeight: 800, lineHeight: 1.3, color: '#0a6e4e' }}>{ml ? 'ജസാകല്ലാഹ് ഖൈർ' : 'JazakAllah Khair'}</div>
          <div style={{ fontSize: 34, fontWeight: 500, color: '#6b6e75', marginTop: 6 }}>{first ? (ml ? `${first}, നിങ്ങളുടെ പങ്കാളിത്തത്തിന് നന്ദി` : `Thank you for joining, ${first}`) : (ml ? 'നിങ്ങളുടെ പങ്കാളിത്തത്തിന് നന്ദി' : 'Thank you for joining')}</div>
        </div>

        <div style={{ borderTop: '3px dashed #dfe3e0', margin: '34px 0 26px' }} />
        <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          {items.map((it) => (
            <div key={it.product_id} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', gap: 24, fontSize: 38 }}>
              <span style={{ fontWeight: 600, overflow: 'hidden', whiteSpace: 'nowrap', textOverflow: 'ellipsis' }}>{it.qty} × {ml ? (it.name_ml || it.name_en) : (it.name_en || it.name_ml)}</span>
              <span style={{ fontWeight: 700, fontVariantNumeric: 'tabular-nums', flexShrink: 0 }}>{rupees(it.price_paise * it.qty)}</span>
            </div>
          ))}
          {more > 0 && <div style={{ fontSize: 30, color: '#6b6e75' }}>+{more} {ml ? 'കൂടി' : 'more'}</div>}
        </div>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', marginTop: 26, padding: '22px 28px', borderRadius: 28, background: '#e8f7f0' }}>
          <span style={{ fontSize: 36, fontWeight: 700, color: '#0a6e4e' }}>{ml ? 'ആകെ' : 'Total'}</span>
          <span style={{ fontSize: 64, fontWeight: 800, color: '#0a6e4e', fontVariantNumeric: 'tabular-nums' }}>{rupees(order.amount_paise)}</span>
        </div>
        <div style={{ display: 'flex', justifyContent: 'space-between', gap: 16, marginTop: 24, fontSize: 30, color: '#6b6e75' }}>
          <span style={{ overflow: 'hidden', whiteSpace: 'nowrap', textOverflow: 'ellipsis' }}>{where ? `📍 ${where}` : ''}</span>
          <span style={{ fontVariantNumeric: 'tabular-nums', flexShrink: 0, fontWeight: 600 }}>{no}</span>
        </div>
      </div>

      <div style={{ position: 'absolute', left: 72, right: 72, bottom: 64, display: 'flex', alignItems: 'center', gap: 36 }}>
        <div style={{ background: '#fff', borderRadius: 32, padding: 16, flexShrink: 0 }}>
          {qr ? <img src={qr} width={196} height={196} alt="" style={{ display: 'block' }} /> : <div style={{ width: 196, height: 196 }} />}
        </div>
        <div style={{ minWidth: 0 }}>
          <div style={{ fontSize: 46, fontWeight: 800, color: GOLD, lineHeight: 1.35 }}>{ml ? 'നിങ്ങളും ചേരൂ' : 'Join us too'}</div>
          <div style={{ fontSize: 30, color: '#cfe3dc', marginTop: 6, lineHeight: 1.4 }}>{ml ? 'ഈ റമദാനിൽ മഹല്ലിനൊപ്പം ഒരു ഈത്തപ്പഴ പായ്ക്ക്' : 'A dates pack with your mahal this Ramadan'}</div>
          <div style={{ fontSize: 24, color: '#8fb3a8', marginTop: 12, wordBreak: 'break-all' }}>{link.replace(/^https?:\/\//, '')}</div>
        </div>
      </div>
    </div>
  )
}
