import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { en, type Key } from '../i18n/en'
import { ml } from '../i18n/ml'

export type Lang = 'ml' | 'en'
export type { Key }
const dict = { en, ml } as const

interface Ctx {
  lang: Lang
  setLang: (l: Lang) => void
  /** Primary-language string for a key. Vars replace {name}. */
  t: (key: Key, vars?: Record<string, string | number>) => string
  /** Secondary (other-language) string, for bilingual labels. */
  t2: (key: Key, vars?: Record<string, string | number>) => string
  /** Pick from a data object with `_ml` / `_en` fields. */
  pick: (ml: string | undefined, en: string | undefined) => string
}
const I18n = createContext<Ctx | null>(null)

function fmt(s: string, vars?: Record<string, string | number>): string {
  return vars ? s.replace(/\{(\w+)\}/g, (_, k: string) => String(vars[k] ?? '')) : s
}
function initial(): Lang {
  try { const s = localStorage.getItem('rc.lang'); if (s === 'ml' || s === 'en') return s } catch { /* ignore */ }
  return 'ml' // Malayalam-first
}

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(initial)
  const setLang = useCallback((l: Lang) => { setLangState(l); try { localStorage.setItem('rc.lang', l) } catch { /* ignore */ } }, [])
  useEffect(() => { document.documentElement.lang = lang }, [lang])
  const value = useMemo<Ctx>(() => {
    const other: Lang = lang === 'ml' ? 'en' : 'ml'
    return {
      lang, setLang,
      t: (k, v) => fmt(dict[lang][k] ?? k, v),
      t2: (k, v) => fmt(dict[other][k] ?? k, v),
      pick: (m, e) => (lang === 'ml' ? m || e || '' : e || m || ''),
    }
  }, [lang, setLang])
  return <I18n.Provider value={value}>{children}</I18n.Provider>
}
export function useI18n(): Ctx {
  const c = useContext(I18n)
  if (!c) throw new Error('useI18n outside I18nProvider')
  return c
}
