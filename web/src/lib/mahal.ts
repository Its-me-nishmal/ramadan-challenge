/** The mahal (campaign) this phone is "set to": opening the app (PWA start page "/") jumps straight to it. */
const KEY = 'rc.mahal'
export interface SavedMahal { slug: string; name?: string }

export function savedMahal(): SavedMahal | null {
  try {
    const j = JSON.parse(localStorage.getItem(KEY) ?? 'null') as { slug?: unknown; name?: unknown } | null
    if (j && typeof j.slug === 'string' && j.slug) return { slug: j.slug, name: typeof j.name === 'string' ? j.name : undefined }
  } catch { /* ignore */ }
  return null
}
export function saveMahal(m: SavedMahal): void {
  try { localStorage.setItem(KEY, JSON.stringify({ slug: m.slug, name: m.name })) } catch { /* storage blocked */ }
}
/** Forget the mahal if it is the saved one (e.g. the campaign no longer exists). */
export function forgetMahalIf(slug: string): void {
  if (savedMahal()?.slug === slug) leaveMahal()
}
/** Clear everything tied to the chosen mahal. Order receipts are kept: they belong to the buyer, not the mahal. */
export function leaveMahal(): void {
  try { for (const k of [KEY, 'rc.vol.slug', 'rc.adm.campaign']) localStorage.removeItem(k) } catch { /* ignore */ }
}
