import { useCallback, useEffect, useState } from 'react'
import { syncThemeColor } from './native'
export type Theme = 'system' | 'light' | 'dark'
function read(): Theme { try { const t = localStorage.getItem('rc.theme'); if (t === 'light' || t === 'dark') return t } catch { /* ignore */ } return 'system' }
export function useTheme() {
  const [theme, setTheme] = useState<Theme>(read)
  useEffect(() => {
    const el = document.documentElement
    if (theme === 'system') { delete el.dataset.theme; try { localStorage.removeItem('rc.theme') } catch { /* ignore */ } }
    else { el.dataset.theme = theme; try { localStorage.setItem('rc.theme', theme) } catch { /* ignore */ } }
    syncThemeColor(theme === 'system' ? null : theme)
  }, [theme])
  const toggle = useCallback(() => {
    const dark = theme === 'dark' || (theme === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)
    setTheme(dark ? 'light' : 'dark')
    syncThemeColor(theme === 'system' ? null : theme)
  }, [theme])
  return { theme, setTheme, toggle }
}
