import { useSyncExternalStore } from 'react'
import { Toaster as T } from './Toast'
import { getToasts, subToasts } from './toastStore'

let used = false
/** Keep Toast out of the initial render tree until the first toast fires, using a static import so offline toasts never fail. */
export function Toaster({ closeLabel }: { closeLabel?: string }) {
  const n = useSyncExternalStore(subToasts, () => getToasts().length, () => 0)
  if (n > 0) used = true
  if (!used) return null
  return <T closeLabel={closeLabel} />
}
