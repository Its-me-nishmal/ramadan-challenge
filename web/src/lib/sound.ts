/** Tiny synthesized UI sounds (Web Audio, no asset files). Quiet, short, throttled; user can mute (persisted). Silent until the first user gesture. */
const KEY = 'rc.sound'
let ctx: AudioContext | null = null
let enabled = (() => { try { return localStorage.getItem(KEY) !== '0' } catch { return true } })()
const subs = new Set<() => void>()
let last = 0

export const soundEnabled = () => enabled
export function setSound(on: boolean) {
  enabled = on
  try { localStorage.setItem(KEY, on ? '1' : '0') } catch { /* ignore */ }
  subs.forEach((f) => f())
  if (on) play('tick')
}
export function subscribeSound(f: () => void) { subs.add(f); return () => { subs.delete(f) } }

type Note = [freq: number, at: number, dur: number, vol?: number, type?: OscillatorType]
const SOUNDS: Record<string, Note[]> = {
  tick: [[740, 0, 0.05, 0.05]],
  light: [[560, 0, 0.05, 0.04]],
  success: [[523, 0, 0.12, 0.07], [659, 0.09, 0.12, 0.07], [784, 0.18, 0.28, 0.07]],
  error: [[220, 0, 0.14, 0.07, 'triangle'], [165, 0.1, 0.2, 0.07, 'triangle']],
}

export function play(name: keyof typeof SOUNDS) {
  if (!enabled || typeof window === 'undefined') return
  const now = Date.now()
  if (now - last < 35) return
  last = now
  try {
    const AC = window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext
    if (!AC) return
    ctx ??= new AC()
    if (ctx.state === 'suspended') void ctx.resume()
    if (ctx.state !== 'running' && !navigator.userActivation?.hasBeenActive) return
    const t0 = ctx.currentTime
    for (const [f, at, dur, vol = 0.05, type = 'sine'] of SOUNDS[name]!) {
      const o = ctx.createOscillator(), g = ctx.createGain()
      o.type = type; o.frequency.value = f
      g.gain.setValueAtTime(0.0001, t0 + at)
      g.gain.exponentialRampToValueAtTime(vol, t0 + at + 0.01)
      g.gain.exponentialRampToValueAtTime(0.0001, t0 + at + dur)
      o.connect(g).connect(ctx.destination)
      o.start(t0 + at); o.stop(t0 + at + dur + 0.02)
    }
  } catch { /* audio unavailable */ }
}
