/** Tiny feature-detected haptics (Android/Chrome only; iOS Safari has no Vibration API). Throttled so rapid taps don't buzz-spam. */
import { play } from './sound'
let last = 0
const reduced = () => typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches
function buzz(p: number | number[], gap = 40) {
  const now = Date.now()
  if (now - last < gap || typeof navigator === 'undefined' || !('vibrate' in navigator) || reduced()) return
  last = now
  try { navigator.vibrate(p) } catch { /* ignore */ }
}
export const haptic = {
  /** light tick: add, stepper, toggle */
  tick: () => { play('tick'); buzz(8) },
  /** soft confirm: selection changes */
  light: () => { play('light'); buzz(14) },
  /** paid / verified */
  success: () => { play('success'); buzz([12, 40, 24], 200) },
  /** failure */
  error: () => { play('error'); buzz([40, 50, 40], 200) },
}
