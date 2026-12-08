/** "12.5" -> 1250 paise; null if invalid. Integer maths only. */
export function rupeesToPaise(s: string): number | null {
  const m = /^(\d{1,9})(?:\.(\d{1,2}))?$/.exec(s.trim())
  if (!m) return null
  return Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0') || '0')
}
export const paiseToRupeesStr = (p: number): string => `${Math.trunc(p / 100)}${p % 100 ? '.' + String(p % 100).padStart(2, '0') : ''}`
