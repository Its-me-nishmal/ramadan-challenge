import { useEffect, useState } from 'react'
import { API_BASE } from './api'
import { useSSE, type SSEMode } from './sse'
import { getAuthMaterial, useAuth } from '@/features/auth/store'

/**
 * Authed SSE. Firebase mode: ?access_token=<id token> (refreshed by remount when token changes).
 * Dev mode: ?dev_phone=<phone> (backend must accept this on SSE routes under AUTH_DEV_BYPASS).
 */
export function useAuthedSSE(o: { path: string | null; events: readonly string[]; onEvent: (type: string, data: any) => void; poll?: () => Promise<void> | void; onOpen?: () => void; enabled?: boolean }): SSEMode {
  const a = useAuth()
  const [fresh, setFresh] = useState<string | null>(null)
  useEffect(() => { // make sure the token is fresh whenever we (re)connect
    let off = false
    if (a.mode === 'firebase') void getAuthMaterial(false).then((m) => { if (!off) setFresh(m.token) })
    return () => { off = true }
  }, [a.mode, a.token])
  let url: string | null = null
  let accessToken: string | null = null
  if (o.path && o.enabled !== false && a.status === 'in') {
    if (a.mode === 'dev' && a.phone) {
      const p = new URLSearchParams({ dev_phone: a.phone })
      url = `${API_BASE}/v1${o.path}?${p}`
    } else if (a.mode === 'firebase' && (fresh ?? a.token)) {
      url = `${API_BASE}/v1${o.path}`
      accessToken = fresh ?? a.token
    }
  }
  return useSSE({ url, accessToken, events: o.events, onEvent: (t, d) => o.onEvent(t, d), poll: o.poll, onOpen: o.onOpen })
}
