/** Paise -> display rupees. No float money maths: integer division only. */
export function rupees(paise: number): string {
  const whole = Math.trunc(paise / 100)
  const frac = Math.abs(paise % 100)
  const s = whole.toLocaleString('en-IN')
  return frac ? `₹${s}.${String(frac).padStart(2, '0')}` : `₹${s}`
}
export function rupeesWhole(paise: number): number { return Math.trunc(paise / 100) }
export function groupIN(n: number): string { return n.toLocaleString('en-IN') }
export function timeAgo(iso: string, lang: 'ml' | 'en'): string {
  const s = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000))
  if (s < 10) return lang === 'ml' ? 'ഇപ്പോൾ' : 'just now'
  if (s < 60) return lang === 'ml' ? `${s} സെക്കൻഡ് മുമ്പ്` : `${s}s ago`
  const m = Math.round(s / 60)
  if (m < 60) return lang === 'ml' ? `${m} മിനിറ്റ് മുമ്പ്` : `${m}m ago`
  const h = Math.round(m / 60)
  return lang === 'ml' ? `${h} മണിക്കൂർ മുമ്പ്` : `${h}h ago`
}
export function newIdemKey(): string {
  return globalThis.crypto?.randomUUID?.() ?? `k-${Date.now()}-${Math.random().toString(16).slice(2)}`
}
