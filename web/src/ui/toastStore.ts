import type { IconName } from './Icon'
import { haptic } from '@/lib/haptic'

export interface ToastItem { id: number; title: string; description?: string; tone?: 'neutral' | 'success' | 'accent' | 'danger'; icon?: IconName; duration?: number }
let items: ToastItem[] = []
let seq = 0
const subs = new Set<() => void>()
const emit = () => subs.forEach((f) => f())
/** Imperative API, usable anywhere: toast({title:'..'}) */
export function toast(t: Omit<ToastItem, 'id'>): number {
  const id = ++seq
  if (t.tone === 'success') haptic.success(); else if (t.tone === 'danger') haptic.error()
  items = [...items.slice(-3), { ...t, id }]
  emit()
  return id
}
export function dismissToast(id: number) { items = items.filter((i) => i.id !== id); emit() }
export const getToasts = () => items
export const subToasts = (f: () => void) => { subs.add(f); return () => { subs.delete(f) } }

